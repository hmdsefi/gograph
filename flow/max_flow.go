package flow

import (
	"errors"
	"math"
	"slices"

	"github.com/hmdsefi/gograph"
)

var (
	// ErrNegativeCapacity is returned when an edge has a capacity below zero.
	ErrNegativeCapacity = errors.New("edge capacity is negative")

	// ErrInvalidCapacity is returned when an edge has a capacity that is NaN
	// or infinite.
	ErrInvalidCapacity = errors.New("edge capacity is not a finite number")
)

// tolerance is the share of the largest capacity at or below which a
// residual capacity counts as empty.
const tolerance = 1e-9

// Result is a maximum flow from a source to a sink, with a minimum cut that
// limits it.
type Result[T comparable] struct {
	value float64
	cut   []*gograph.Edge[T]
	net   *network[T]
}

// Value is the total flow from source to sink.
func (r *Result[T]) Value() float64 {
	return r.value
}

// Flow returns how much of e the result uses, from the source of e to its
// destination. It is between 0 and the capacity of e. An undirected edge is
// stored once in each direction, and at most one of the two carries flow.
// A self-loop, a nil edge and an edge that is not in the graph return 0.
func (r *Result[T]) Flow(e *gograph.Edge[T]) float64 {
	a, ok := r.net.arcs[e]
	if !ok {
		return 0
	}

	return min(max(r.net.flow(a), 0), r.net.capacity[a])
}

// MinCut returns one set of original edges whose capacities sum to Value.
// Removing them leaves sink unreachable from source in the residual graph.
// The edges are the graph's own pointers, in AllEdges order. Each one has a
// positive capacity and leads from the side of source to the side of sink,
// so an undirected edge appears once, in the direction it is cut. The cut is
// empty when Value is 0.
func (r *Result[T]) MinCut() []*gograph.Edge[T] {
	return slices.Clone(r.cut)
}

// MaxFlow computes a maximum flow from source to sink with Dinic's
// algorithm.
//
// capacity returns an edge's capacity. A nil capacity uses the edge weight,
// so an edge without a weight has capacity 0. Capacities must be zero or
// positive: a negative one returns ErrNegativeCapacity, and a NaN or infinite
// one returns ErrInvalidCapacity. Every edge is checked, including edges that
// source can't reach.
//
// On a directed graph an edge carries flow in its direction, up to its
// capacity. On an undirected graph an edge can carry flow either way, and
// the two directions share its capacity, so storing the edge twice doesn't
// double it. The capacity of an undirected edge is that of the copy that
// comes first in AllEdges. A self-loop carries no flow.
//
// Flow amounts are float64, so a residual capacity at or below 1e-9 times
// the largest capacity counts as empty. That keeps rounding dust from
// becoming flow, and Value matches the capacity of the cut within that
// tolerance per edge.
//
// A source or sink that is not in the graph returns
// gograph.ErrVertexDoesNotExist. When source equals sink, or sink can't be
// reached, the value is 0 and the cut is empty. The search follows the
// order of vertices and edges, so the same graph gives the same flow and
// cut on every run.
//
// Time is O(V²E). Extra space is O(V+E).
func MaxFlow[T comparable](
	g gograph.Graph[T],
	source, sink T,
	capacity func(*gograph.Edge[T]) float64,
) (*Result[T], error) {
	s, t := g.GetVertexByID(source), g.GetVertexByID(sink)
	if s == nil || t == nil {
		return nil, gograph.ErrVertexDoesNotExist
	}
	if capacity == nil {
		capacity = (*gograph.Edge[T]).Weight
	}

	net, err := newNetwork(g, capacity)
	if err != nil {
		return nil, err
	}

	r := &Result[T]{net: net}
	if s == t {
		return r, nil
	}

	from, to := net.index[source], net.index[sink]
	r.value = net.maxFlow(from, to)
	if r.value > 0 {
		r.cut = net.minCut(g, from)
	}

	return r, nil
}

// network is the residual graph of a flow. Arcs come in pairs: arc a and its
// reverse a^1. An original edge maps to the arc that runs from its source to
// its destination.
type network[T comparable] struct {
	index    map[T]int
	out      [][]int // the arcs leaving each vertex, in the order they were made
	head     []int   // the vertex each arc points to
	residual []float64
	capacity []float64
	arcs     map[*gograph.Edge[T]]int
	eps      float64
}

func newNetwork[T comparable](g gograph.Graph[T], capacity func(*gograph.Edge[T]) float64) (*network[T], error) {
	vertices := g.GetAllVertices()
	net := &network[T]{
		index: make(map[T]int, len(vertices)),
		out:   make([][]int, len(vertices)),
		arcs:  make(map[*gograph.Edge[T]]int),
	}
	for i, v := range vertices {
		net.index[v.Label()] = i
	}

	// An undirected edge is stored in both directions. The first copy makes
	// a pair of arcs that both have its capacity, and waits here, under its
	// reversed endpoints, for the second copy to take the reverse arc.
	directed := g.IsDirected()
	waiting := map[[2]int][]int{}
	var largest float64

	for e := range gograph.Edges(g) {
		c := capacity(e)
		if c < 0 {
			return nil, ErrNegativeCapacity
		}
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return nil, ErrInvalidCapacity
		}

		u, v := net.index[e.Source().Label()], net.index[e.Destination().Label()]
		if u == v {
			continue
		}

		if directed {
			net.arcs[e] = net.addArcs(u, v, c, 0)
		} else if q := waiting[[2]int{u, v}]; len(q) > 0 {
			net.arcs[e] = q[0] ^ 1
			waiting[[2]int{u, v}] = q[1:]
			continue
		} else {
			a := net.addArcs(u, v, c, c)
			net.arcs[e] = a
			waiting[[2]int{v, u}] = append(waiting[[2]int{v, u}], a)
		}
		largest = max(largest, c)
	}

	net.eps = tolerance * largest

	return net, nil
}

// addArcs adds an arc from u to v and its reverse, and returns the index of
// the first one.
func (n *network[T]) addArcs(u, v int, forward, backward float64) int {
	a := len(n.head)
	n.head = append(n.head, v, u)
	n.residual = append(n.residual, forward, backward)
	n.capacity = append(n.capacity, forward, backward)
	n.out[u] = append(n.out[u], a)
	n.out[v] = append(n.out[v], a+1)

	return a
}

// flow returns the net amount sent along arc a. It is negative when the
// flow runs the other way.
func (n *network[T]) flow(a int) float64 {
	return n.residual[a^1] - n.capacity[a^1]
}

// maxFlow pushes flow from s to t until no augmenting path is left, and
// returns the total.
func (n *network[T]) maxFlow(s, t int) float64 {
	level := make([]int, len(n.out))
	next := make([]int, len(n.out))
	var path []int
	var total float64

	for n.levels(s, t, level) {
		clear(next)
		for {
			var pushed float64
			pushed, path = n.augment(s, t, level, next, path)
			if pushed == 0 {
				break
			}
			total += pushed
		}
	}

	return total
}

// levels sets the distance from s to each vertex over arcs with residual
// capacity, or -1 for a vertex s can't reach, and reports whether t is
// reached.
func (n *network[T]) levels(s, t int, level []int) bool {
	for i := range level {
		level[i] = -1
	}
	level[s] = 0
	queue := []int{s}

	for len(queue) > 0 {
		u := queue[0]
		queue = queue[1:]
		for _, a := range n.out[u] {
			v := n.head[a]
			if level[v] < 0 && n.residual[a] > n.eps {
				level[v] = level[u] + 1
				queue = append(queue, v)
			}
		}
	}

	return level[t] >= 0
}

// augment finds one path from s to t in the level graph, sends as much as
// its narrowest arc allows, and returns that amount, or 0 when no path is
// left. next keeps the first arc of each vertex still worth trying, so the
// arcs that lead nowhere are skipped for the rest of the phase. The search
// keeps its own stack in path, so a long path can't overflow the call stack.
func (n *network[T]) augment(s, t int, level, next, path []int) (float64, []int) {
	path = path[:0]
	for u := s; u != t; {
		if a, ok := n.advance(u, level, next); ok {
			path = append(path, a)
			u = n.head[a]
			continue
		}
		if u == s {
			return 0, path
		}

		// u leads nowhere in this phase. Step back and skip the arc into it.
		level[u] = -1
		a := path[len(path)-1]
		path = path[:len(path)-1]
		u = n.head[a^1]
		next[u]++
	}

	pushed := math.Inf(1)
	for _, a := range path {
		pushed = min(pushed, n.residual[a])
	}
	for _, a := range path {
		n.residual[a] -= pushed
		n.residual[a^1] += pushed
	}

	return pushed, path
}

// advance returns the first arc out of u, from next[u] on, that has residual
// capacity and leads one level further.
func (n *network[T]) advance(u int, level, next []int) (int, bool) {
	for ; next[u] < len(n.out[u]); next[u]++ {
		a := n.out[u][next[u]]
		if n.residual[a] > n.eps && level[n.head[a]] == level[u]+1 {
			return a, true
		}
	}

	return 0, false
}

// minCut returns the edges of g with a positive capacity that lead from the
// vertices s reaches in the residual graph to the rest, in AllEdges order.
func (n *network[T]) minCut(g gograph.Graph[T], s int) []*gograph.Edge[T] {
	reached := make([]bool, len(n.out))
	reached[s] = true
	stack := []int{s}
	for len(stack) > 0 {
		u := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, a := range n.out[u] {
			if v := n.head[a]; !reached[v] && n.residual[a] > n.eps {
				reached[v] = true
				stack = append(stack, v)
			}
		}
	}

	var cut []*gograph.Edge[T]
	for e := range gograph.Edges(g) {
		a, ok := n.arcs[e]
		if ok && n.capacity[a] > 0 && reached[n.head[a^1]] && !reached[n.head[a]] {
			cut = append(cut, e)
		}
	}

	return cut
}
