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
	flow  map[*gograph.Edge[T]]float64 // only the edges that carry flow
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
	return r.flow[e]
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
	if g.GetVertexByID(source) == nil || g.GetVertexByID(sink) == nil {
		return nil, gograph.ErrVertexDoesNotExist
	}
	if capacity == nil {
		capacity = (*gograph.Edge[T]).Weight
	}

	vertices := g.GetAllVertices()
	index := make(map[T]int32, len(vertices))
	for i, v := range vertices {
		index[v.Label()] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
	l, err := listEdges(g, index, capacity)
	if err != nil {
		return nil, err
	}

	r := &Result[T]{}
	if source == sink {
		return r, nil
	}

	net := newNetwork(len(vertices), l)
	level := make([]int32, len(vertices))
	r.value = net.maxFlow(index[source], index[sink], level)
	if r.value > 0 {
		r.read(g, net, level)
	}

	return r, nil
}

// read takes the flow of each edge and the cut from net. level is what the
// last search from the source left: it didn't reach the sink, so it visited
// every vertex on the source's side of the cut, and only those have a level.
func (r *Result[T]) read(g gograph.Graph[T], net *network, level []int32) {
	carrying := 0
	for i := range net.arcOf {
		if net.flow(i) > 0 {
			carrying++
		}
	}
	r.flow = make(map[*gograph.Edge[T]]float64, carrying)

	i := 0
	for e := range gograph.Edges(g) {
		if f := net.flow(i); f > 0 {
			r.flow[e] = f
		}
		if a := net.arcOf[i]; a >= 0 && net.capacity[i] > 0 && level[net.to[net.rev[a]]] >= 0 && level[net.to[a]] < 0 {
			r.cut = append(r.cut, e)
		}
		i++
	}
}

// edgeList holds the edges of a graph in AllEdges order, with their vertices
// as numbers.
type edgeList struct {
	from     []int32
	to       []int32
	capacity []float64

	// copyOf is nil for a directed graph. For an undirected one it holds, for
	// the second copy of an edge, the position of the first, and -1 for the
	// rest.
	copyOf []int32
}

// listEdges reads the edges of g and checks their capacities. The second
// copy of an undirected edge gets the capacity of the first.
func listEdges[T comparable](
	g gograph.Graph[T],
	index map[T]int32,
	capacity func(*gograph.Edge[T]) float64,
) (*edgeList, error) {
	size := int(g.Size())
	l := &edgeList{
		from:     make([]int32, 0, size),
		to:       make([]int32, 0, size),
		capacity: make([]float64, 0, size),
	}

	// The first copy of an undirected edge waits here, under its reversed
	// endpoints, for the second. The graph holds one edge between two
	// vertices at most, so a pair never has two waiting.
	var waiting map[[2]int32]int32
	if !g.IsDirected() {
		waiting = make(map[[2]int32]int32)
		l.copyOf = make([]int32, 0, size)
	}

	var source *gograph.Vertex[T]
	var u int32
	for e := range gograph.Edges(g) {
		c := capacity(e)
		if c < 0 {
			return nil, ErrNegativeCapacity
		}
		if math.IsNaN(c) || math.IsInf(c, 0) {
			return nil, ErrInvalidCapacity
		}

		// The edges out of a vertex follow each other, so it is looked up once.
		if e.Source() != source {
			source = e.Source()
			u = index[source.Label()]
		}
		v := index[e.Destination().Label()]

		if waiting != nil {
			first := int32(-1)
			if i, ok := waiting[[2]int32{u, v}]; ok {
				delete(waiting, [2]int32{u, v})
				first, c = i, l.capacity[i]
			} else if u != v {
				waiting[[2]int32{v, u}] = int32(len(l.from)) //nolint:gosec // an edge number fits in int32
			}
			l.copyOf = append(l.copyOf, first)
		}
		l.from = append(l.from, u)
		l.to = append(l.to, v)
		l.capacity = append(l.capacity, c)
	}

	return l, nil
}

// makesArcs reports whether edge i gets arcs of its own. A self-loop carries
// no flow, and the second copy of an undirected edge uses the arcs of the
// first.
func (l *edgeList) makesArcs(i int) bool {
	return l.from[i] != l.to[i] && (l.copyOf == nil || l.copyOf[i] < 0)
}

// network is the residual graph of a flow. Each edge makes two arcs, one in
// its direction and one back. The arcs out of vertex u are start[u] up to
// start[u+1], side by side, so a search reads them in order.
type network struct {
	start    []int32
	to       []int32 // the vertex each arc points to
	rev      []int32 // the arc that runs the other way
	residual []float64

	arcOf    []int32   // the arc along each edge, in AllEdges order, or -1 for a self-loop
	capacity []float64 // the capacity of each edge, in the same order
	directed bool
	eps      float64
}

func newNetwork(vertices int, l *edgeList) *network {
	n := &network{
		start:    make([]int32, vertices+1),
		arcOf:    make([]int32, len(l.from)),
		capacity: l.capacity,
		directed: l.copyOf == nil,
	}

	// Count the arcs out of each vertex, then add up the counts, so start[u]
	// is where the arcs of u begin.
	var largest float64
	for i, u := range l.from {
		if l.makesArcs(i) {
			n.start[u+1]++
			n.start[l.to[i]+1]++
			largest = max(largest, l.capacity[i])
		}
	}
	n.eps = tolerance * largest
	for u := range vertices {
		n.start[u+1] += n.start[u]
	}

	arcs := n.start[vertices]
	n.to = make([]int32, arcs)
	n.rev = make([]int32, arcs)
	n.residual = make([]float64, arcs)
	next := slices.Clone(n.start[:vertices])
	for i, u := range l.from {
		v := l.to[i]
		switch {
		case u == v:
			n.arcOf[i] = -1
			continue
		case !l.makesArcs(i):
			n.arcOf[i] = n.rev[n.arcOf[l.copyOf[i]]]
			continue
		}

		a, b := next[u], next[v]
		next[u]++
		next[v]++
		n.to[a], n.to[b] = v, u
		n.rev[a], n.rev[b] = b, a
		n.residual[a] = l.capacity[i]
		if !n.directed {
			n.residual[b] = l.capacity[i]
		}
		n.arcOf[i] = a
	}

	return n
}

// flow returns the net amount sent along edge i, or 0 when it runs the other
// way. It never exceeds the capacity of the edge.
func (n *network) flow(i int) float64 {
	a := n.arcOf[i]
	if a < 0 {
		return 0
	}

	// What went along an arc was added to its reverse, which started at 0 on
	// a directed graph and at the capacity on an undirected one.
	sent := n.residual[n.rev[a]]
	if !n.directed {
		sent -= n.capacity[i]
	}

	return min(max(sent, 0), n.capacity[i])
}

// maxFlow pushes flow from s to t until no augmenting path is left, and
// returns the total. It leaves the levels of the last search in level.
func (n *network) maxFlow(s, t int32, level []int32) float64 {
	next := make([]int32, len(level))
	queue := make([]int32, len(level))
	var p path
	var total float64

	for n.levels(s, t, level, queue) {
		copy(next, n.start)
		total += n.block(s, t, level, next, &p)
	}

	return total
}

// levels sets the distance from s to each vertex over arcs with residual
// capacity, or -1 for a vertex it didn't visit, and reports whether t is
// reached. It stops at t, since a vertex that isn't closer to s can't be on
// a shortest path. When t isn't reached, it has visited every vertex that s
// reaches. queue has room for every vertex.
func (n *network) levels(s, t int32, level, queue []int32) bool {
	for i := range level {
		level[i] = -1
	}
	level[s] = 0
	queue[0] = s

	for read, write := 0, 1; read < write; read++ {
		u := queue[read]
		for a := n.start[u]; a < n.start[u+1]; a++ {
			v := n.to[a]
			if level[v] >= 0 || n.residual[a] <= n.eps {
				continue
			}
			level[v] = level[u] + 1
			if v == t {
				return true
			}
			queue[write] = v
			write++
		}
	}

	return false
}

// path is the path from the source that block is on. For each arc of the
// path it keeps the limit of the vertex the arc leaves, and how much that
// vertex had sent on before the arc was taken.
type path struct {
	arc   []int32
	limit []float64
	sent  []float64
}

// block sends flow from s to t through the level graph until every path is
// blocked, and returns the total. next keeps the first arc of each vertex
// still worth trying, so the arcs that lead nowhere are skipped for the rest
// of the phase.
//
// This is the depth-first search of Dinic's algorithm as a loop, so a long
// path can't overflow the call stack. A vertex on the path has a limit, the
// most that can still reach it. An arc is updated once, when the search
// leaves the vertex it leads to, with all that vertex sent on. So the start
// of a path that many routes share is not walked again for each route.
func (n *network) block(s, t int32, level, next []int32, p *path) float64 {
	p.arc, p.limit, p.sent = p.arc[:0], p.limit[:0], p.sent[:0]
	u, limit, sent := s, math.Inf(1), 0.0
	for {
		if u == t {
			sent = limit
		} else if limit-sent > n.eps {
			if a, ok := n.advance(u, level, next); ok {
				p.arc = append(p.arc, a)
				p.limit = append(p.limit, limit)
				p.sent = append(p.sent, sent)
				u, limit, sent = n.to[a], min(limit-sent, n.residual[a]), 0
				continue
			}

			// u leads nowhere for the rest of this phase.
			level[u] = -1
		}
		if u == s {
			return sent
		}

		// Step back over the arc into u and add what u sent on.
		last := len(p.arc) - 1
		a := p.arc[last]
		n.residual[a] -= sent
		n.residual[n.rev[a]] += sent
		u, limit, sent = n.to[n.rev[a]], p.limit[last], p.sent[last]+sent
		p.arc, p.limit, p.sent = p.arc[:last], p.limit[:last], p.sent[:last]
	}
}

// advance returns the first arc out of u, from next[u] on, that has residual
// capacity and leads one level further.
func (n *network) advance(u int32, level, next []int32) (int32, bool) {
	a, end := next[u], n.start[u+1]
	for a < end && (n.residual[a] <= n.eps || level[n.to[a]] != level[u]+1) {
		a++
	}
	next[u] = a

	return a, a < end
}
