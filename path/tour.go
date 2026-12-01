package path

import (
	"errors"
	"math"

	"github.com/hmdsefi/gograph"
)

// ErrInvalidStops is returned when the stops of a tour repeat a vertex.
var ErrInvalidStops = errors.New("stops repeat a vertex")

// Tour returns an order of stops and the total cost of traveling that order
// and returning to the first stop.
//
// The cost of going from one stop to the next is the cheapest path between
// them under cost, through any vertices of the graph, so stops don't need an
// edge between every pair. A nil cost uses the edge weight, which is 0 when the
// edge has none. Costs must be zero or positive: a negative cost on an edge
// reachable from a stop returns ErrNegativeWeight. An edge whose cost is NaN
// is skipped, and a path through a +Inf cost is as long as no path.
//
// A nil or empty stops means every vertex, in GetAllVertices order, and a
// graph with no vertices then returns nil and a cost of 0. A stop that is not
// in the graph returns gograph.ErrVertexDoesNotExist, and a stop given twice
// returns ErrInvalidStops. One stop gives that vertex and a cost of 0. Two
// stops give both, and the cost counts the way there and the way back.
//
// The tour is approximate: nearest neighbor, then 2-opt. Nearest neighbor
// starts at the first stop and goes to the cheapest stop not visited yet,
// with ties broken by stop order. When the stop it's at can't reach any stop
// left, or the last stop can't reach the first, it returns ErrUnreachable.
// 2-opt then reverses a run of stops whenever that makes the tour cheaper,
// trying the runs in a fixed order and repeating until a full pass changes
// nothing. The first stop stays first. On a directed graph a reversed run is
// costed in its new direction. The same graph, cost and stops give the same
// tour.
//
// The result is the order of the stops only, as the graph's own pointers. It
// doesn't list the vertices between two stops, but the cost includes them.
//
// For m stops, the costs between them take one Dijkstra search from each
// stop, O(m·(V+E) log V), with cost called once for each edge the stops
// reach. Nearest neighbor takes O(m²). A 2-opt pass checks O(m²) runs, each
// in O(1) with prefix sums along the tour. A run whose reversal would help
// costs O(m) to reverse, add up again and, when kept, to update the sums, so
// a pass takes O(m² + a·m) for the a runs it tries, O(m³) at most. The number
// of passes is usually small, but 2-opt has no polynomial bound on it. Extra
// space is O(V+E+m²). V and E count only what the stops reach.
func Tour[T comparable](
	g gograph.Graph[T],
	stops []T,
	cost func(*gograph.Edge[T]) float64,
) ([]*gograph.Vertex[T], float64, error) {
	vertices, err := tourStops(g, stops)
	if err != nil || len(vertices) == 0 {
		return vertices, 0, err
	}
	if cost == nil {
		cost = (*gograph.Edge[T]).Weight
	}

	// The search reads the costs the stops reach, so a negative one is an
	// error even when there is a single stop.
	s, err := newTourSearch(g, vertices, cost)
	if err != nil {
		return nil, 0, err
	}
	if len(vertices) == 1 {
		return vertices, 0, nil
	}
	dist := s.distances()

	t := newTwoOpt(dist)
	if !t.nearestNeighbor() {
		return nil, 0, ErrUnreachable
	}
	t.improve()

	out := make([]*gograph.Vertex[T], len(t.order))
	for i, stop := range t.order {
		out[i] = vertices[stop]
	}
	return out, t.total(), nil
}

// tourStops returns the vertices of stops, or of the graph when stops is
// empty.
func tourStops[T comparable](g gograph.Graph[T], stops []T) ([]*gograph.Vertex[T], error) {
	if len(stops) == 0 {
		var vertices []*gograph.Vertex[T]
		for v := range gograph.Vertices(g) {
			vertices = append(vertices, v)
		}
		return vertices, nil
	}

	vertices := make([]*gograph.Vertex[T], len(stops))
	seen := make(map[*gograph.Vertex[T]]struct{}, len(stops))
	for i, label := range stops {
		v := g.GetVertexByID(label)
		if v == nil {
			return nil, gograph.ErrVertexDoesNotExist
		}
		if _, ok := seen[v]; ok {
			return nil, ErrInvalidStops
		}
		seen[v] = struct{}{}
		vertices[i] = v
	}
	return vertices, nil
}

// tourSearch holds the part of the graph the stops reach as arrays. The arcs
// that leave vertex v are head[v] up to head[v+1]. The stops are vertices 0
// to m-1, in their order.
type tourSearch struct {
	m       int
	head    []int32
	arcTo   []int32
	arcCost []float64
}

func newTourSearch[T comparable](
	g gograph.Graph[T],
	stops []*gograph.Vertex[T],
	cost func(*gograph.Edge[T]) float64,
) (*tourSearch, error) {
	s := &tourSearch{m: len(stops)}
	vertices := append([]*gograph.Vertex[T](nil), stops...)
	index := make(map[*gograph.Vertex[T]]int32, len(stops))
	for i, v := range stops {
		index[v] = int32(i) //nolint:gosec // a vertex number fits in int32
	}

	for u := 0; u < len(vertices); u++ {
		v := vertices[u]
		s.head = append(s.head, int32(len(s.arcTo))) //nolint:gosec // an arc number fits in int32
		for next := range v.AllNeighbors() {
			e := g.GetEdge(v, next)
			if e == nil {
				continue
			}
			c := cost(e)
			if c < 0 {
				return nil, ErrNegativeWeight
			}
			// A self-loop is read for its cost, as AStar does, but never
			// makes a path cheaper.
			if next == v || math.IsNaN(c) || math.IsInf(c, 1) {
				continue
			}
			i, ok := index[next]
			if !ok {
				i = int32(len(vertices)) //nolint:gosec // a vertex number fits in int32
				index[next] = i
				vertices = append(vertices, next)
			}
			s.arcTo = append(s.arcTo, i)
			s.arcCost = append(s.arcCost, c)
		}
	}
	s.head = append(s.head, int32(len(s.arcTo))) //nolint:gosec // an arc number fits in int32
	return s, nil
}

// distances returns dist[i][j], the cheapest cost from stop i to stop j, +Inf
// when there is no path. Each search stops once it has settled every stop.
func (s *tourSearch) distances() [][]float64 {
	n := len(s.head) - 1
	dist := make([][]float64, s.m)
	cells := make([]float64, s.m*s.m)
	d := make([]float64, n)
	settled := make([]bool, n)
	q := vertexHeap{pos: make([]int32, n), less: func(a, b int32) bool {
		if d[a] != d[b] {
			return d[a] < d[b]
		}
		return a < b
	}}
	for i := range q.pos {
		q.pos[i] = -1
	}

	for from := range dist {
		dist[from] = cells[from*s.m : (from+1)*s.m]
		for v := range d {
			d[v] = math.Inf(1)
			settled[v] = false
		}
		d[from] = 0
		q.push(int32(from)) //nolint:gosec // a vertex number fits in int32
		left := s.m
		for q.len() > 0 && left > 0 {
			v := q.pop()
			settled[v] = true
			if int(v) < s.m {
				left--
			}
			for a := s.head[v]; a < s.head[v+1]; a++ {
				w := s.arcTo[a]
				if nd := d[v] + s.arcCost[a]; !settled[w] && nd < d[w] {
					d[w] = nd
					q.update(w)
				}
			}
		}
		q.clear()
		copy(dist[from], d[:s.m])
	}
	return dist
}

// twoOpt is a tour of stops 0 to m-1 under the costs dist, with stop 0 first.
// forward[k] is the cost of the tour from order[0] to order[k], and
// backward[k] the cost of the same stretch traveled in reverse.
//
// Once nearest neighbor has closed a tour, every stop reaches every other one
// around it, so every cost in dist is finite.
type twoOpt struct {
	dist     [][]float64
	order    []int
	forward  []float64
	backward []float64
}

func newTwoOpt(dist [][]float64) *twoOpt {
	m := len(dist)
	return &twoOpt{
		dist:     dist,
		order:    make([]int, 0, m),
		forward:  make([]float64, m),
		backward: make([]float64, m),
	}
}

// nearestNeighbor builds the first tour, and reports false when a stop can't
// reach any stop left or the last stop can't reach the first.
func (t *twoOpt) nearestNeighbor() bool {
	m := len(t.dist)
	visited := make([]bool, m)
	current := 0
	visited[0] = true
	t.order = append(t.order, 0)
	for len(t.order) < m {
		next := -1
		for j := range m {
			if !visited[j] && (next < 0 || t.dist[current][j] < t.dist[current][next]) {
				next = j
			}
		}
		if math.IsInf(t.dist[current][next], 1) {
			return false
		}
		visited[next] = true
		t.order = append(t.order, next)
		current = next
	}
	return !math.IsInf(t.dist[current][0], 1)
}

// improve applies 2-opt moves until a full pass finds none. A move reverses
// order[i..j], for 1 <= i < j <= m-1.
func (t *twoOpt) improve() {
	m := len(t.order)
	t.prefix()
	for changed := true; changed; {
		changed = false
		for i := 1; i < m-1; i++ {
			for j := i + 1; j < m; j++ {
				if t.gain(i, j) <= 0 {
					continue
				}
				// The gain comes from prefix sums. Keep the move only if
				// the tour, added up again, is really cheaper, so rounding
				// can't make the passes cycle.
				before := t.total()
				t.reverse(i, j)
				if t.total() < before {
					changed = true
					t.prefix()
				} else {
					t.reverse(i, j)
				}
			}
		}
	}
}

// gain returns how much reversing order[i..j] would lower the cost of the
// tour, or a value of 0 or below when it wouldn't.
func (t *twoOpt) gain(i, j int) float64 {
	m := len(t.order)
	a, b := t.order[i-1], t.order[i]
	c, d := t.order[j], t.order[(j+1)%m]
	added := t.dist[a][c] + t.dist[b][d]
	removed := t.dist[a][b] + t.dist[c][d]
	runForward := t.forward[j] - t.forward[i]
	runBackward := t.backward[j] - t.backward[i]
	return removed + runForward - added - runBackward
}

// reverse reverses order[i..j].
func (t *twoOpt) reverse(i, j int) {
	for ; i < j; i, j = i+1, j-1 {
		t.order[i], t.order[j] = t.order[j], t.order[i]
	}
}

// prefix fills forward and backward for the current order.
func (t *twoOpt) prefix() {
	for k := 1; k < len(t.order); k++ {
		u, v := t.order[k-1], t.order[k]
		t.forward[k] = t.forward[k-1] + t.dist[u][v]
		t.backward[k] = t.backward[k-1] + t.dist[v][u]
	}
}

// total returns the cost of the tour, back to the first stop.
func (t *twoOpt) total() float64 {
	sum := 0.0
	for k := range t.order {
		sum += t.dist[t.order[k]][t.order[(k+1)%len(t.order)]]
	}
	return sum
}
