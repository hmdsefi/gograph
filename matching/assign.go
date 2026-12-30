package matching

import (
	"errors"
	"math"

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
// A label that isn't in the graph returns gograph.ErrVertexDoesNotExist. A
// label given twice, on one side or on both, returns ErrInvalidSides. A NaN or
// infinite weight on an edge from left to right returns ErrInvalidCost.
//
// It finds one pair at a time with a shortest path search, as the Hungarian
// algorithm does. For l and r vertices on the two sides, that takes
// O(l·r·min(l, r)) time, which is cubic when the sides are equal, and
// O(l+r+E) space. That suits hundreds of vertices on a side, not many
// thousands.
func Assign[T comparable](g gograph.Graph[T], left, right []T) (pairs map[T]T, cost float64, err error) {
	c, err := listCosts(g, left, right)
	if err != nil {
		return nil, 0, err
	}

	m := newMatcher(c, len(left), len(right))
	for m.augment() {
		// Every round matches one more left vertex.
	}

	pairs = make(map[T]T)
	for l, e := range m.edgeOf {
		if e >= 0 {
			pairs[left[l]] = right[c.to[e]]
			cost += c.weight[e]
		}
	}
	return pairs, cost, nil
}

// costs holds the allowed pairs. Those of left vertex l are at start[l] up to
// start[l+1]: to is the right vertex, and weight is the cost.
type costs struct {
	start  []int
	to     []int
	weight []float64
}

func listCosts[T comparable](g gograph.Graph[T], left, right []T) (costs, error) {
	given := make(map[T]struct{}, len(left)+len(right))
	for _, side := range [][]T{left, right} {
		for _, label := range side {
			if g.GetVertexByID(label) == nil {
				return costs{}, gograph.ErrVertexDoesNotExist
			}
			if _, ok := given[label]; ok {
				return costs{}, ErrInvalidSides
			}
			given[label] = struct{}{}
		}
	}

	index := make(map[T]int, len(right))
	for r, label := range right {
		index[label] = r
	}
	c := costs{start: make([]int, 1, len(left)+1)}
	for _, label := range left {
		v := g.GetVertexByID(label)
		for x := range v.AllNeighbors() {
			r, ok := index[x.Label()]
			if !ok {
				continue
			}
			weight := g.GetEdge(v, x).Weight()
			if math.IsNaN(weight) || math.IsInf(weight, 0) {
				return costs{}, ErrInvalidCost
			}
			c.to = append(c.to, r)
			c.weight = append(c.weight, weight)
		}
		c.start = append(c.start, len(c.to))
	}
	return c, nil
}

// matcher grows a matching one pair at a time. After each round the matching
// is the cheapest one of its size.
//
// It keeps a price for each vertex, such that the reduced cost of an edge,
// scaled - leftPrice - rightPrice, is never negative, and is 0 for a matched
// edge. All unmatched left vertices have the same price, and unmatched right
// vertices have price 0, so comparing paths by reduced cost is the same as
// comparing them by cost.
type matcher struct {
	costs
	scaled []float64 // the weights, shifted and scaled to be between 0 and 2.

	edgeOf     []int // the matched edge of each left vertex, or -1.
	partner    []int // the left vertex matched to each right vertex, or -1.
	leftPrice  []float64
	rightPrice []float64

	// what a search knows about each right vertex.
	distance []float64 // the lowest reduced cost of a path to it so far.
	via      []int     // the last edge of that path.
	from     []int     // the left vertex that edge starts from.
	done     []bool    // whether distance is final.
	visited  []int     // the right vertices that are done, in order.
}

func newMatcher(c costs, left, right int) *matcher {
	m := &matcher{
		costs:      c,
		scaled:     make([]float64, len(c.weight)),
		edgeOf:     make([]int, left),
		partner:    make([]int, right),
		leftPrice:  make([]float64, left),
		rightPrice: make([]float64, right),
		distance:   make([]float64, right),
		via:        make([]int, right),
		from:       make([]int, right),
		done:       make([]bool, right),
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
	for _, w := range c.weight {
		largest = max(largest, math.Abs(w))
	}
	_, exponent := math.Frexp(largest)
	lowest := math.Inf(1)
	for e, w := range c.weight {
		m.scaled[e] = math.Ldexp(w, -exponent)
		lowest = min(lowest, m.scaled[e])
	}
	for e := range m.scaled {
		m.scaled[e] -= lowest
	}
	return m
}

// augment matches one more left vertex, re-pairing others if that is cheaper.
// It returns false if no more can be matched.
//
// It is Dijkstra's algorithm from all unmatched left vertices at once to the
// nearest unmatched right vertex. A path goes from left to right over any
// edge, and back over matched ones.
func (m *matcher) augment() bool {
	for r := range m.distance {
		m.distance[r] = math.Inf(1)
		m.done[r] = false
	}
	m.visited = m.visited[:0]
	for l, e := range m.edgeOf {
		if e < 0 {
			m.relax(l, 0)
		}
	}

	for {
		r := m.nearest()
		if r < 0 {
			return false
		}
		if m.partner[r] < 0 {
			m.reprice(m.distance[r])
			m.flip(r)
			return true
		}
		m.done[r] = true
		m.visited = append(m.visited, r)
		m.relax(m.partner[r], m.distance[r])
	}
}

// relax updates the distances of the right vertices next to l, which is at
// the given distance itself.
func (m *matcher) relax(l int, distance float64) {
	for e := m.start[l]; e < m.start[l+1]; e++ {
		r := m.to[e]
		if m.done[r] {
			continue
		}
		// rounding can leave a reduced cost just below 0
		d := distance + max(0, m.scaled[e]-m.leftPrice[l]-m.rightPrice[r])
		if d < m.distance[r] {
			m.distance[r], m.via[r], m.from[r] = d, e, l
		}
	}
}

// nearest returns the first right vertex with the lowest distance that isn't
// done, or -1 if a path leads to none.
func (m *matcher) nearest() int {
	nearest, lowest := -1, math.Inf(1)
	for r, d := range m.distance {
		if d < lowest && !m.done[r] {
			nearest, lowest = r, d
		}
	}
	return nearest
}

// reprice changes the prices so that the edges on the path found, which has
// the given length, have a reduced cost of 0.
func (m *matcher) reprice(length float64) {
	for l, e := range m.edgeOf {
		if e < 0 {
			m.leftPrice[l] += length
		}
	}
	for _, r := range m.visited {
		m.leftPrice[m.partner[r]] += length - m.distance[r]
		m.rightPrice[r] -= length - m.distance[r]
	}
}

// flip matches the edges on the path to r that aren't matched, in place of
// those that are.
func (m *matcher) flip(r int) {
	for r >= 0 {
		e, l := m.via[r], m.from[r]
		previous := m.edgeOf[l]
		m.edgeOf[l], m.partner[r] = e, l
		r = -1
		if previous >= 0 {
			r = m.to[previous]
		}
	}
}
