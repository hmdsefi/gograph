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
// or one where no vertex is accepted, returns a nil slice and a nil error. It
// runs in O(rounds·(V+E)) time and O(V+E) extra space.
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

	levels, err := Levels(g)
	if err != nil {
		return nil, err
	}
	if len(levels) == 0 {
		return nil, nil
	}

	vertices := g.GetAllVertices()
	topological := make([]*gograph.Vertex[T], 0, len(vertices))
	for _, level := range levels {
		topological = append(topological, level...)
	}
	parentsOf := incoming(g)

	accepted := make(map[T]bool, len(vertices))
	streak := make(map[T]int, len(vertices))
	remaining := len(vertices)
	for range rounds {
		if remaining == 0 {
			break
		}
		for _, v := range vertices {
			label := v.Label()
			if accepted[label] {
				continue
			}
			if query(v, sample) {
				streak[label]++
			} else {
				streak[label] = 0
			}
		}
		for _, v := range topological {
			label := v.Label()
			if accepted[label] || streak[label] < beta {
				continue
			}
			ready := true
			for _, parent := range parentsOf(v) {
				if !accepted[parent.Label()] {
					ready = false
					break
				}
			}
			if ready {
				accepted[label] = true
				remaining--
			}
		}
	}

	var result []*gograph.Vertex[T]
	for _, v := range vertices {
		if accepted[v.Label()] {
			result = append(result, v)
		}
	}
	return result, nil
}
