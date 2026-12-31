package dag

import (
	"errors"

	"github.com/hmdsefi/gograph"
)

// StronglySees reports whether from can see to through more than
// 2*members/3 distinct authors.
//
// author returns the author of a vertex. Authors are compared with ==, and
// any distinct value returned by author counts toward the total, so callers
// should use a stable author id. members is the number of authors in the
// protocol, not the number of vertices.
//
// Seeing is reachability along directed edges, including a vertex seeing
// itself. A vertex counts when it is reachable from from along directed edges
// (including from itself) and can reach to along directed edges (including to
// itself).
//
// It runs in O(V + E) time for the part of the graph reachable from from.
//
// It returns gograph.ErrNotDirected for undirected graphs, an error when
// members is below 1 or author is nil, and an error that matches
// gograph.ErrVertexDoesNotExist with errors.Is if from or to is not in the
// graph.
func StronglySees[T comparable](
	g gograph.Graph[T],
	from, to T,
	author func(*gograph.Vertex[T]) T,
	members int,
) (bool, error) {
	if !g.IsDirected() {
		return false, gograph.ErrNotDirected
	}
	if members < 1 {
		return false, errors.New("members must be at least 1")
	}
	if author == nil {
		return false, errors.New("author function is nil")
	}

	start, err := lookup(g, from)
	if err != nil {
		return false, err
	}
	target, err := lookup(g, to)
	if err != nil {
		return false, err
	}

	// Forward BFS from start. Record reverse edges within the reachable
	// subgraph so the backward pass only visits vertices reachable from start.
	next := outgoing(g)
	seen := map[T]bool{start.Label(): true}
	queue := []*gograph.Vertex[T]{start}
	rev := make(map[T][]*gograph.Vertex[T])

	for i := 0; i < len(queue); i++ {
		u := queue[i]
		for _, w := range next(u) {
			wl := w.Label()
			rev[wl] = append(rev[wl], u)
			if !seen[wl] {
				seen[wl] = true
				queue = append(queue, w)
			}
		}
	}

	if !seen[target.Label()] {
		return false, nil
	}

	// Strictly greater than 2*members/3 without overflowing 2*members.
	threshold := 2*(members/3) + (2*(members%3))/3

	// Backward BFS from target over the reverse edges of the reachable
	// subgraph visits every vertex that sits on at least one path from start
	// to target.
	backSeen := map[T]bool{target.Label(): true}
	backQueue := []*gograph.Vertex[T]{target}
	authors := make(map[T]struct{})

	for i := 0; i < len(backQueue); i++ {
		v := backQueue[i]
		authors[author(v)] = struct{}{}
		if len(authors) > threshold {
			return true, nil
		}
		for _, prev := range rev[v.Label()] {
			pl := prev.Label()
			if !backSeen[pl] {
				backSeen[pl] = true
				backQueue = append(backQueue, prev)
			}
		}
	}

	return false, nil
}
