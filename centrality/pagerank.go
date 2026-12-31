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
	return rank(g, vertices, indexVertices(vertices), restart, o), nil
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

	vertices := g.GetAllVertices()
	indexOf := indexVertices(vertices)

	// restart marks each source with 1 first, so a source given twice is
	// counted once, and gets its share once the number of sources is known.
	restart := make([]float64, len(vertices))
	distinct := make([]int32, 0, len(sources))
	for _, label := range sources {
		i, ok := indexOf[g.GetVertexByID(label)]
		if !ok {
			return nil, gograph.ErrVertexDoesNotExist
		}
		if restart[i] == 0 {
			restart[i] = 1
			distinct = append(distinct, i)
		}
	}
	if len(distinct) == 0 {
		return nil, gograph.ErrVertexDoesNotExist
	}
	for _, i := range distinct {
		restart[i] = 1 / float64(len(distinct))
	}
	return rank(g, vertices, indexOf, restart, o), nil
}

// rank runs the power iteration. restart holds the chance of restarting at
// each vertex, and is where the walk begins too.
func rank[T comparable](
	g gograph.Graph[T], vertices []*gograph.Vertex[T], indexOf map[*gograph.Vertex[T]]int32, restart []float64, o options,
) map[T]float64 {
	s := listSteps(g, vertices, indexOf)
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

// indexVertices numbers the vertices by their place in GetAllVertices. The
// index is by vertex and not by label: AllNeighbors and the ends of an edge
// are the graph's own vertices, so they are found without reading their
// labels, and a label that isn't equal to itself, such as NaN, is found too.
func indexVertices[T comparable](vertices []*gograph.Vertex[T]) map[*gograph.Vertex[T]]int32 {
	indexOf := make(map[*gograph.Vertex[T]]int32, len(vertices))
	for i, v := range vertices {
		indexOf[v] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
	return indexOf
}

// steps holds the edges the walk can follow. Those of vertex i are at
// start[i] up to start[i+1], and to is where each leads. In a weighted graph,
// chance is how likely each one is among the edges of its vertex, and the
// chances of a vertex sum to 1. In an unweighted graph chance is nil, and
// every edge of a vertex is equally likely.
type steps struct {
	start  []int32
	to     []int32
	chance []float64
}

func listSteps[T comparable](g gograph.Graph[T], vertices []*gograph.Vertex[T], indexOf map[*gograph.Vertex[T]]int32) steps {
	edges := 0
	for _, v := range vertices {
		edges += v.OutDegree()
	}
	s := steps{start: make([]int32, len(vertices)+1), to: make([]int32, 0, edges)}

	if !g.IsWeighted() {
		for i, v := range vertices {
			for x := range v.AllNeighbors() {
				s.to = append(s.to, indexOf[x])
			}
			s.start[i+1] = int32(len(s.to)) //nolint:gosec // an edge number fits in int32
		}
		return s
	}

	// Edges gives the edges grouped by their source, in the order of
	// vertices, so source only moves forward.
	s.chance = make([]float64, 0, edges)
	source := 0
	read := func(batch []*gograph.Edge[T]) {
		for _, e := range batch {
			for vertices[source] != e.Source() {
				source = s.end(source)
			}
			if weight := e.Weight(); weight > 0 {
				s.to = append(s.to, indexOf[e.Destination()])
				s.chance = append(s.chance, weight)
			}
		}
	}

	// Every edge is an object of its own on the heap, so reading its weight
	// is likely a cache miss. Reading a batch of edges in a loop of its own
	// is about twice as fast as reading each one inside the loop over Edges,
	// between the map lookups that find the next edge.
	batch := make([]*gograph.Edge[T], 0, 64)
	for e := range gograph.Edges(g) {
		batch = append(batch, e)
		if len(batch) == cap(batch) {
			read(batch)
			batch = batch[:0]
		}
	}
	read(batch)
	for source < len(vertices) {
		source = s.end(source)
	}
	return s
}

// end closes the steps of vertex i, which are the last ones added: it turns
// their weights into chances and marks where the steps of the next vertex
// start. It returns the number of that vertex.
func (s *steps) end(i int) int {
	toChances(s.chance[s.start[i]:])
	s.start[i+1] = int32(len(s.to)) //nolint:gosec // an edge number fits in int32
	return i + 1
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
		switch {
		case first == end:
			stuck += score
		case s.chance == nil:
			// Every edge of the vertex gets the same share of its score.
			share := score * (1 / float64(end-first))
			for _, x := range s.to[first:end] {
				next[x] += share
			}
		default:
			chance := s.chance[first:end]
			for e, x := range s.to[first:end] {
				next[x] += score * chance[e]
			}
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
