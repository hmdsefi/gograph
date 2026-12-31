package partition

import (
	"errors"
	"math"

	"github.com/hmdsefi/gograph"
)

// ErrInvalidResolution is returned when the resolution isn't a positive, finite
// number.
var ErrInvalidResolution = errors.New("resolution is not a positive, finite number")

// LouvainOption configures Louvain.
type LouvainOption func(*louvainOptions)

type louvainOptions struct {
	resolution float64
}

// WithResolution sets how strongly Louvain favors small communities. The
// default is 1. An r above 1 favors smaller communities, and an r below 1 larger
// ones. An r that isn't positive and finite returns ErrInvalidResolution.
func WithResolution(r float64) LouvainOption {
	return func(o *louvainOptions) { o.resolution = r }
}

// Louvain splits the graph into communities: groups of vertices with more, or
// heavier, edges between them than their degrees alone would explain. It
// returns the graph's own vertices. The members of a community are in the order
// of GetAllVertices, and the communities are in the order of their first member.
//
// The measure of a split is its modularity, and Louvain raises it greedily. So
// the result is a good split and not always the best one. Its modularity is at
// least that of the split where every vertex is alone. There is no randomness:
// a graph built the same way gives the same communities on every run.
//
// Every community is connected, so vertices in different components are never
// together, and an isolated vertex is a community of its own.
//
// The weight of an edge is the strength of the connection. Without
// gograph.Weighted(), every edge counts as 1, whatever weight it stores. With
// it, edges with a weight of zero or less are ignored, as if they weren't in
// the graph. If there are edges with a weight of positive infinity, only those
// count, each as 1.
//
// A directed graph is read as undirected. If there are edges in both directions
// between two vertices, their weights are added up. A self-loop adds to the
// degree of its vertex, and joins it to no other.
//
// For an empty graph, Louvain returns nil. See WithResolution for the error.
//
// It takes O(V + E) space, and at most O(V + E) time for each pass over the
// vertices. The number of passes has no useful bound, but is small in practice.
func Louvain[T comparable](g gograph.Graph[T], opts ...LouvainOption) ([][]*gograph.Vertex[T], error) {
	o := louvainOptions{resolution: 1}
	for _, opt := range opts {
		opt(&o)
	}
	if !(o.resolution > 0) || math.IsInf(o.resolution, 1) {
		return nil, ErrInvalidResolution
	}

	vertices := g.GetAllVertices()
	if len(vertices) == 0 {
		return nil, nil
	}

	// Every round joins the vertices of links into communities, and the next
	// round does the same with those communities as its vertices. community is
	// where each vertex of g is by now.
	links := newLinks(vertices, readArcs(g, vertices), g.IsDirected())
	community := make([]int32, len(vertices))
	for i := range community {
		community[i] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
	count := len(vertices)
	for {
		joined, n := links.connected(links.join(o.resolution))
		if n == count {
			break
		}
		for i, c := range community {
			community[i] = joined[c]
		}
		links, count = links.merge(joined, n), n
	}

	size := make([]int, count)
	for _, c := range community {
		size[c]++
	}
	result := make([][]*gograph.Vertex[T], count)
	for i, v := range vertices {
		c := community[i]
		if result[c] == nil {
			result[c] = make([]*gograph.Vertex[T], 0, size[c])
		}
		result[c] = append(result[c], v)
	}
	return result, nil
}

// links holds how strongly the vertices are connected. The neighbors of vertex
// i are to[start[i]:start[i+1]], each of them once and without i itself, and
// weight is the strength of each connection. It is stored at both ends.
//
// loop is twice the weight of the self-loop of each vertex, since both of its
// ends are at that vertex. For a vertex that stands for a community, it is the
// weight of the connections inside, from both ends.
type links struct {
	start  []int32
	to     []int32
	weight []float64
	loop   []float64
}

// arcs lists the edges by their source. Those of vertex i are at start[i] up to
// start[i+1]. All weights are above 0 and at most 1.
type arcs struct {
	start  []int32
	to     []int32
	weight []float64
}

// readArcs reads the edges that count, in the order of the vertices. An
// undirected edge is listed by both of its ends.
func readArcs[T comparable](g gograph.Graph[T], vertices []*gograph.Vertex[T]) arcs {
	// The index is by vertex and not by label, as in newNeighborLists.
	indexOf := make(map[*gograph.Vertex[T]]int32, len(vertices))
	total := 0
	for i, v := range vertices {
		indexOf[v] = int32(i) //nolint:gosec // a vertex number fits in int32
		total += v.OutDegree()
	}
	a := arcs{
		start:  make([]int32, len(vertices)+1),
		to:     make([]int32, 0, total),
		weight: make([]float64, 0, total),
	}

	if !g.IsWeighted() {
		for i, v := range vertices {
			for neighbor := range v.AllNeighbors() {
				a.to = append(a.to, indexOf[neighbor])
				a.weight = append(a.weight, 1)
			}
			a.start[i+1] = int32(len(a.to)) //nolint:gosec // an edge number fits in int32
		}
		return a
	}

	// Edges gives the edges grouped by their source, in the order of vertices,
	// so source only moves forward.
	source := 0
	for e := range gograph.Edges(g) {
		for vertices[source] != e.Source() {
			source++
			a.start[source] = int32(len(a.to)) //nolint:gosec // an edge number fits in int32
		}
		if weight := e.Weight(); weight > 0 {
			a.to = append(a.to, indexOf[e.Destination()])
			a.weight = append(a.weight, weight)
		}
	}
	for source < len(vertices) {
		source++
		a.start[source] = int32(len(a.to)) //nolint:gosec // an edge number fits in int32
	}
	a.scale()
	return a
}

// scale brings the weights down to at most 1, so that adding them up can't
// overflow. It divides by a power of 2, which doesn't round them. If some
// weights are infinite, those become 1 and the others 0.
func (a arcs) scale() {
	var largest float64
	for _, w := range a.weight {
		largest = max(largest, w)
	}
	_, exponent := math.Frexp(largest)
	for i, w := range a.weight {
		switch {
		case !math.IsInf(largest, 1):
			a.weight[i] = math.Ldexp(w, -exponent)
		case math.IsInf(w, 1):
			a.weight[i] = 1
		default:
			a.weight[i] = 0
		}
	}
}

func newLinks[T comparable](vertices []*gograph.Vertex[T], a arcs, directed bool) links {
	n := len(vertices)
	if directed {
		a = a.bothWays()
	}

	// Keep each neighbor once, with the sum of its weights, and close the gaps.
	// place is one more than where the last vertex that has this neighbor
	// keeps it.
	l := links{start: make([]int32, n+1), to: a.to[:0], weight: a.weight[:0], loop: make([]float64, n)}
	place := make([]int32, n)
	for i := range n {
		for e := a.start[i]; e < a.start[i+1]; e++ {
			j, w := a.to[e], a.weight[e]
			switch {
			case w == 0: // next to an infinite weight, or to one that is far larger
			case int(j) == i:
				l.loop[i] += w
			case place[j] > l.start[i]:
				l.weight[place[j]-1] += w
			default:
				l.to = append(l.to, j)
				l.weight = append(l.weight, w)
				place[j] = int32(len(l.to)) //nolint:gosec // an edge number fits in int32
			}
		}
		l.start[i+1] = int32(len(l.to)) //nolint:gosec // an edge number fits in int32
	}
	if !directed {
		// An undirected self-loop is listed once, and has both ends here.
		for i := range l.loop {
			l.loop[i] *= 2
		}
	}
	return l
}

// bothWays lists every edge at its destination too. A self-loop is then listed
// twice by its vertex.
func (a arcs) bothWays() arcs {
	n := len(a.start) - 1
	b := arcs{start: make([]int32, n+1), to: make([]int32, 2*len(a.to)), weight: make([]float64, 2*len(a.to))}
	for i := range n {
		for _, j := range a.to[a.start[i]:a.start[i+1]] {
			b.start[i+1]++
			b.start[j+1]++
		}
	}
	for i := range n {
		b.start[i+1] += b.start[i]
	}
	next := append([]int32(nil), b.start[:n]...)
	for i := range n {
		for e := a.start[i]; e < a.start[i+1]; e++ {
			j, w := a.to[e], a.weight[e]
			b.to[next[i]], b.weight[next[i]] = j, w
			next[i]++
			b.to[next[j]], b.weight[next[j]] = int32(i), w //nolint:gosec // a vertex number fits in int32
			next[j]++
		}
	}
	return b
}

// join puts every vertex in a community of its own, and then moves one vertex
// at a time to the community of a neighbor where that raises the modularity
// most. It returns the community of each vertex.
//
// After the first pass, a vertex gets another turn only when a neighbor has
// moved to a different community than its own, since that is what usually makes
// a move worthwhile. Going over every vertex until none moves gives about the
// same modularity, and takes far longer on a graph without clear communities.
func (l links) join(resolution float64) []int32 {
	n := len(l.loop)
	community := make([]int32, n)
	degree := make([]float64, n)
	var total float64
	for i := range n {
		community[i] = int32(i) //nolint:gosec // a vertex number fits in int32
		degree[i] = l.loop[i]
		for _, w := range l.weight[l.start[i]:l.start[i+1]] {
			degree[i] += w
		}
		total += degree[i]
	}

	// turns holds the vertices to look at in this pass, and next those that get
	// another turn in the one after. waiting marks the vertices in either that
	// haven't had theirs.
	turns := append([]int32(nil), community...)
	var next []int32
	waiting := make([]bool, n)
	for i := range waiting {
		waiting[i] = true
	}

	// sum is the total degree of each community. link is the weight between the
	// vertex at hand and each community in near, and -1 for all others.
	sum := make([]float64, n)
	link := make([]float64, n)
	for c := range link {
		link[c] = -1
	}
	var near []int32
	for ; len(turns) > 0; turns, next = next, turns[:0] {
		// Add the degrees up again for each pass, so that rounding errors don't
		// build up.
		clear(sum)
		for i, c := range community {
			sum[c] += degree[i]
		}
		for _, i := range turns {
			waiting[i] = false
			from := community[i]
			near = append(near[:0], from)
			link[from] = 0
			for e := l.start[i]; e < l.start[i+1]; e++ {
				c := community[l.to[e]]
				if link[c] < 0 {
					link[c] = 0
					near = append(near, c)
				}
				link[c] += l.weight[e]
			}

			// Joining a community raises the modularity by the weight of the
			// links to it, less the weight expected from the degrees. The vertex
			// only leaves for a gain larger than a rounding error, or it could
			// go back and forth forever.
			sum[from] -= degree[i]
			expected := resolution * degree[i] / total
			best := from
			most := link[from] - expected*sum[from] + 1e-10*degree[i]*max(1, resolution)
			for _, c := range near[1:] {
				if gain := link[c] - expected*sum[c]; gain > most {
					best, most = c, gain
				}
			}
			sum[best] += degree[i]
			for _, c := range near {
				link[c] = -1
			}
			if best == from {
				continue
			}
			community[i] = best
			for _, j := range l.to[l.start[i]:l.start[i+1]] {
				if community[j] != best && !waiting[j] {
					waiting[j] = true
					next = append(next, j)
				}
			}
		}
	}
	return community
}

// connected splits the communities that aren't connected into their components,
// which raises the modularity too. A community can fall apart when the vertex
// that held it together leaves. It returns the community of each vertex and how
// many there are, numbered in the order of their first member.
func (l links) connected(community []int32) ([]int32, int) {
	result := make([]int32, len(community))
	for i := range result {
		result[i] = -1
	}
	count := int32(0)
	var queue []int32
	for i := range community {
		if result[i] >= 0 {
			continue
		}
		result[i] = count
		queue = append(queue[:0], int32(i)) //nolint:gosec // a vertex number fits in int32
		for next := 0; next < len(queue); next++ {
			v := queue[next]
			for _, u := range l.to[l.start[v]:l.start[v+1]] {
				if result[u] < 0 && community[u] == community[v] {
					result[u] = count
					queue = append(queue, u)
				}
			}
		}
		count++
	}
	return result, int(count)
}

// merge returns the links between the communities, with one vertex for each of
// the count communities.
func (l links) merge(community []int32, count int) links {
	// members holds the vertices sorted by community, with a counting sort.
	first := make([]int32, count+1)
	for _, c := range community {
		first[c+1]++
	}
	for c := range count {
		first[c+1] += first[c]
	}
	members := make([]int32, len(community))
	next := append([]int32(nil), first[:count]...)
	for i, c := range community {
		members[next[c]] = int32(i) //nolint:gosec // a vertex number fits in int32
		next[c]++
	}

	m := links{start: make([]int32, count+1), loop: make([]float64, count)}
	place := make([]int32, count) // as in newLinks
	for c := range count {
		for _, i := range members[first[c]:first[c+1]] {
			m.loop[c] += l.loop[i]
			for e := l.start[i]; e < l.start[i+1]; e++ {
				d := community[l.to[e]]
				switch {
				case int(d) == c:
					m.loop[c] += l.weight[e]
				case place[d] > m.start[c]:
					m.weight[place[d]-1] += l.weight[e]
				default:
					m.to = append(m.to, d)
					m.weight = append(m.weight, l.weight[e])
					place[d] = int32(len(m.to)) //nolint:gosec // an edge number fits in int32
				}
			}
		}
		m.start[c+1] = int32(len(m.to)) //nolint:gosec // an edge number fits in int32
	}
	return m
}
