package traverse

import (
	crand "crypto/rand"
	"errors"
	"math"
	"math/rand/v2"

	"github.com/hmdsefi/gograph"
)

var (
	// ErrInvalidWalk is returned by BiasedWalks when the number of walks or
	// their length is below 1.
	ErrInvalidWalk = errors.New("number or length of walks is below 1")

	// ErrInvalidBias is returned by BiasedWalks when the return or in-out
	// parameter isn't a positive, finite number.
	ErrInvalidBias = errors.New("walk bias is not positive and finite")
)

// WalkOption configures BiasedWalks.
type WalkOption func(*walkOptions)

type walkOptions struct {
	walks   int
	length  int
	p, q    float64
	sources any // a []T, or nil for every vertex.
	rand    *rand.Rand
}

// WithWalks sets how many walks BiasedWalks returns. The default is 10. An n
// below 1 makes BiasedWalks return ErrInvalidWalk.
func WithWalks(n int) WalkOption {
	return func(o *walkOptions) { o.walks = n }
}

// WithWalkLength sets how many vertices a walk has, including the start. The
// default is 10. An n below 1 makes BiasedWalks return ErrInvalidWalk.
func WithWalkLength(n int) WalkOption {
	return func(o *walkOptions) { o.length = n }
}

// WithReturn sets the return parameter p of node2vec. A step back to the
// vertex the walk just left is weighted by 1/p, so a p above 1 makes it less
// likely and a p below 1 more likely. The default is 1. A p that isn't
// positive and finite makes BiasedWalks return ErrInvalidBias.
func WithReturn(p float64) WalkOption {
	return func(o *walkOptions) { o.p = p }
}

// WithInOut sets the in-out parameter q of node2vec. A step to a vertex that
// isn't a neighbor of the vertex the walk just left is weighted by 1/q, so a
// q above 1 keeps the walk nearby and a q below 1 moves it outward. The
// default is 1. A q that isn't positive and finite makes BiasedWalks return
// ErrInvalidBias.
func WithInOut(q float64) WalkOption {
	return func(o *walkOptions) { o.q = q }
}

// WithSources sets the vertices the walks begin at, in turn: with sources A
// and B, the first walk begins at A, the second at B and the third at A. A
// label given twice gets twice the walks. Without labels, the walks begin at
// every vertex, as they do by default.
//
// The labels must have the label type of the graph. A label that isn't in the
// graph, or that has another type, such as an int for a graph of int64
// labels, makes BiasedWalks return gograph.ErrVertexDoesNotExist.
func WithSources[T comparable](labels ...T) WalkOption {
	return func(o *walkOptions) {
		o.sources = nil
		if len(labels) > 0 {
			o.sources = labels
		}
	}
}

// WithRand sets the source of randomness. The same graph, options and source
// state give the same walks. When r is nil, which is the default, the walks
// use a generator that BiasedWalks seeds from crypto/rand.
func WithRand(r *rand.Rand) WalkOption {
	return func(o *walkOptions) { o.rand = r }
}

// BiasedWalks returns random walks over the graph that also look at the vertex
// they just left, as node2vec does. By default it returns 10 walks of up to 10
// vertices, and the walks begin at every vertex in turn, in the order of
// GetAllVertices, so a graph with more than 10 vertices needs WithWalks to
// begin at each of them.
//
// A step from the current vertex v, reached from t, picks a neighbor x of v
// with a probability proportional to the weight of the edge to x times:
//
//   - 1/p when x is t, see WithReturn
//   - 1 when x is a neighbor of t
//   - 1/q otherwise, see WithInOut
//
// The first step has no previous vertex and uses the edge weights alone. With
// p and q equal to 1, the default, so does every other step, as in
// NewRandomWalkIterator.
//
// Walks follow outgoing edges in a directed graph and edges in either
// direction in an undirected one. Without gograph.Weighted(), every edge has a
// weight of 1, whatever weight it stores. With it, an edge with a weight of
// zero or less is never picked, unless none of the edges of the vertex has a
// positive weight. Then each of them has an equal chance. An edge with a
// weight of positive infinity is picked over any edge with a finite weight.
//
// A walk that reaches a vertex without outgoing edges ends there, so it can be
// shorter than WithWalkLength asks for. The vertices are the graph's own. A
// graph without vertices gives no walks.
//
// A source that isn't in the graph returns gograph.ErrVertexDoesNotExist. See
// the options for the other errors.
//
// A step takes O(OutDegree) time for the current and the previous vertex, so
// n walks of length l take O(n·l·d) time for a largest out-degree d. The
// neighbors of a vertex and the weights of its edges are read once and kept,
// so extra space is O(V+E) for the part of the graph the walks reach, plus
// the walks returned.
func BiasedWalks[T comparable](g gograph.Graph[T], opts ...WalkOption) ([][]*gograph.Vertex[T], error) {
	o := walkOptions{walks: 10, length: 10, p: 1, q: 1}
	for _, opt := range opts {
		opt(&o)
	}
	if o.walks < 1 || o.length < 1 {
		return nil, ErrInvalidWalk
	}
	if !isPositiveFinite(o.p) || !isPositiveFinite(o.q) {
		return nil, ErrInvalidBias
	}

	sources, err := walkSources(g, o.sources, o.walks)
	if err != nil {
		return nil, err
	}
	if len(sources) == 0 {
		return [][]*gograph.Vertex[T]{}, nil
	}

	w := newBiasedWalker(g, o)
	out := make([][]*gograph.Vertex[T], 0, o.walks)
	for i := range o.walks {
		out = append(out, w.walk(sources[i%len(sources)], o.length))
	}
	return out, nil
}

func isPositiveFinite(f float64) bool {
	return f > 0 && !math.IsInf(f, 1)
}

// walkSources returns the vertices of the labels. When labels is nil, it
// returns the first n vertices of the graph, or all of them if there are
// fewer, since n walks begin at no more than n vertices.
func walkSources[T comparable](g gograph.Graph[T], labels any, n int) ([]*gograph.Vertex[T], error) {
	if labels == nil {
		out := make([]*gograph.Vertex[T], 0, min(n, int(g.Order())))
		for v := range gograph.Vertices(g) {
			if len(out) == n {
				break
			}
			out = append(out, v)
		}
		return out, nil
	}

	typed, ok := labels.([]T)
	if !ok {
		return nil, gograph.ErrVertexDoesNotExist
	}
	out := make([]*gograph.Vertex[T], 0, len(typed))
	for _, label := range typed {
		v := g.GetVertexByID(label)
		if v == nil {
			return nil, gograph.ErrVertexDoesNotExist
		}
		out = append(out, v)
	}
	return out, nil
}

// biasedWalker draws the steps of the walks. It numbers the vertices in the
// order the walks meet them, and reads the neighbors of a vertex, and the
// weights of the edges to them, once: the first time a walk steps from it.
type biasedWalker[T comparable] struct {
	graph    gograph.Graph[T]
	weighted bool
	biased   bool // whether p or q isn't 1.
	rand     *rand.Rand

	// the logarithms of the factors 1/p and 1/q. The factor of a neighbor of
	// the previous vertex is 1, so its logarithm is 0.
	back, far float64

	// A vertex is its number from here on. The index is by vertex and not by
	// label, so no label is hashed.
	indexOf  map[*gograph.Vertex[T]]int32
	vertices []*gograph.Vertex[T]
	lists    []walkList

	// to holds the neighbors of the vertices read so far, one vertex after
	// the other. In a weighted graph, logs holds the logarithm of the weight
	// of the edge to each of them.
	to   []int32
	logs []float64

	// seen[x] is stamp when x is a neighbor of the vertex the walk just left.
	seen  []int
	stamp int

	weights []float64 // the weight of each candidate of the current step.
	path    []int32   // the walk so far.
}

// walkList says where the neighbors of a vertex are in to and logs.
type walkList struct {
	start int
	count int32
	read  bool
	flat  bool // no edge has a positive weight, so each is equally likely.
}

func newBiasedWalker[T comparable](g gograph.Graph[T], o walkOptions) *biasedWalker[T] {
	w := &biasedWalker[T]{
		graph:    g,
		weighted: g.IsWeighted(),
		rand:     o.rand,
		back:     -logOf(o.p),
		far:      -logOf(o.q),
	}
	w.biased = w.back != 0 || w.far != 0
	if w.rand == nil {
		// One seed from crypto/rand for the whole call, in place of a read
		// from it for every step.
		var seed [32]byte
		_, _ = crand.Read(seed[:])
		w.rand = rand.New(rand.NewChaCha8(seed)) //nolint:gosec // seeded from crypto/rand
	}

	// Walks with at least as many vertices as the graph are likely to read
	// most of it, so they get room for all of it at once. Fewer walks start
	// small and grow with what they read.
	vertices, edges := 0, 0
	if n := int(g.Order()); o.walks >= n/o.length {
		vertices, edges = n, int(g.Size())
	}
	w.indexOf = make(map[*gograph.Vertex[T]]int32, vertices)
	w.vertices = make([]*gograph.Vertex[T], 0, vertices)
	w.lists = make([]walkList, 0, vertices)
	w.to = make([]int32, 0, edges)
	if w.weighted {
		w.logs = make([]float64, 0, edges)
	}
	if w.biased {
		w.seen = make([]int, 0, vertices)
	}
	return w
}

func (w *biasedWalker[T]) walk(start *gograph.Vertex[T], length int) []*gograph.Vertex[T] {
	previous, current := int32(-1), w.number(start)
	w.path = append(w.path[:0], current)
	for len(w.path) < length {
		next := w.step(previous, current)
		if next < 0 {
			break
		}
		w.path = append(w.path, next)
		previous, current = current, next
	}

	// the length is known now, so the walk is allocated once
	walk := make([]*gograph.Vertex[T], len(w.path))
	for i, v := range w.path {
		walk[i] = w.vertices[v]
	}
	return walk
}

// number returns the number of v, and gives it the next one if it has none.
func (w *biasedWalker[T]) number(v *gograph.Vertex[T]) int32 {
	if i, ok := w.indexOf[v]; ok {
		return i
	}
	i := int32(len(w.vertices)) //nolint:gosec // a vertex number fits in int32
	w.indexOf[v] = i
	w.vertices = append(w.vertices, v)
	w.lists = append(w.lists, walkList{})
	if w.biased {
		w.seen = append(w.seen, 0)
	}
	return i
}

// neighbors returns the neighbors of vertex i. The first call for a vertex
// reads them from the graph, with the weights of the edges to them.
func (w *biasedWalker[T]) neighbors(i int32) walkList {
	if w.lists[i].read {
		return w.lists[i]
	}

	v := w.vertices[i]
	start := len(w.to)
	var largest float64
	for x := range v.AllNeighbors() {
		weight := 1.0
		if w.weighted {
			edge := w.graph.GetEdge(v, x)
			if edge == nil {
				continue
			}
			weight = edge.Weight()
			w.logs = append(w.logs, weight)
		}
		w.to = append(w.to, w.number(x))
		if weight > largest {
			largest = weight
		}
	}
	list := walkList{
		start: start,
		count: int32(len(w.to) - start), //nolint:gosec // a number of neighbors fits in int32
		read:  true,
		flat:  largest <= 0,
	}

	// the largest weight is known now, so the weights can become logarithms
	if w.weighted && !list.flat {
		for j := start; j < len(w.logs); j++ {
			w.logs[j] = logWeight(w.logs[j], largest)
		}
	}

	w.lists[i] = list
	return list
}

// step picks the vertex after current, or returns -1 if current has no
// outgoing edge. previous is -1 in the first step of a walk.
func (w *biasedWalker[T]) step(previous, current int32) int32 {
	list := w.neighbors(current)
	to := w.to[list.start : list.start+int(list.count)]
	if len(to) == 0 {
		return -1
	}
	if list.flat {
		return to[w.rand.IntN(len(to))]
	}
	biased := w.biased && previous >= 0
	if !w.weighted && !biased {
		// Every candidate has a weight of 1, so the random weight in
		// [0, len(to)) falls on the candidate at its whole part.
		return to[int(w.rand.Float64()*float64(len(to)))]
	}
	if biased {
		w.mark(previous)
	}

	// Adding logarithms instead of multiplying keeps the products from
	// overflowing or all becoming 0. Dividing them by the largest product
	// then gives at least one neighbor a weight of 1.
	w.weights = w.weights[:0]
	best := math.Inf(-1)
	for j, x := range to {
		var weight float64 // the logarithm of the weight 1 of an unweighted edge
		if w.weighted {
			weight = w.logs[list.start+j]
		}
		if biased && !math.IsInf(weight, -1) {
			switch {
			case x == previous:
				weight += w.back
			case w.seen[x] != w.stamp:
				weight += w.far
			}
		}
		w.weights = append(w.weights, weight)
		best = max(best, weight)
	}
	var total float64
	for j := range w.weights {
		w.weights[j] = math.Exp(w.weights[j] - best)
		total += w.weights[j]
	}

	// find the neighbor that corresponds to a random weight in [0, total)
	target := w.rand.Float64() * total
	last := int32(-1)
	for j, x := range to {
		if w.weights[j] == 0 {
			continue
		}
		if target -= w.weights[j]; target < 0 {
			return x
		}
		last = x
	}

	// rounding can leave a remainder after the last neighbor
	return last
}

// mark sets seen to stamp for the neighbors of vertex i, which a walk has
// stepped from, so they are read already.
func (w *biasedWalker[T]) mark(i int32) {
	w.stamp++
	list := w.lists[i]
	for _, x := range w.to[list.start : list.start+int(list.count)] {
		w.seen[x] = w.stamp
	}
}

// logOf returns the logarithm of a positive, finite x. On some platforms,
// math.Log is wrong for numbers below the smallest normal float64, so x is
// split into a fraction and an exponent first.
func logOf(x float64) float64 {
	fraction, exponent := math.Frexp(x)
	return math.Log(fraction) + float64(exponent)*math.Ln2
}

// logWeight returns the logarithm of the weight, or negative infinity for a
// weight that is never picked. If the largest weight is infinite, only
// infinite weights are picked, each with a logarithm of 0.
func logWeight(weight, largest float64) float64 {
	switch {
	case !(weight > 0):
		return math.Inf(-1)
	case !math.IsInf(largest, 1):
		return logOf(weight)
	case math.IsInf(weight, 1):
		return 0
	default:
		return math.Inf(-1)
	}
}
