package dag

import (
	"errors"
	"fmt"
	"slices"

	"github.com/hmdsefi/gograph"
)

// ErrInvalidArgument is returned by StronglySees when members is below 1 or
// author is nil.
var ErrInvalidArgument = errors.New("invalid argument")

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
// It stops as soon as it has counted enough authors. In the worst case it
// reads everything from reaches, which takes O(V + E) time and extra space
// for that part of the graph.
//
// It returns gograph.ErrNotDirected for undirected graphs, an error that
// matches ErrInvalidArgument with errors.Is when members is below 1 or
// author is nil, and an error that matches gograph.ErrVertexDoesNotExist
// with errors.Is if from or to is not in the graph.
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
		return false, fmt.Errorf("%w: members must be at least 1", ErrInvalidArgument)
	}
	if author == nil {
		return false, fmt.Errorf("%w: author function is nil", ErrInvalidArgument)
	}

	start, err := lookup(g, from)
	if err != nil {
		return false, err
	}
	target, err := lookup(g, to)
	if err != nil {
		return false, err
	}

	// Strictly greater than 2*members/3 without overflowing 2*members.
	threshold := 2*(members/3) + (2*(members%3))/3

	// A vertex is its number from here on, in the order the search finds it,
	// so vertices is also the queue of the search. sees[i] says that vertex i
	// is known to reach target.
	index := map[T]int32{from: 0}
	vertices := []*gograph.Vertex[T]{start}
	sees := []bool{false}

	// An edge to a vertex that isn't known to reach target yet waits in the
	// list of that vertex. head[i] is the last edge that waits for vertex i.
	// A waiting edge keeps the vertex it starts from and the edge before it
	// in the same list. -1 ends a list.
	type edge struct{ source, before int32 }
	head := []int32{-1}
	var waiting []edge

	// count marks vertex i as reaching target, and with it every vertex
	// that has a path of waiting edges to i. It adds their authors, and
	// reports whether there are more than threshold authors now.
	authors := make(map[T]struct{})
	var todo []int32
	count := func(i int32) bool {
		sees[i] = true
		todo = append(todo[:0], i)
		for len(todo) > 0 {
			i = todo[len(todo)-1]
			todo = todo[:len(todo)-1]
			authors[author(vertices[i])] = struct{}{}
			if len(authors) > threshold {
				return true
			}
			for e := head[i]; e >= 0; e = waiting[e].before {
				if u := waiting[e].source; !sees[u] {
					sees[u] = true
					todo = append(todo, u)
				}
			}
		}
		return false
	}

	if start == target && count(0) {
		return true, nil
	}

	// Breadth-first from start. Each vertex is counted as soon as the edges
	// read so far show that it reaches target, so the search can stop before
	// it has read everything start reaches.
	for i := int32(0); int(i) < len(vertices); i++ {
		for _, w := range vertices[i].Neighbors() {
			label := w.Label()
			j, found := index[label]
			if !found {
				j = int32(len(vertices)) //nolint:gosec // a vertex number fits in int32
				index[label] = j
				vertices = append(vertices, g.GetVertexByID(label))
				sees = append(sees, false)
				head = append(head, -1)
				if label == to && count(j) {
					return true, nil
				}
			}

			if sees[i] {
				// i is counted already, so this edge has nothing to add.
				continue
			}
			if sees[j] {
				if count(i) {
					return true, nil
				}
				continue
			}

			// Neither end is known to reach target. Keep the edge in case
			// j turns out to.
			if len(waiting) == cap(waiting) {
				// Double it. append alone grows a large slice by a quarter,
				// and so allocates five times its final size on the way.
				waiting = slices.Grow(waiting, len(waiting)+1)
			}
			waiting = append(waiting, edge{source: i, before: head[j]})
			head[j] = int32(len(waiting) - 1) //nolint:gosec // an edge number fits in int32
		}
	}

	return false, nil
}
