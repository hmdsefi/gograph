package partition

import (
	"errors"

	"github.com/hmdsefi/gograph"
)

// ErrInvalidK is returned when k is below 0.
var ErrInvalidK = errors.New("k is below 0")

// CoreNumbers returns, for each vertex, the largest k such that the vertex
// belongs to the k-core. The k-core is what remains of the graph after
// repeatedly deleting the vertices with fewer than k neighbors, recounting
// after each deletion.
//
// The neighbors of a vertex are the distinct vertices it shares an edge with,
// ignoring direction and self-loops. So directed and undirected graphs use the
// same definition, and two directed edges between the same vertices count once.
// Weights are ignored. A vertex without neighbors has core number 0. Edges of a
// vertex whose label isn't equal to itself, such as NaN, are ignored.
//
// For an empty graph, CoreNumbers returns an empty map.
//
// It uses the algorithm of Batagelj and Zaversnik, which takes O(V + E) time
// and space.
func CoreNumbers[T comparable](g gograph.Graph[T]) map[T]int {
	vertices := g.GetAllVertices()
	cores := coreNumbers(newNeighborLists(vertices, g.IsDirected()))

	result := make(map[T]int, len(vertices))
	for i, v := range vertices {
		result[v.Label()] = int(cores[i])
	}

	return result
}

// KCore returns the vertices of the k-core of the graph, in the order of
// GetAllVertices. These are the vertices whose core number is at least k. See
// CoreNumbers for how neighbors are counted.
//
// The result holds the graph's own vertices. It isn't always connected, since
// the k-core can have several components. If k is 0, KCore returns every vertex.
// If no vertex is in the k-core, or the graph is empty, it returns an empty
// slice. If k is below 0, it returns ErrInvalidK.
//
// It takes O(V + E) time and space.
func KCore[T comparable](g gograph.Graph[T], k int) ([]*gograph.Vertex[T], error) {
	if k < 0 {
		return nil, ErrInvalidK
	}

	vertices := g.GetAllVertices()
	if k == 0 || len(vertices) == 0 {
		// Every vertex is in the 0-core, so there is nothing to count.
		return append(make([]*gograph.Vertex[T], 0, len(vertices)), vertices...), nil
	}

	left, kept := deleteBelow(newNeighborLists(vertices, g.IsDirected()), k)
	core := make([]*gograph.Vertex[T], 0, kept)
	for i, v := range vertices {
		if left[i] >= 0 {
			core = append(core, v)
		}
	}

	return core, nil
}

// deleteBelow deletes the vertices with fewer than k neighbors left until none is
// left to delete. It returns the number of neighbors each vertex has left,
// or -1 for a deleted vertex, and how many vertices are left.
func deleteBelow(n neighborLists, k int) ([]int32, int) {
	vertices := len(n.start) - 1
	left := make([]int32, vertices)
	var deleted []int32
	for i := range left {
		left[i] = n.start[i+1] - n.start[i]
		if int(left[i]) < k {
			left[i] = -1
			deleted = append(deleted, int32(i)) //nolint:gosec // a vertex number fits in int32
		}
	}

	for done := 0; done < len(deleted); done++ {
		for _, u := range n.of(deleted[done]) {
			if left[u] < 0 {
				continue
			}
			left[u]--
			if int(left[u]) < k {
				left[u] = -1
				deleted = append(deleted, u)
			}
		}
	}

	return left, vertices - len(deleted)
}

// coreNumbers returns the core number of each vertex, by its index in the
// neighbor lists. It takes the vertices in increasing order of degree, and
// lowers the degree of the neighbors that are left each time it takes one.
func coreNumbers(n neighborLists) []int32 {
	// degree starts as the number of neighbors, and ends as the core number.
	degree := make([]int32, len(n.start)-1)
	maxDegree := int32(0)
	for i := range degree {
		degree[i] = n.start[i+1] - n.start[i]
		maxDegree = max(maxDegree, degree[i])
	}

	// order holds the vertices sorted by degree with a counting sort. position
	// is the index of each vertex in order, and start[d] is the index of the
	// first vertex of degree d.
	start := make([]int32, maxDegree+2)
	for _, d := range degree {
		start[d+1]++
	}
	for d := 1; d < len(start); d++ {
		start[d] += start[d-1]
	}

	order := make([]int32, len(degree))
	position := make([]int32, len(degree))
	next := append([]int32(nil), start...)
	for v, d := range degree {
		position[v] = next[d]
		order[next[d]] = int32(v) //nolint:gosec // a vertex number fits in int32
		next[d]++
	}

	for _, v := range order {
		for _, u := range n.of(v) {
			if degree[u] <= degree[v] {
				continue
			}

			// Swap u with the first vertex of its degree, then move the start
			// of that degree past u, so u joins the vertices one degree lower.
			d := degree[u]
			first := order[start[d]]
			order[position[u]], order[start[d]] = first, u
			position[first], position[u] = position[u], start[d]
			start[d]++
			degree[u]--
		}
	}

	return degree
}

// neighborLists holds the distinct neighbors of every vertex, as indices
// into GetAllVertices. The neighbors of vertex i are
// list[start[i]:start[i+1]], side by side in one array.
type neighborLists struct {
	start []int32
	list  []int32
}

func (n neighborLists) of(i int32) []int32 { return n.list[n.start[i]:n.start[i+1]] }

// newNeighborLists ignores the direction of edges, skips self-loops and
// lists each neighbor once.
func newNeighborLists[T comparable](vertices []*gograph.Vertex[T], directed bool) neighborLists {
	indexOf := make(map[T]int32, len(vertices))
	total := 0
	for i, v := range vertices {
		indexOf[v.Label()] = int32(i) //nolint:gosec // a vertex number fits in int32
		total += v.OutDegree()
	}

	// out is the neighbors each vertex lists, one vertex after the other.
	// In an undirected graph a vertex lists every neighbor once, so without
	// the self-loops this is already the result.
	//
	// A label that isn't equal to itself, such as NaN, can't be looked up. Skip
	// its edges at both ends, or they would count for vertex 0.
	n := neighborLists{start: make([]int32, len(vertices)+1)}
	out := make([]int32, 0, total)
	for i, v := range vertices {
		if _, ok := indexOf[v.Label()]; ok {
			for neighbor := range v.AllNeighbors() {
				if j, ok := indexOf[neighbor.Label()]; ok && int(j) != i {
					out = append(out, j)
				}
			}
		}
		n.start[i+1] = int32(len(out)) //nolint:gosec // an edge number fits in int32
	}
	if !directed {
		n.list = out
		return n
	}

	// In a directed graph an edge is listed by its source only. Give it to
	// both ends: count the entries of each vertex, then fill them in.
	count := make([]int32, len(vertices)+1)
	for i := range vertices {
		for _, j := range out[n.start[i]:n.start[i+1]] {
			count[i+1]++
			count[j+1]++
		}
	}
	for i := range vertices {
		count[i+1] += count[i]
	}
	both := make([]int32, len(out)*2)
	next := append([]int32(nil), count[:len(vertices)]...)
	for i := range vertices {
		for _, j := range out[n.start[i]:n.start[i+1]] {
			both[next[i]] = j
			next[i]++
			both[next[j]] = int32(i) //nolint:gosec // a vertex number fits in int32
			next[j]++
		}
	}

	// Two edges between the same vertices, one each way, list each other
	// twice. Keep the first of each and close the gaps. seenBy[j] is one
	// more than the last vertex that listed j.
	seenBy := next
	clear(seenBy)
	kept := int32(0)
	for i := range vertices {
		from, to := count[i], count[i+1]
		n.start[i] = kept
		for _, j := range both[from:to] {
			if seenBy[j] != int32(i)+1 { //nolint:gosec // a vertex number fits in int32
				seenBy[j] = int32(i) + 1 //nolint:gosec // a vertex number fits in int32
				both[kept] = j
				kept++
			}
		}
	}
	n.start[len(vertices)] = kept
	n.list = both[:kept]

	return n
}
