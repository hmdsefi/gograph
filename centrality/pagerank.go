package centrality

import (
	"errors"
	"math"

	"github.com/hmdsefi/gograph"
)

var (
	// ErrInvalidDamping is returned when the damping factor isn't in [0, 1).
	ErrInvalidDamping = errors.New("damping factor is not in [0, 1)")

	// ErrInvalidTolerance is returned when the tolerance is negative or NaN.
	ErrInvalidTolerance = errors.New("tolerance is negative or not a number")

	// ErrInvalidMaxIterations is returned when the maximum number of iterations
	// is below 1.
	ErrInvalidMaxIterations = errors.New("maximum number of iterations is below 1")
)

// Option configures PageRank and PersonalizedPageRank.
type Option func(*options)

type options struct {
	damping       float64
	tolerance     float64
	maxIterations int
}

// WithDamping sets the chance that the walk follows an edge instead of
// restarting. The default is 0.85. A d outside [0, 1) returns
// ErrInvalidDamping.
func WithDamping(d float64) Option {
	return func(o *options) { o.damping = d }
}

// WithTolerance sets when the iteration stops: once no score moves by more
// than t. The default is 1e-6. On a graph with many vertices the scores are
// small, since they sum to 1, so telling them apart needs a smaller tolerance.
// A t that is negative or NaN returns ErrInvalidTolerance.
func WithTolerance(t float64) Option {
	return func(o *options) { o.tolerance = t }
}

// WithMaxIterations sets after how many iterations to stop even if the scores
// still move by more than the tolerance. The default is 100. An n below 1
// returns ErrInvalidMaxIterations.
func WithMaxIterations(n int) Option {
	return func(o *options) { o.maxIterations = n }
}

func newOptions(opts []Option) (options, error) {
	o := options{damping: 0.85, tolerance: 1e-6, maxIterations: 100}
	for _, opt := range opts {
		opt(&o)
	}

	switch {
	case !(o.damping >= 0 && o.damping < 1):
		return o, ErrInvalidDamping
	case !(o.tolerance >= 0):
		return o, ErrInvalidTolerance
	case o.maxIterations < 1:
		return o, ErrInvalidMaxIterations
	}
	return o, nil
}

// PageRank scores every vertex by the share of time a random walk spends
// there. The scores are positive and sum to 1.
//
// At each step the walk follows an edge of its current vertex, with the
// probability set by WithDamping, or else restarts at a vertex picked
// uniformly at random. A walk at a vertex without outgoing edges always
// restarts.
//
// The walk follows outgoing edges in a directed graph, and edges in either
// direction in an undirected one. Without gograph.Weighted(), each edge of a
// vertex is equally likely, whatever weight it stores. With it, the chance of
// an edge is proportional to its weight, and an edge with a weight of zero or
// less is never followed. A vertex with only such edges counts as having none.
// If a vertex has edges with a weight of positive infinity, the walk follows
// only those, each with an equal chance.
//
// The scores come from power iteration, so they are approximate. It stops once
// no score moves by more than the tolerance, or after the maximum number of
// iterations, and returns the scores it has by then in both cases. There is no
// randomness: the same graph gives the same scores on every run.
//
// For an empty graph, PageRank returns an empty map. See the options for the
// errors.
//
// It takes O(V+E) time per iteration and O(V+E) space.
func PageRank[T comparable](g gograph.Graph[T], opts ...Option) (map[T]float64, error) {
	o, err := newOptions(opts)
	if err != nil {
		return nil, err
	}

	vertices := g.GetAllVertices()
	restart := make([]float64, len(vertices))
	for i := range restart {
		restart[i] = 1 / float64(len(vertices))
	}
	return rank(g, vertices, restart, o), nil
}

// PersonalizedPageRank is PageRank for a walk that restarts at one of sources,
// each with an equal chance, instead of at any vertex. So the scores say how
// closely each vertex relates to the sources. They sum to 1, and a vertex that
// can't be reached from any source has a score of 0.
//
// A source given more than once counts once. If sources is empty, or one of
// them isn't in the graph, PersonalizedPageRank returns
// gograph.ErrVertexDoesNotExist.
//
// Everything else, including the time and space it takes, is as in PageRank.
func PersonalizedPageRank[T comparable](g gograph.Graph[T], sources []T, opts ...Option) (map[T]float64, error) {
	o, err := newOptions(opts)
	if err != nil {
		return nil, err
	}

	distinct := make(map[T]struct{}, len(sources))
	for _, label := range sources {
		if g.GetVertexByID(label) == nil {
			return nil, gograph.ErrVertexDoesNotExist
		}
		distinct[label] = struct{}{}
	}
	if len(distinct) == 0 {
		return nil, gograph.ErrVertexDoesNotExist
	}

	vertices := g.GetAllVertices()
	restart := make([]float64, len(vertices))
	for i, v := range vertices {
		if _, ok := distinct[v.Label()]; ok {
			restart[i] = 1 / float64(len(distinct))
		}
	}
	return rank(g, vertices, restart, o), nil
}

// rank runs the power iteration. restart holds the chance of restarting at
// each vertex, and is where the walk begins too.
func rank[T comparable](g gograph.Graph[T], vertices []*gograph.Vertex[T], restart []float64, o options) map[T]float64 {
	s := listSteps(g, vertices)
	scores := append([]float64(nil), restart...)
	next := make([]float64, len(vertices))
	for range o.maxIterations {
		if s.iterate(scores, next, restart, o.damping) <= o.tolerance {
			scores = next
			break
		}
		scores, next = next, scores
	}

	result := make(map[T]float64, len(vertices))
	for i, v := range vertices {
		result[v.Label()] = scores[i]
	}
	return result
}

// steps holds the edges the walk can follow. Those of vertex i are at
// start[i] up to start[i+1]: to is where each leads, and chance is how likely
// it is among them. The chances of a vertex sum to 1.
type steps struct {
	start  []int
	to     []int
	chance []float64
}

func listSteps[T comparable](g gograph.Graph[T], vertices []*gograph.Vertex[T]) steps {
	index := make(map[T]int, len(vertices))
	edges := 0
	for i, v := range vertices {
		index[v.Label()] = i
		edges += v.OutDegree()
	}

	s := steps{
		start:  make([]int, 1, len(vertices)+1),
		to:     make([]int, 0, edges),
		chance: make([]float64, 0, edges),
	}
	weighted := g.IsWeighted()
	for _, v := range vertices {
		first := len(s.to)
		for x := range v.AllNeighbors() {
			weight := 1.0
			if weighted {
				weight = g.GetEdge(v, x).Weight()
			}
			if weight > 0 {
				s.to = append(s.to, index[x.Label()])
				s.chance = append(s.chance, weight)
			}
		}
		toChances(s.chance[first:])
		s.start = append(s.start, len(s.to))
	}
	return s
}

// toChances scales positive weights so that they sum to 1. It divides by the
// largest weight first, which keeps the total from overflowing.
func toChances(weights []float64) {
	var largest, total float64
	for _, w := range weights {
		largest = max(largest, w)
	}
	for i, w := range weights {
		switch {
		case !math.IsInf(largest, 1):
			weights[i] = w / largest
		case math.IsInf(w, 1):
			weights[i] = 1
		default:
			weights[i] = 0
		}
		total += weights[i]
	}
	for i := range weights {
		weights[i] /= total
	}
}

// iterate writes the scores after one more step of the walk to next, and
// returns the largest change of a score.
func (s steps) iterate(scores, next, restart []float64, damping float64) float64 {
	clear(next)
	stuck := 0.0 // the share of the walk at vertices without an edge to follow.
	for i, score := range scores {
		first, end := s.start[i], s.start[i+1]
		if first == end {
			stuck += score
			continue
		}
		for e := first; e < end; e++ {
			next[s.to[e]] += score * s.chance[e]
		}
	}

	restarts := 1 - damping + damping*stuck
	var change float64
	for i := range next {
		next[i] = damping*next[i] + restarts*restart[i]
		change = max(change, math.Abs(next[i]-scores[i]))
	}
	return change
}
