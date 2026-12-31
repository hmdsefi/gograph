package matching

import (
	"errors"
	"math"
	"math/big"

	"github.com/hmdsefi/gograph"
)

var (
	// ErrInvalidSides is returned when a label is given twice, on the same side
	// or on both.
	ErrInvalidSides = errors.New("label is given more than once in the two sides")

	// ErrInvalidCost is returned when an edge between the two sides has a weight
	// that is NaN or infinite.
	ErrInvalidCost = errors.New("edge cost is not a finite number")
)

// Assign pairs vertices in left with vertices in right at the lowest cost.
//
// An edge from a left vertex to a right vertex is an allowed pair, and its
// weight is the cost, so an edge without a weight costs 0. Costs can be
// negative. A missing edge is not allowed. In an undirected graph, an edge
// between the two sides is allowed in either role. Edges that don't run from
// left to right are ignored.
//
// The result matches as many pairs as possible. Among those matchings it picks
// the cheapest, so it never leaves a pair out to save its cost. pairs maps a
// left label to the right label it was given, and unmatched left vertices are
// absent from it. cost is the sum of the costs of the pairs. If either side is
// empty, or there is no edge between the two, pairs is empty and cost is 0.
//
// If several matchings are equally good, which one Assign returns depends only
// on the edges and on the order of left and right, so it is the same on every
// run.
//
// Costs are float64, and the search adds and subtracts them. So two costs that
// differ by less than about 1e-16 of the largest cost, in absolute value, can
// count as equal: next to a cost of -1e17, costs of 1 and 2 do. The matching
// returned is then one of the cheapest within that precision.
//
// A label that isn't in the graph returns gograph.ErrVertexDoesNotExist. A
// label given twice, on one side or on both, returns ErrInvalidSides. A NaN or
// infinite weight on an edge from left to right returns ErrInvalidCost.
//
// It finds one pair at a time with a shortest path search, as the Hungarian
// algorithm does. For l and r vertices on the two sides and m allowed pairs,
// that takes O(min(l, r)·(r + m·log(l+r))) time and O(l+r+E) space. That suits
// about a thousand vertices on a side when every pair is allowed, and several
// thousand when each vertex has only a few allowed pairs.
func Assign[T comparable](g gograph.Graph[T], left, right []T) (pairs map[T]T, cost float64, err error) {
	s, err := listSides(g, left, right)
	if err != nil {
		return nil, 0, err
	}

	m := newMatcher(s.costs, len(left), len(right))
	matched := 0
	for m.augment() {
		// Every round matches one more left vertex.
		matched++
	}

	pairs = make(map[T]T, matched)
	for l, e := range m.edgeOf {
		if e >= 0 {
			r := m.to[e]
			pairs[left[l]] = right[r]
			// m.cost is scaled by now, so read the weight again.
			cost += g.GetEdge(s.left[l], s.right[r]).Weight()
		}
	}
	if math.IsInf(cost, 0) || math.IsNaN(cost) {
		// Every cost is finite, so the sum overflowed on the way, and the
		// total may still fit. Add the costs up again without rounding.
		sum := new(big.Float).SetPrec(exactPrec)
		for l, e := range m.edgeOf {
			if e >= 0 {
				sum.Add(sum, big.NewFloat(g.GetEdge(s.left[l], s.right[m.to[e]]).Weight()))
			}
		}
		cost, _ = sum.Float64()
	}
	return pairs, cost, nil
}

// exactPrec is enough bits to add up float64 costs without rounding: they lie
// between 2^-1074 and 2^1024, and there are fewer than 2^32 of them.
const exactPrec = 1074 + 1024 + 32

// costs holds the allowed pairs. Those of left vertex l are at start[l] up to
// start[l+1]: to is the right vertex, and cost is the weight.
type costs struct {
	start []int32
	to    []int32
	cost  []float64
}

// sides holds the vertices of the two sides and the allowed pairs.
type sides[T comparable] struct {
	left, right []*gograph.Vertex[T]
	costs
}

func listSides[T comparable](g gograph.Graph[T], left, right []T) (sides[T], error) {
	s := sides[T]{
		left:  make([]*gograph.Vertex[T], len(left)),
		right: make([]*gograph.Vertex[T], len(right)),
	}

	// index is the number of each right vertex, and -1 for a left one. It is
	// by vertex and not by label: the neighbors of a vertex are the graph's
	// own vertices, so they are found without hashing their labels.
	index := make(map[*gograph.Vertex[T]]int32, len(left)+len(right))
	total := 0
	for l, label := range left {
		v := g.GetVertexByID(label)
		if v == nil {
			return sides[T]{}, gograph.ErrVertexDoesNotExist
		}
		if _, ok := index[v]; ok {
			return sides[T]{}, ErrInvalidSides
		}
		index[v] = -1
		s.left[l] = v
		total += v.OutDegree()
	}
	for r, label := range right {
		v := g.GetVertexByID(label)
		if v == nil {
			return sides[T]{}, gograph.ErrVertexDoesNotExist
		}
		if _, ok := index[v]; ok {
			return sides[T]{}, ErrInvalidSides
		}
		index[v] = int32(r) //nolint:gosec // a vertex number fits in int32
		s.right[r] = v
	}

	// total is the most pairs there can be, so the arrays never grow.
	s.start = make([]int32, len(left)+1)
	s.to = make([]int32, 0, total)
	s.cost = make([]float64, 0, total)
	for l, v := range s.left {
		for x := range v.AllNeighbors() {
			r, ok := index[x]
			if !ok || r < 0 {
				continue
			}
			weight := g.GetEdge(v, x).Weight()
			if math.IsNaN(weight) || math.IsInf(weight, 0) {
				return sides[T]{}, ErrInvalidCost
			}
			s.to = append(s.to, r)
			s.cost = append(s.cost, weight)
		}
		s.start[l+1] = int32(len(s.to)) //nolint:gosec // an edge number fits in int32
	}
	return s, nil
}

// matcher grows a matching one pair at a time. After each round the matching
// is the cheapest one of its size.
//
// It keeps a price for each vertex, such that the reduced cost of an edge,
// cost - leftPrice - rightPrice, is never negative, and is 0 for a matched
// edge. All unmatched left vertices have the same price, freePrice, and
// unmatched right vertices have price 0, so comparing paths by reduced cost
// is the same as comparing them by cost.
type matcher struct {
	costs // the costs are shifted and scaled to be between 0 and 2.

	edgeOf     []int32 // the matched edge of each left vertex, or -1.
	partner    []int32 // the left vertex matched to each right vertex, or -1.
	leftPrice  []float64
	rightPrice []float64
	freePrice  float64
	free       int // how many left vertices are unmatched.

	// The edges into right vertex r from left vertices that may still be
	// unmatched are in[inStart[r]:inEnd[r]], as a heap: the cheapest edge is
	// on top, and the first one if several cost the same.
	in             []entry
	inStart, inEnd []int32
	// lowest is the cost of the cheapest edge into each right vertex from an
	// unmatched left vertex, or infinite.
	lowest []float64

	// what a search knows about each right vertex.
	distance []float64 // the lowest reduced cost of a path to it so far.
	via      []int32   // the last edge of that path.
	from     []int32   // the left vertex that edge starts from.
	place    []int32   // where it is in heap, or unreached or done.
	visited  []int32   // the right vertices that are done, in order.
	heap     []entry   // the ones the search may still come to, nearest on top.
	limit    float64   // the lowest distance of an unmatched right vertex so far.
}

const (
	unreached = -1
	done      = -2
)

// entry is an item of a heap: an edge with its cost and its left vertex, or
// a right vertex with the distance to it.
type entry struct {
	key      float64
	id, left int32
}

// before reports whether a leaves a heap before b: the lower key first, and
// the lower id if the keys are equal.
func (a entry) before(b entry) bool {
	return a.key < b.key || a.key == b.key && a.id < b.id
}

// up moves the entry at i towards the top of the heap until the one above
// leaves before it. place[id] follows every entry that moves.
func up(heap []entry, i int32, place []int32) {
	e := heap[i]
	for i > 0 {
		above := (i - 1) / 2
		if !e.before(heap[above]) {
			break
		}
		heap[i] = heap[above]
		place[heap[i].id] = i
		i = above
	}
	heap[i] = e
	place[e.id] = i
}

// down moves the entry at i away from the top of the heap until it leaves
// before both entries below it. If place isn't nil, place[id] follows every
// entry that moves.
func down(heap []entry, i int, place []int32) {
	e := heap[i]
	for {
		below := 2*i + 1
		if below >= len(heap) {
			break
		}
		if below+1 < len(heap) && heap[below+1].before(heap[below]) {
			below++
		}
		if !heap[below].before(e) {
			break
		}
		heap[i] = heap[below]
		if place != nil {
			place[heap[i].id] = int32(i) //nolint:gosec // a vertex number fits in int32
		}
		i = below
	}
	heap[i] = e
	if place != nil {
		place[e.id] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
}

// order makes a heap of the entries.
func order(heap []entry, place []int32) {
	for i := len(heap)/2 - 1; i >= 0; i-- {
		down(heap, i, place)
	}
}

// pop takes the top entry off the heap.
func pop(heap []entry, place []int32) []entry {
	last := len(heap) - 1
	heap[0] = heap[last]
	heap = heap[:last]
	if last > 0 {
		down(heap, 0, place)
	}
	return heap
}

func newMatcher(c costs, left, right int) *matcher {
	m := &matcher{
		costs:      c,
		free:       left,
		edgeOf:     make([]int32, left),
		partner:    make([]int32, right),
		leftPrice:  make([]float64, left),
		rightPrice: make([]float64, right),
		in:         make([]entry, len(c.to)),
		inStart:    make([]int32, right+1),
		inEnd:      make([]int32, right),
		lowest:     make([]float64, right),
		distance:   make([]float64, right),
		via:        make([]int32, right),
		from:       make([]int32, right),
		place:      make([]int32, right),
		heap:       make([]entry, 0, right),
	}
	for l := range m.edgeOf {
		m.edgeOf[l] = -1
	}
	for r := range m.partner {
		m.partner[r] = -1
	}

	// Matchings of the same size all change by the same amount when every
	// weight does, so shifting the weights to make them positive keeps their
	// order. Scaling them by a power of 2 first keeps sums from overflowing.
	var largest float64
	for _, w := range m.cost {
		largest = max(largest, math.Abs(w))
	}
	_, exponent := math.Frexp(largest)
	lowest := math.Inf(1)
	for e, w := range m.cost {
		m.cost[e] = math.Ldexp(w, -exponent)
		lowest = min(lowest, m.cost[e])
	}
	for e := range m.cost {
		m.cost[e] -= lowest
	}

	// List the edges by their right vertex: count them, then fill them in.
	for _, r := range m.to {
		m.inStart[r+1]++
	}
	for r := range right {
		m.inStart[r+1] += m.inStart[r]
	}
	copy(m.inEnd, m.inStart)
	for l := range left {
		for e := m.start[l]; e < m.start[l+1]; e++ {
			r := m.to[e]
			m.in[m.inEnd[r]] = entry{key: m.cost[e], id: e, left: int32(l)} //nolint:gosec // a vertex number fits in int32
			m.inEnd[r]++
		}
	}
	for r := range right {
		order(m.in[m.inStart[r]:m.inEnd[r]], nil)
		m.cheapest(int32(r)) //nolint:gosec // a vertex number fits in int32
	}
	return m
}

// cheapest brings the cheapest edge into r from an unmatched left vertex to
// the top of its heap. It drops the edges from matched left vertices on the
// way, since those stay matched.
func (m *matcher) cheapest(r int32) {
	heap := m.in[m.inStart[r]:m.inEnd[r]]
	if len(heap) > 4*m.free {
		// Most of these edges are from matched left vertices by now, and
		// dropping them all at once is cheaper than one by one.
		kept := heap[:0]
		for _, e := range heap {
			if m.edgeOf[e.left] < 0 {
				kept = append(kept, e)
			}
		}
		heap = kept
		order(heap, nil)
	}
	for len(heap) > 0 && m.edgeOf[heap[0].left] >= 0 {
		heap = pop(heap, nil)
	}
	m.inEnd[r] = m.inStart[r] + int32(len(heap)) //nolint:gosec // an edge number fits in int32
	m.lowest[r] = math.Inf(1)
	if len(heap) > 0 {
		m.lowest[r] = heap[0].key
	}
}

// augment matches one more left vertex, re-pairing others if that is cheaper.
// It returns false if no more can be matched.
//
// It is Dijkstra's algorithm from all unmatched left vertices at once to the
// nearest unmatched right vertex. A path goes from left to right over any
// edge, and back over matched ones.
func (m *matcher) augment() bool {
	// The unmatched left vertices all have the same price, so the first edge
	// of the best path to r is the cheapest one into r in every round. That
	// makes the start of a round one step per right vertex, not one per edge.
	m.limit = math.Inf(1)
	for r, lowest := range m.lowest {
		// rounding can leave a reduced cost just below 0
		d := max(0, lowest-m.freePrice-m.rightPrice[r])
		m.distance[r], m.place[r] = d, unreached
		if m.partner[r] < 0 {
			m.limit = min(m.limit, d)
		}
	}
	// The search ends at an unmatched right vertex that is at most limit
	// away, so it never comes to a vertex that is farther than that.
	m.visited, m.heap = m.visited[:0], m.heap[:0]
	for r, d := range m.distance {
		if d > m.limit || m.inStart[r] == m.inEnd[r] {
			continue
		}
		m.via[r], m.from[r] = m.in[m.inStart[r]].id, m.in[m.inStart[r]].left
		m.place[r] = int32(len(m.heap))                      //nolint:gosec // a vertex number fits in int32
		m.heap = append(m.heap, entry{key: d, id: int32(r)}) //nolint:gosec // a vertex number fits in int32
	}
	order(m.heap, m.place)

	for len(m.heap) > 0 {
		r := m.heap[0].id
		m.heap = pop(m.heap, m.place)
		m.place[r] = done
		if m.partner[r] < 0 {
			m.reprice(m.distance[r])
			m.flip(r)
			return true
		}
		m.visited = append(m.visited, r)
		m.relax(m.partner[r], m.distance[r])
	}
	return false
}

// relax updates the distances of the right vertices next to l, which is at
// the given distance itself.
func (m *matcher) relax(l int32, distance float64) {
	price := m.leftPrice[l]
	for e := m.start[l]; e < m.start[l+1]; e++ {
		r := m.to[e]
		if m.place[r] == done {
			continue
		}
		// rounding can leave a reduced cost just below 0
		d := distance + max(0, m.cost[e]-price-m.rightPrice[r])
		if d >= m.distance[r] || d > m.limit {
			continue
		}
		m.distance[r], m.via[r], m.from[r] = d, e, l
		if m.partner[r] < 0 {
			m.limit = d
		}
		if m.place[r] == unreached {
			m.place[r] = int32(len(m.heap)) //nolint:gosec // a vertex number fits in int32
			m.heap = append(m.heap, entry{id: r})
		}
		m.heap[m.place[r]].key = d
		up(m.heap, m.place[r], m.place)
	}
}

// reprice changes the prices so that the edges on the path found, which has
// the given length, have a reduced cost of 0.
func (m *matcher) reprice(length float64) {
	m.freePrice += length
	for _, r := range m.visited {
		m.leftPrice[m.partner[r]] += length - m.distance[r]
		m.rightPrice[r] -= length - m.distance[r]
	}
}

// flip matches the edges on the path to r that aren't matched, in place of
// those that are.
func (m *matcher) flip(r int32) {
	for {
		e, l := m.via[r], m.from[r]
		previous := m.edgeOf[l]
		m.edgeOf[l], m.partner[r] = e, l
		if previous < 0 {
			// l starts the path, so it is the left vertex that is newly
			// matched. The right vertices it was the cheapest for need
			// another one.
			m.leftPrice[l] = m.freePrice
			m.free--
			for out := m.start[l]; out < m.start[l+1]; out++ {
				if x := m.to[out]; m.in[m.inStart[x]].id == out {
					m.cheapest(x)
				}
			}
			return
		}
		r = m.to[previous]
	}
}
