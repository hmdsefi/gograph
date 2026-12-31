package dag

import (
	"errors"
	"fmt"

	"github.com/hmdsefi/gograph"
)

// Accept samples the vertices of a directed acyclic graph in rounds and
// returns the vertices that get beta consecutive successful samples and have
// only accepted parents.
//
// Every round calls query once for each vertex that isn't accepted yet, in
// the order of GetAllVertices, and passes sample to query unchanged. A
// successful call adds one to that vertex's run of consecutive successes; a
// failed call resets its run to 0. A failure doesn't reset the run of any
// other vertex. After the samples of a round, vertices are accepted in
// topological order: a vertex is accepted when its run is at least beta and
// every parent (incoming neighbor) is accepted. Acceptance within a round
// cascades, so a child can be accepted in the same round as its last parent,
// even when the child comes earlier in GetAllVertices. A vertex with no
// parents needs only its run of successes.
//
// query must not change the vertices or edges of g while Accept runs. The
// parents and the vertex pointers in the result are those of g at the start
// of the call.
//
// rounds is the maximum number of full passes. A vertex that hasn't reached
// beta consecutive successes by the end of the last pass stays out of the
// result, even if its parents are accepted. Accepted vertices aren't sampled
// again.
//
// The result holds only accepted vertices, once each, in the order of
// GetAllVertices, as the graph's own vertex pointers. The same graph and the
// same query results give the same accepted set on every run. An empty graph,
// or one where no vertex is accepted, returns a nil slice and a nil error.
// It runs in O(V+E) time and uses O(V+E) extra space, plus one step for each
// call of query.
//
// It returns gograph.ErrNotDirected for undirected graphs, and
// gograph.ErrDAGHasCycle if the graph has a cycle, including a self-loop. A
// nil query, or a sample, beta, or rounds below 1, returns an error. Those
// arguments are checked before the graph is read.
func Accept[T comparable](
	g gograph.Graph[T],
	query func(v *gograph.Vertex[T], sample int) bool,
	sample, beta, rounds int,
) ([]*gograph.Vertex[T], error) {
	switch {
	case query == nil:
		return nil, errors.New("dag: query is nil")
	case sample < 1:
		return nil, fmt.Errorf("dag: sample must be at least 1, got %d", sample)
	case beta < 1:
		return nil, fmt.Errorf("dag: beta must be at least 1, got %d", beta)
	case rounds < 1:
		return nil, fmt.Errorf("dag: rounds must be at least 1, got %d", rounds)
	}

	if !g.IsDirected() {
		return nil, gograph.ErrNotDirected
	}

	vertices := g.GetAllVertices()
	if len(vertices) == 0 {
		return nil, nil
	}

	// A vertex is its number in GetAllVertices from here on. The index is by
	// vertex and not by label: the ends of an edge are the graph's own
	// vertices, so they are found without reading their labels, and a label
	// that isn't equal to itself, such as NaN, is found too.
	indexOf := make(map[*gograph.Vertex[T]]int32, len(vertices))
	for i, v := range vertices {
		indexOf[v] = int32(i) //nolint:gosec // a vertex number fits in int32
	}

	// The children of vertex i are children[start[i]:start[i+1]], side by
	// side in one array. waiting[i] is the number of parents of i that
	// aren't accepted yet.
	edges := g.AllEdges()
	from := make([]int32, len(edges))
	start := make([]int32, len(vertices)+1)
	for i, e := range edges {
		from[i] = indexOf[e.Source()]
		start[from[i]+1]++
	}
	for i := range vertices {
		start[i+1] += start[i]
	}
	children := make([]int32, len(edges))
	waiting := make([]int32, len(vertices))
	next := append([]int32(nil), start[:len(vertices)]...)
	for i, e := range edges {
		child := indexOf[e.Destination()]
		children[next[from[i]]] = child
		next[from[i]]++
		waiting[child]++
	}

	// todo is a stack of vertices whose children are still to be told. It
	// first checks for a cycle: taking the vertices without parents, then
	// those whose parents are all taken, must reach every vertex.
	left := next
	copy(left, waiting)
	todo := make([]int32, 0, len(vertices))
	for i, n := range left {
		if n == 0 {
			todo = append(todo, int32(i)) //nolint:gosec // a vertex number fits in int32
		}
	}
	taken := 0
	for len(todo) > 0 {
		i := todo[len(todo)-1]
		todo = todo[:len(todo)-1]
		taken++
		for _, child := range children[start[i]:start[i+1]] {
			left[child]--
			if left[child] == 0 {
				todo = append(todo, child)
			}
		}
	}
	if taken != len(vertices) {
		return nil, gograph.ErrDAGHasCycle
	}

	// open holds the vertices that aren't accepted yet, in the order of
	// GetAllVertices. It reuses left, which the cycle check is done with.
	open := left
	for i := range open {
		open[i] = int32(i) //nolint:gosec // a vertex number fits in int32
	}
	streak := make([]int, len(vertices))
	accepted := make([]bool, len(vertices))
	count := 0
	for round := 0; round < rounds && len(open) > 0; round++ {
		for _, i := range open {
			if query(vertices[i], sample) {
				streak[i]++
			} else {
				streak[i] = 0
			}
		}

		// Accept the vertices that are ready, and each time tell the
		// children, since a child may have been waiting for this parent only.
		for _, i := range open {
			if accepted[i] || waiting[i] > 0 || streak[i] < beta {
				continue
			}
			accepted[i] = true
			todo = append(todo, i)
			for len(todo) > 0 {
				parent := todo[len(todo)-1]
				todo = todo[:len(todo)-1]
				count++
				for _, child := range children[start[parent]:start[parent+1]] {
					waiting[child]--
					if waiting[child] == 0 && streak[child] >= beta {
						accepted[child] = true
						todo = append(todo, child)
					}
				}
			}
		}

		still := open[:0]
		for _, i := range open {
			if !accepted[i] {
				still = append(still, i)
			}
		}
		open = still
	}

	if count == 0 {
		return nil, nil
	}
	result := make([]*gograph.Vertex[T], 0, count)
	for i, v := range vertices {
		if accepted[i] {
			result = append(result, v)
		}
	}
	return result, nil
}
