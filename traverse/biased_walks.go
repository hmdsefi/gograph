package traverse

import (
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
// use crypto/rand, as NewRandomWalkIterator does.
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
// A step takes O(OutDegree) time, so n walks of length l take O(n·l·d) time
// for a largest out-degree d. Extra space is O(V+d), plus the walks returned.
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

	sources, err := walkSources(g, o.sources)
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

// walkSources returns the vertices of the labels, or every vertex of the
// graph when labels is nil.
func walkSources[T comparable](g gograph.Graph[T], labels any) ([]*gograph.Vertex[T], error) {
	if labels == nil {
		return g.GetAllVertices(), nil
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

// biasedWalker draws the steps of the walks. It keeps its buffers between
// steps.
type biasedWalker[T comparable] struct {
	graph    gograph.Graph[T]
	weighted bool
	rand     *rand.Rand

	// the logarithms of the factors 1/p and 1/q. The factor of a neighbor of
	// the previous vertex is 1, so its logarithm is 0.
	back, far float64

	neighbors []*gograph.Vertex[T] // the candidates of the current step.
	weights   []float64            // the weight of each candidate.
}

func newBiasedWalker[T comparable](g gograph.Graph[T], o walkOptions) *biasedWalker[T] {
	return &biasedWalker[T]{
		graph:    g,
		weighted: g.IsWeighted(),
		rand:     o.rand,
		back:     -logOf(o.p),
		far:      -logOf(o.q),
	}
}

func (w *biasedWalker[T]) walk(start *gograph.Vertex[T], length int) []*gograph.Vertex[T] {
	walk := []*gograph.Vertex[T]{start}
	var previous *gograph.Vertex[T]
	current := start
	for len(walk) < length {
		next := w.step(previous, current)
		if next == nil {
			break
		}
		walk = append(walk, next)
		previous, current = current, next
	}
	return walk
}

// step picks the vertex after current, or returns nil if current has no
// outgoing edge. previous is nil in the first step of a walk.
func (w *biasedWalker[T]) step(previous, current *gograph.Vertex[T]) *gograph.Vertex[T] {
	largest := w.collect(current)
	if len(w.neighbors) == 0 {
		return nil
	}
	if largest <= 0 {
		return w.neighbors[w.index(len(w.neighbors))]
	}

	// Adding logarithms instead of multiplying keeps the products from
	// overflowing or all becoming 0. Dividing them by the largest product
	// then gives at least one neighbor a weight of 1.
	best := math.Inf(-1)
	for i, x := range w.neighbors {
		w.weights[i] = logWeight(w.weights[i], largest)
		if !math.IsInf(w.weights[i], -1) {
			w.weights[i] += w.bias(previous, x)
		}
		best = max(best, w.weights[i])
	}
	var total float64
	for i := range w.weights {
		w.weights[i] = math.Exp(w.weights[i] - best)
		total += w.weights[i]
	}

	// find the neighbor that corresponds to a random weight in [0, total)
	target := w.fraction() * total
	var last *gograph.Vertex[T]
	for i, x := range w.neighbors {
		if w.weights[i] == 0 {
			continue
		}
		if target -= w.weights[i]; target < 0 {
			return x
		}
		last = x
	}

	// rounding can leave a remainder after the last neighbor
	return last
}

// collect fills the buffers with the neighbors of v and the weights of the
// edges to them, and returns the largest weight.
func (w *biasedWalker[T]) collect(v *gograph.Vertex[T]) float64 {
	w.neighbors, w.weights = w.neighbors[:0], w.weights[:0]
	var largest float64
	for x := range v.AllNeighbors() {
		weight := 1.0
		if w.weighted {
			edge := w.graph.GetEdge(v, x)
			if edge == nil {
				continue
			}
			weight = edge.Weight()
		}
		w.neighbors = append(w.neighbors, x)
		w.weights = append(w.weights, weight)
		if weight > largest {
			largest = weight
		}
	}
	return largest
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

// bias returns the logarithm of the factor for a step to x after a step from previous.
func (w *biasedWalker[T]) bias(previous, x *gograph.Vertex[T]) float64 {
	switch {
	case previous == nil:
		return 0
	case x.Label() == previous.Label():
		return w.back
	case w.graph.GetEdge(previous, x) != nil:
		return 0
	default:
		return w.far
	}
}

// index returns a random integer in [0, n).
func (w *biasedWalker[T]) index(n int) int {
	if w.rand == nil {
		return randomIndex(n)
	}
	return w.rand.IntN(n)
}

// fraction returns a random number in [0, 1).
func (w *biasedWalker[T]) fraction() float64 {
	if w.rand == nil {
		return randomFraction()
	}
	return w.rand.Float64()
}
