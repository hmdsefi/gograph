package dag

import (
	"errors"
	"math"
	"math/bits"
	"slices"

	"github.com/hmdsefi/gograph"
)

// ErrZeroDenominator is returned when the denominators of a vertex and its
// ancestors sum to 0.
var ErrZeroDenominator = errors.New("denominator sum is 0")

// OrderByAncestorScore sorts vertices by the ratio of two sums over the
// vertex and its ancestors. Higher ratios come first.
//
// num and den are read once per vertex. A nil den treats every denominator
// contribution as 1. A nil num treats every numerator contribution as 0.
//
// The set of a vertex is the vertex itself and every vertex that can reach
// it, each counted once however many paths lead from it. Its score is the
// sum of num over the set divided by the sum of den over the set, the way a
// transaction pool ranks a transaction by the fees of itself and everything
// it needs, per unit of size. A set whose den values sum to 0 returns
// ErrZeroDenominator. A score that is NaN, from NaN values or infinite sums,
// ranks after every other score.
//
// This is a ranking, not a topological order: a vertex can rank ahead of its
// own ancestor. Callers who need a valid execution order still use
// gograph.TopologySort. Ties break by GetAllVertices order, so the same graph
// and the same functions give the same order on every run. The result has
// each vertex of the graph once, as the graph's own pointer. An empty graph
// returns nil and a nil error.
//
// It returns gograph.ErrNotDirected for an undirected graph, and
// gograph.ErrDAGHasCycle if the graph has a cycle, including a self-loop.
//
// The sums are found 64 vertices at a time: one pass in topological order
// carries a 64-bit mask of which of those vertices are ancestors, and tables
// of subset sums turn each mask into its two sums with 16 lookups. Time is
// O(⌈V/64⌉·(V+E) + V log V) and extra space is O(V+E), where a search back
// from every vertex would take O(V·(V+E)).
//
// The sums are grouped by blocks and table entries, not added left to right,
// in an order that is the same on every run. Integer values whose sums stay
// below 2^53 add up exactly in any order. Other values can round differently
// than a left-to-right sum, and when they cancel, such as a large positive
// and a large negative den, the difference can be large: a set can sum to 0
// and return ErrZeroDenominator where a left-to-right sum would not, or the
// other way around, and a ranking can change.
func OrderByAncestorScore[T comparable](
	g gograph.Graph[T],
	num func(*gograph.Vertex[T]) float64,
	den func(*gograph.Vertex[T]) float64,
) ([]*gograph.Vertex[T], error) {
	if !g.IsDirected() {
		return nil, gograph.ErrNotDirected
	}

	s, err := newAncestorScore(g)
	if err != nil || len(s.vertices) == 0 {
		return nil, err
	}

	n := len(s.vertices)
	nums, dens := make([]float64, n), make([]float64, n)
	for i, v := range s.vertices {
		if num != nil {
			nums[i] = num(v)
		}
		dens[i] = 1
		if den != nil {
			dens[i] = den(v)
		}
	}
	numSum, denSum := s.sums(nums, dens)

	score := make([]float64, n)
	for i := range score {
		if denSum[i] == 0 {
			return nil, ErrZeroDenominator
		}
		score[i] = numSum[i] / denSum[i]
	}

	order := make([]int32, n)
	for i := range order {
		order[i] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
	slices.SortFunc(order, func(a, b int32) int {
		sa, sb := score[a], score[b]
		switch nanA, nanB := math.IsNaN(sa), math.IsNaN(sb); {
		case nanA != nanB:
			if nanA {
				return 1
			}
			return -1
		case !nanA && sa != sb:
			if sa > sb {
				return -1
			}
			return 1
		}
		return int(a - b)
	})

	out := make([]*gograph.Vertex[T], n)
	for i, v := range order {
		out[i] = s.vertices[v]
	}
	return out, nil
}

// ancestorScore holds a DAG as arrays, with the vertices numbered in
// GetAllVertices order. The arcs that leave vertex v are head[v] up to
// head[v+1], and topo is a topological order.
type ancestorScore[T comparable] struct {
	vertices []*gograph.Vertex[T]
	head     []int32
	arcTo    []int32
	topo     []int32
}

// newAncestorScore reads g and orders it with Kahn's algorithm. It returns
// gograph.ErrDAGHasCycle when some vertices are never ready.
func newAncestorScore[T comparable](g gograph.Graph[T]) (*ancestorScore[T], error) {
	s := &ancestorScore[T]{}
	index := make(map[*gograph.Vertex[T]]int32, g.Order())
	for v := range gograph.Vertices(g) {
		index[v] = int32(len(s.vertices)) //nolint:gosec // a vertex number fits in int32
		s.vertices = append(s.vertices, v)
	}

	n := len(s.vertices)
	s.head = make([]int32, n+1)
	indegree := make([]int32, n)
	for u, v := range s.vertices {
		s.head[u] = int32(len(s.arcTo)) //nolint:gosec // an arc number fits in int32
		for next := range v.AllNeighbors() {
			if w, ok := index[next]; ok {
				s.arcTo = append(s.arcTo, w)
				indegree[w]++
			}
		}
	}
	s.head[n] = int32(len(s.arcTo)) //nolint:gosec // an arc number fits in int32

	s.topo = make([]int32, 0, n)
	for v := range s.vertices {
		if indegree[v] == 0 {
			s.topo = append(s.topo, int32(v)) //nolint:gosec // a vertex number fits in int32
		}
	}
	for i := 0; i < len(s.topo); i++ {
		v := s.topo[i]
		for a := s.head[v]; a < s.head[v+1]; a++ {
			w := s.arcTo[a]
			indegree[w]--
			if indegree[w] == 0 {
				s.topo = append(s.topo, w)
			}
		}
	}
	if len(s.topo) != n {
		return nil, gograph.ErrDAGHasCycle
	}
	return s, nil
}

// sums returns, for each vertex, the sums of nums and of dens over the vertex
// and its ancestors.
//
// It takes the vertices 64 at a time, as seeds, in topological order. A pass
// from the first seed on gives each vertex a mask of the seeds that reach it:
// its own bit when it's a seed, OR the masks of the vertices before it. No
// vertex earlier in the order can be reached from a seed, so the pass starts
// at the first one. Each byte of a mask selects among 8 seeds, so 8 tables of
// the 256 subset sums of those seeds give a mask's sum in 8 lookups.
func (s *ancestorScore[T]) sums(nums, dens []float64) (numSum, denSum []float64) {
	n := len(s.vertices)
	numSum, denSum = make([]float64, n), make([]float64, n)
	mask := make([]uint64, n)
	var numTable, denTable [8][256]float64

	for first := 0; first < n; first += 64 {
		seeds := s.topo[first:min(first+64, n)]
		for i, v := range seeds {
			mask[v] = 1 << i
		}
		fillSubsetSums(&numTable, seeds, nums)
		fillSubsetSums(&denTable, seeds, dens)

		for _, v := range s.topo[first:] {
			m := mask[v]
			if m == 0 {
				continue
			}
			mask[v] = 0
			for a := s.head[v]; a < s.head[v+1]; a++ {
				mask[s.arcTo[a]] |= m
			}
			for c := 0; m != 0; c, m = c+1, m>>8 {
				if b := m & 0xff; b != 0 {
					numSum[v] += numTable[c][b]
					denSum[v] += denTable[c][b]
				}
			}
		}
	}
	return numSum, denSum
}

// fillSubsetSums fills table[c][b] with the sum of values over the seeds
// 8c+i whose bit i is set in b. Each entry adds one value to an entry with
// one bit fewer, so a table takes 256 additions.
func fillSubsetSums(table *[8][256]float64, seeds []int32, values []float64) {
	for c := range table {
		for b := 1; b < 256; b++ {
			low := bits.TrailingZeros8(uint8(b)) //nolint:gosec // b is below 256
			value := 0.0
			if seed := 8*c + low; seed < len(seeds) {
				value = values[seeds[seed]]
			}
			table[c][b] = table[c][b&(b-1)] + value
		}
	}
}
