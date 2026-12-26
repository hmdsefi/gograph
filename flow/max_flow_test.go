package flow

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"slices"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

type capacityEdge struct {
	from, to string
	capacity float64
}

func directed(edges ...capacityEdge) gograph.Graph[string] {
	return build(gograph.New[string](gograph.Directed(), gograph.Weighted()), edges)
}

func undirected(edges ...capacityEdge) gograph.Graph[string] {
	return build(gograph.New[string](gograph.Weighted()), edges)
}

func build(g gograph.Graph[string], edges []capacityEdge) gograph.Graph[string] {
	for _, e := range edges {
		_, _ = g.AddEdge(gograph.NewVertex(e.from), gograph.NewVertex(e.to), gograph.WithEdgeWeight(e.capacity))
	}
	return g
}

func edge(t *testing.T, g gograph.Graph[string], from, to string) *gograph.Edge[string] {
	t.Helper()
	e := g.GetEdge(g.GetVertexByID(from), g.GetVertexByID(to))
	if e == nil {
		t.Fatalf("no edge from %s to %s", from, to)
	}
	return e
}

func cutLabels[T comparable](cut []*gograph.Edge[T]) []string {
	var labels []string
	for _, e := range cut {
		labels = append(labels, fmt.Sprintf("%v->%v", e.Source().Label(), e.Destination().Label()))
	}
	return labels
}

func TestMaxFlow_Directed(t *testing.T) {
	// The network of figure 26.1 in Introduction to Algorithms, third edition.
	g := directed(
		capacityEdge{"s", "v1", 16}, capacityEdge{"s", "v2", 13},
		capacityEdge{"v1", "v3", 12}, capacityEdge{"v2", "v1", 4},
		capacityEdge{"v2", "v4", 14}, capacityEdge{"v3", "v2", 9},
		capacityEdge{"v3", "t", 20}, capacityEdge{"v4", "v3", 7},
		capacityEdge{"v4", "t", 4},
	)

	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 23 {
		t.Errorf("Value() = %v, want 23", r.Value())
	}

	want := []string{"v1->v3", "v4->v3", "v4->t"}
	if got := cutLabels(r.MinCut()); !slices.Equal(got, want) {
		t.Errorf("MinCut() = %v, want %v", got, want)
	}
	assertValidFlow(t, g, "s", "t", r, (*gograph.Edge[string]).Weight)
}

func TestMaxFlow_UndirectedEdgeIsNotDoubled(t *testing.T) {
	g := undirected(capacityEdge{"s", "t", 5})

	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 5 {
		t.Errorf("Value() = %v, want 5", r.Value())
	}
	if f := r.Flow(edge(t, g, "s", "t")); f != 5 {
		t.Errorf("Flow(s->t) = %v, want 5", f)
	}
	if f := r.Flow(edge(t, g, "t", "s")); f != 0 {
		t.Errorf("Flow(t->s) = %v, want 0", f)
	}
	if cut := r.MinCut(); len(cut) != 1 || cut[0] != edge(t, g, "s", "t") {
		t.Errorf("MinCut() = %v, want the s->t copy of the edge", cutLabels(cut))
	}
}

func TestMaxFlow_UndirectedEdgeCarriesFlowEitherWay(t *testing.T) {
	// The edges are added from the sink's end, so the flow runs against the
	// direction AddEdge was given.
	g := undirected(capacityEdge{"b", "a", 3}, capacityEdge{"c", "b", 2})

	r, err := MaxFlow(g, "a", "c", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 2 {
		t.Errorf("Value() = %v, want 2", r.Value())
	}
	if f := r.Flow(edge(t, g, "a", "b")); f != 2 {
		t.Errorf("Flow(a->b) = %v, want 2", f)
	}
	if f := r.Flow(edge(t, g, "b", "a")); f != 0 {
		t.Errorf("Flow(b->a) = %v, want 0", f)
	}
	if got, want := cutLabels(r.MinCut()), []string{"b->c"}; !slices.Equal(got, want) {
		t.Errorf("MinCut() = %v, want %v", got, want)
	}
}

func TestMaxFlow_UndirectedSharesCapacityBetweenDirections(t *testing.T) {
	// Flow from s to t can cross the middle edge only one way, so the most
	// that gets through is 2 + 2, not 2 + 2 + 2.
	g := undirected(
		capacityEdge{"s", "a", 2}, capacityEdge{"s", "b", 2},
		capacityEdge{"a", "b", 2},
		capacityEdge{"a", "t", 2}, capacityEdge{"b", "t", 2},
	)

	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 4 {
		t.Errorf("Value() = %v, want 4", r.Value())
	}
	assertValidFlow(t, g, "s", "t", r, (*gograph.Edge[string]).Weight)
}

func TestMaxFlow_SourceIsSink(t *testing.T) {
	g := directed(capacityEdge{"a", "b", 3})

	r, err := MaxFlow(g, "a", "a", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 0 || len(r.MinCut()) != 0 {
		t.Errorf("Value() = %v, MinCut() = %v, want 0 and an empty cut", r.Value(), cutLabels(r.MinCut()))
	}
	if f := r.Flow(edge(t, g, "a", "b")); f != 0 {
		t.Errorf("Flow(a->b) = %v, want 0", f)
	}
}

func TestMaxFlow_UnreachableSink(t *testing.T) {
	tests := []struct {
		name string
		g    gograph.Graph[string]
	}{
		{"edge points away", directed(capacityEdge{"t", "s", 3})},
		{"separate pieces", directed(capacityEdge{"s", "a", 3}, capacityEdge{"b", "t", 3})},
		{"zero capacity", directed(capacityEdge{"s", "a", 3}, capacityEdge{"a", "t", 0})},
		{"undirected pieces", undirected(capacityEdge{"s", "a", 3}, capacityEdge{"b", "t", 3})},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := MaxFlow(tt.g, "s", "t", nil)
			if err != nil {
				t.Fatalf("MaxFlow() error = %v", err)
			}
			if r.Value() != 0 || len(r.MinCut()) != 0 {
				t.Errorf("Value() = %v, MinCut() = %v, want 0 and an empty cut", r.Value(), cutLabels(r.MinCut()))
			}
		})
	}
}

func TestMaxFlow_MissingVertex(t *testing.T) {
	g := directed(capacityEdge{"s", "t", 1})

	for _, ends := range [][2]string{{"x", "t"}, {"s", "x"}, {"x", "x"}} {
		if _, err := MaxFlow(g, ends[0], ends[1], nil); !errors.Is(err, gograph.ErrVertexDoesNotExist) {
			t.Errorf("MaxFlow(%s, %s) error = %v, want ErrVertexDoesNotExist", ends[0], ends[1], err)
		}
	}
}

func TestMaxFlow_InvalidCapacity(t *testing.T) {
	tests := []struct {
		capacity float64
		want     error
	}{
		{-1, ErrNegativeCapacity},
		{math.Inf(-1), ErrNegativeCapacity},
		{math.NaN(), ErrInvalidCapacity},
		{math.Inf(1), ErrInvalidCapacity},
	}
	for _, tt := range tests {
		t.Run(strconv.FormatFloat(tt.capacity, 'g', -1, 64), func(t *testing.T) {
			// The bad edge is out of reach of the source, and is still refused.
			g := directed(capacityEdge{"s", "t", 1}, capacityEdge{"x", "y", tt.capacity})

			r, err := MaxFlow(g, "s", "t", nil)
			if !errors.Is(err, tt.want) {
				t.Errorf("MaxFlow() = %v, %v, want error %v", r, err, tt.want)
			}
		})
	}
}

func TestMaxFlow_CapacityFunction(t *testing.T) {
	// With every capacity 1, the value counts the edge-disjoint paths.
	g := gograph.New[string](gograph.Directed())
	for _, e := range [][2]string{{"s", "a"}, {"s", "b"}, {"a", "t"}, {"b", "t"}, {"a", "b"}, {"s", "t"}} {
		_, _ = g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1]))
	}
	unit := func(*gograph.Edge[string]) float64 { return 1 }

	r, err := MaxFlow(g, "s", "t", unit)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 3 {
		t.Errorf("Value() = %v, want 3", r.Value())
	}
	assertValidFlow(t, g, "s", "t", r, unit)

	// Without a capacity function, an edge without a weight has capacity 0.
	r, err = MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 0 {
		t.Errorf("Value() with nil capacity = %v, want 0", r.Value())
	}
}

func TestMaxFlow_SelfLoop(t *testing.T) {
	for _, g := range []gograph.Graph[string]{
		directed(capacityEdge{"s", "s", 10}, capacityEdge{"s", "t", 3}, capacityEdge{"t", "t", 10}),
		undirected(capacityEdge{"s", "s", 10}, capacityEdge{"s", "t", 3}, capacityEdge{"t", "t", 10}),
	} {
		r, err := MaxFlow(g, "s", "t", nil)
		if err != nil {
			t.Fatalf("MaxFlow() error = %v", err)
		}
		if r.Value() != 3 {
			t.Errorf("Value() = %v, want 3", r.Value())
		}
		if f := r.Flow(edge(t, g, "s", "s")); f != 0 {
			t.Errorf("Flow(s->s) = %v, want 0", f)
		}
		if got, want := cutLabels(r.MinCut()), []string{"s->t"}; !slices.Equal(got, want) {
			t.Errorf("MinCut() = %v, want %v", got, want)
		}
	}
}

func TestResult_FlowOfOtherEdges(t *testing.T) {
	g := directed(capacityEdge{"s", "t", 2})
	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}

	other := directed(capacityEdge{"s", "t", 2})
	if f := r.Flow(edge(t, other, "s", "t")); f != 0 {
		t.Errorf("Flow(edge of another graph) = %v, want 0", f)
	}
	if f := r.Flow(nil); f != 0 {
		t.Errorf("Flow(nil) = %v, want 0", f)
	}
}

func TestResult_MinCutIsACopy(t *testing.T) {
	g := directed(capacityEdge{"s", "t", 2})
	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}

	r.MinCut()[0] = nil
	if cut := r.MinCut(); cut[0] != edge(t, g, "s", "t") {
		t.Errorf("MinCut() = %v after changing an earlier result", cut)
	}
}

func TestMaxFlow_LongPath(t *testing.T) {
	// A path this long would overflow a recursive search.
	const n = 200_000
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	for i := range n - 1 {
		_, _ = g.AddEdge(gograph.NewVertex(i), gograph.NewVertex(i+1), gograph.WithEdgeWeight(float64(n-i)))
	}

	r, err := MaxFlow(g, 0, n-1, nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if r.Value() != 2 {
		t.Errorf("Value() = %v, want 2", r.Value())
	}
	if got, want := cutLabels(r.MinCut()), []string{fmt.Sprintf("%d->%d", n-2, n-1)}; !slices.Equal(got, want) {
		t.Errorf("MinCut() = %v, want %v", got, want)
	}
}

func TestMaxFlow_FractionalCapacities(t *testing.T) {
	g := directed(
		capacityEdge{"s", "a", 0.1}, capacityEdge{"a", "t", 0.3},
		capacityEdge{"s", "b", 0.2}, capacityEdge{"b", "t", 0.3},
		capacityEdge{"a", "b", 0.7},
	)

	r, err := MaxFlow(g, "s", "t", nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	if math.Abs(r.Value()-0.3) > 1e-12 {
		t.Errorf("Value() = %v, want 0.3", r.Value())
	}
	assertValidFlow(t, g, "s", "t", r, (*gograph.Edge[string]).Weight)
}

func TestMaxFlow_SameResultEveryRun(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 7)) //nolint:gosec // seeded so failures are reproducible
	g := randomGraph(rng, 30, 120, true, func() float64 { return float64(rng.IntN(4)) })

	first, err := MaxFlow(g, 0, 29, nil)
	if err != nil {
		t.Fatalf("MaxFlow() error = %v", err)
	}
	for range 5 {
		r, err := MaxFlow(g, 0, 29, nil)
		if err != nil {
			t.Fatalf("MaxFlow() error = %v", err)
		}
		if !slices.Equal(r.MinCut(), first.MinCut()) {
			t.Fatalf("MinCut() = %v, then %v", cutLabels(first.MinCut()), cutLabels(r.MinCut()))
		}
		for _, e := range g.AllEdges() {
			if r.Flow(e) != first.Flow(e) {
				t.Fatalf("Flow(%v) = %v, then %v", cutLabels([]*gograph.Edge[int]{e}), first.Flow(e), r.Flow(e))
			}
		}
	}
}

// TestMaxFlow_Random checks the flow and the cut on random graphs. On the
// small ones the value is also compared with the cheapest of every possible
// cut, which by the max-flow min-cut theorem is the maximum flow.
func TestMaxFlow_Random(t *testing.T) {
	rng := rand.New(rand.NewPCG(26, 1)) //nolint:gosec // seeded so failures are reproducible
	capacities := []struct {
		name     string
		capacity func() float64
	}{
		{"small integers", func() float64 { return float64(rng.IntN(5)) }},
		{"fractions", func() float64 { return rng.Float64() * 10 }},
	}

	for _, c := range capacities {
		name, capacity := c.name, c.capacity
		for _, isDirected := range []bool{true, false} {
			for i := range 300 {
				n := 2 + rng.IntN(7)
				g := randomGraph(rng, n, n+rng.IntN(3*n), isDirected, capacity)
				s := rng.IntN(n)
				sink := (s + 1 + rng.IntN(n-1)) % n

				r, err := MaxFlow(g, s, sink, nil)
				if err != nil {
					t.Fatalf("%s, directed %v, graph %d: MaxFlow() error = %v", name, isDirected, i, err)
				}
				assertValidFlow(t, g, s, sink, r, (*gograph.Edge[int]).Weight)

				if want := bruteForceMinCut(g, s, sink); !near(r.Value(), want) {
					t.Fatalf("%s, directed %v, graph %d: Value() = %v, want %v", name, isDirected, i, r.Value(), want)
				}
			}

			// Larger graphs are too big for every cut, so only the flow and
			// the cut are checked against each other.
			for range 20 {
				g := randomGraph(rng, 60, 400, isDirected, capacity)
				r, err := MaxFlow(g, 0, 59, nil)
				if err != nil {
					t.Fatalf("MaxFlow() error = %v", err)
				}
				assertValidFlow(t, g, 0, 59, r, (*gograph.Edge[int]).Weight)
			}
		}
	}
}

func randomGraph(rng *rand.Rand, n, m int, isDirected bool, capacity func() float64) gograph.Graph[int] {
	options := []gograph.GraphOptionFunc{gograph.Weighted()}
	if isDirected {
		options = append(options, gograph.Directed())
	}
	g := gograph.New[int](options...)
	for i := range n {
		g.AddVertexByLabel(i)
	}
	for range m {
		u, v := rng.IntN(n), rng.IntN(n)
		_, _ = g.AddEdge(g.GetVertexByID(u), g.GetVertexByID(v), gograph.WithEdgeWeight(capacity()))
	}
	return g
}

func near(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9*max(1, math.Abs(a), math.Abs(b))
}

// assertValidFlow checks that every edge carries between 0 and its capacity,
// that flow is conserved at every vertex but source and sink, that Value is
// what leaves source, and that MinCut is a cut whose capacity is Value.
func assertValidFlow[T comparable](
	t *testing.T,
	g gograph.Graph[T],
	source, sink T,
	r *Result[T],
	capacity func(*gograph.Edge[T]) float64,
) {
	t.Helper()

	net := map[T]float64{}
	for _, e := range g.AllEdges() {
		f := r.Flow(e)
		if f < 0 || f > capacity(e) {
			t.Fatalf("Flow(%v) = %v, capacity %v", cutLabels([]*gograph.Edge[T]{e}), f, capacity(e))
		}
		from, to := e.Source().Label(), e.Destination().Label()
		if from == to {
			if f != 0 {
				t.Fatalf("self-loop %v carries %v", from, f)
			}
			continue
		}
		if !g.IsDirected() {
			if back := r.Flow(g.GetEdge(e.Destination(), e.Source())); f > 0 && back > 0 {
				t.Fatalf("edge %v-%v carries %v one way and %v the other", from, to, f, back)
			}
		}
		net[from] -= f
		net[to] += f
	}

	for _, v := range g.GetAllVertices() {
		label := v.Label()
		switch {
		case source == sink:
			if !near(net[label], 0) {
				t.Fatalf("vertex %v has net flow %v when source is sink", label, net[label])
			}
		case label == source:
			if !near(-net[label], r.Value()) {
				t.Fatalf("source sends %v, Value() = %v", -net[label], r.Value())
			}
		case label == sink:
			if !near(net[label], r.Value()) {
				t.Fatalf("sink receives %v, Value() = %v", net[label], r.Value())
			}
		default:
			if !near(net[label], 0) {
				t.Fatalf("vertex %v has net flow %v", label, net[label])
			}
		}
	}

	cut := r.MinCut()
	var total float64
	removed := map[[2]T]bool{}
	for _, e := range cut {
		if c := capacity(e); c > 0 {
			total += c
		} else {
			t.Fatalf("cut edge %v has capacity %v", cutLabels([]*gograph.Edge[T]{e}), c)
		}
		removed[[2]T{e.Source().Label(), e.Destination().Label()}] = true
		if !g.IsDirected() {
			removed[[2]T{e.Destination().Label(), e.Source().Label()}] = true
		}
	}
	if !near(total, r.Value()) {
		t.Fatalf("MinCut() %v has capacity %v, Value() = %v", cutLabels(cut), total, r.Value())
	}
	if !isSubsequence(cut, g.AllEdges()) {
		t.Fatalf("MinCut() %v is not in AllEdges order", cutLabels(cut))
	}

	// Without the cut, no edge with capacity left leads from source to sink.
	if source != sink && reaches(g, source, sink, func(e *gograph.Edge[T]) bool {
		return capacity(e) > 0 && !removed[[2]T{e.Source().Label(), e.Destination().Label()}]
	}) {
		t.Fatalf("sink is still reachable without the cut %v", cutLabels(cut))
	}
}

func isSubsequence[T comparable](sub, all []*gograph.Edge[T]) bool {
	i := 0
	for _, e := range all {
		if i < len(sub) && sub[i] == e {
			i++
		}
	}
	return i == len(sub)
}

func reaches[T comparable](g gograph.Graph[T], from, to T, usable func(*gograph.Edge[T]) bool) bool {
	seen := map[T]bool{from: true}
	stack := []T{from}
	for len(stack) > 0 {
		u := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if u == to {
			return true
		}
		for _, e := range g.AllEdges() {
			if e.Source().Label() == u && usable(e) && !seen[e.Destination().Label()] {
				seen[e.Destination().Label()] = true
				stack = append(stack, e.Destination().Label())
			}
		}
	}
	return false
}

// bruteForceMinCut tries every split of the vertices with source on one side
// and sink on the other, and returns the smallest capacity of the edges from
// the source side to the sink side.
func bruteForceMinCut(g gograph.Graph[int], source, sink int) float64 {
	if source == sink {
		return 0
	}
	vertices := g.GetAllVertices()
	best := math.Inf(1)
	for mask := range 1 << len(vertices) {
		if mask&(1<<source) == 0 || mask&(1<<sink) != 0 {
			continue
		}
		var c float64
		for _, e := range g.AllEdges() {
			if mask&(1<<e.Source().Label()) != 0 && mask&(1<<e.Destination().Label()) == 0 {
				c += e.Weight()
			}
		}
		best = min(best, c)
	}
	return best
}
