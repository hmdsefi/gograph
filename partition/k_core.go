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
// Weights are ignored. A vertex without neighbors has core number 0.
//
// For an empty graph, CoreNumbers returns an empty map.
//
// It uses the algorithm of Batagelj and Zaversnik, which takes O(V + E) time
// and space.
func CoreNumbers[T comparable](g gograph.Graph[T]) map[T]int {
	vertices := g.GetAllVertices()
	cores := coreNumbers(vertices)

	result := make(map[T]int, len(vertices))
	for i, v := range vertices {
		result[v.Label()] = cores[i]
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
	core := make([]*gograph.Vertex[T], 0)
	for i, number := range coreNumbers(vertices) {
		if number >= k {
			core = append(core, vertices[i])
		}
	}

	return core, nil
}

// coreNumbers returns the core number of each vertex, by its index in
// vertices. It takes the vertices in increasing order of degree, and lowers
// the degree of the neighbors that are left each time it takes one.
func coreNumbers[T comparable](vertices []*gograph.Vertex[T]) []int {
	adj := distinctNeighbors(vertices)

	// degree starts as the number of neighbors, and ends as the core number.
	degree := make([]int, len(vertices))
	maxDegree := 0
	for i := range adj {
		degree[i] = len(adj[i])
		maxDegree = max(maxDegree, degree[i])
	}

	// order holds the vertices sorted by degree with a counting sort. position
	// is the index of each vertex in order, and start[d] is the index of the
	// first vertex of degree d.
	start := make([]int, maxDegree+2)
	for _, d := range degree {
		start[d+1]++
	}
	for d := 1; d < len(start); d++ {
		start[d] += start[d-1]
	}

	order := make([]int, len(vertices))
	position := make([]int, len(vertices))
	next := append([]int(nil), start...)
	for v, d := range degree {
		position[v] = next[d]
		order[next[d]] = v
		next[d]++
	}

	for _, v := range order {
		for _, u := range adj[v] {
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

// distinctNeighbors returns the indices of the neighbors of each vertex. It
// ignores the direction of edges, skips self-loops, and lists each neighbor
// once.
func distinctNeighbors[T comparable](vertices []*gograph.Vertex[T]) [][]int {
	indexOf := make(map[T]int, len(vertices))
	for i, v := range vertices {
		indexOf[v.Label()] = i
	}

	adj := make([][]int, len(vertices))
	for i, v := range vertices {
		for neighbor := range v.AllNeighbors() {
			if j, ok := indexOf[neighbor.Label()]; ok && j != i {
				adj[i] = append(adj[i], j)
				adj[j] = append(adj[j], i)
			}
		}
	}

	// seenBy[j] is one more than the last vertex that listed j.
	seenBy := make([]int, len(vertices))
	for i, neighbors := range adj {
		distinct := neighbors[:0]
		for _, j := range neighbors {
			if seenBy[j] != i+1 {
				seenBy[j] = i + 1
				distinct = append(distinct, j)
			}
		}
		adj[i] = distinct
	}

	return adj
}
