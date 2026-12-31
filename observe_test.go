package gograph_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/connectivity"
	"github.com/hmdsefi/gograph/path"
	"github.com/hmdsefi/gograph/unionfind"
)

type eventLog[T comparable] []string

func (l *eventLog[T]) hooks() gograph.Hooks[T] {
	return gograph.Hooks[T]{
		VertexAdded:   func(v *gograph.Vertex[T]) { *l = append(*l, "v+"+fmt.Sprint(v.Label())) },
		VertexRemoved: func(v *gograph.Vertex[T]) { *l = append(*l, "v-"+fmt.Sprint(v.Label())) },
		EdgeAdded:     func(e *gograph.Edge[T]) { *l = append(*l, "e+"+edgeLabel(e)) },
		EdgeRemoved:   func(e *gograph.Edge[T]) { *l = append(*l, "e-"+edgeLabel(e)) },
	}
}

func edgeLabel[T comparable](e *gograph.Edge[T]) string {
	return fmt.Sprintf("%v>%v", e.Source().Label(), e.Destination().Label())
}

func snapshot(g gograph.Graph[int]) string {
	var b strings.Builder
	for _, v := range g.GetAllVertices() {
		fmt.Fprintf(&b, "v%d(%g,%d,%d);", v.Label(), v.Weight(), v.InDegree(), v.OutDegree())
	}
	for _, e := range g.AllEdges() {
		fmt.Fprintf(&b, "e%d>%d(%g,%q,%d);", e.Source().Label(), e.Destination().Label(), e.Weight(), e.Label(), e.InsertionIndex())
	}
	return b.String()
}

func wantEvents[T comparable](t *testing.T, log eventLog[T], want string) {
	t.Helper()
	if got := fmt.Sprint(log); got != want {
		t.Errorf("events: got %s, want %s", got, want)
	}
}

func mustPanic(t *testing.T, want any, fn func()) {
	t.Helper()
	defer func() {
		if got := recover(); got != want {
			t.Fatalf("panic = %v, want %v", got, want)
		}
	}()
	fn()
}

func TestObserveEventsAndFailures(t *testing.T) {
	var log eventLog[string]
	observed := gograph.Observe(gograph.New[string](gograph.Directed(), gograph.Acyclic()), log.hooks())
	observed.AddVertexByLabel("A")
	observed.AddVertex(gograph.NewVertex("B"))
	_, _ = observed.AddEdge(gograph.NewVertex("C"), gograph.NewVertex("D"))
	wantEvents(t, log, "[v+A v+B v+C v+D e+C>D]")

	a, b := observed.GetVertexByID("A"), observed.GetVertexByID("B")
	_, _ = observed.AddEdge(a, b)
	log = nil
	_, duplicateErr := observed.AddEdge(a, b)
	_, cycleErr := observed.AddEdge(b, a)
	_, nilErr := observed.AddEdge(nil, a)
	if !errors.Is(duplicateErr, gograph.ErrEdgeAlreadyExists) || !errors.Is(cycleErr, gograph.ErrDAGCycle) || !errors.Is(nilErr, gograph.ErrNilVertices) || len(log) != 0 {
		t.Errorf("failed AddEdge: errs=%v/%v/%v events=%v", duplicateErr, cycleErr, nilErr, log)
	}
	observed.AddVertexByLabel("A")
	observed.AddVertex(gograph.NewVertex("A"))
	observed.AddVertex(nil)
	observed.RemoveEdges(nil, gograph.NewEdge(a, gograph.NewVertex("missing")))
	observed.RemoveVertices(nil, gograph.NewVertex("missing"))
	if len(log) != 0 {
		t.Errorf("no-op calls emitted %v", log)
	}

	edge := observed.GetEdge(a, b)
	observed.RemoveEdges(edge, edge, nil)
	_, _ = observed.AddEdge(a, b)
	wantEvents(t, log, "[e-A>B e+A>B]")

	log = nil
	clone := gograph.Clone(observed)
	clone.AddVertexByLabel("X")
	if len(log) != 0 || observed.GetVertexByID("X") != nil {
		t.Fatalf("clone reported events or changed source: %v", log)
	}
}

func TestObserveRemoveEdgesBulk(t *testing.T) {
	var log eventLog[string]
	observed := gograph.Observe(gograph.New[string](), log.hooks())
	a := observed.AddVertexByLabel("A")
	b := observed.AddVertexByLabel("B")
	c := observed.AddVertexByLabel("C")
	_, _ = observed.AddEdge(a, b)
	_, _ = observed.AddEdge(b, c)
	log = nil
	ab, ba, bc := observed.GetEdge(a, b), observed.GetEdge(b, a), observed.GetEdge(b, c)
	observed.RemoveEdges(ab, bc, ba, ab)
	wantEvents(t, log, "[e-A>B e-B>C]")
}

func TestObserveRemoveVertices(t *testing.T) {
	t.Run("directed", func(t *testing.T) {
		var log eventLog[string]
		observed := gograph.Observe(gograph.New[string](gograph.Directed()), log.hooks())
		a := observed.AddVertexByLabel("A")
		b := observed.AddVertexByLabel("B")
		c := observed.AddVertexByLabel("C")
		_, _ = observed.AddEdge(a, b)
		_, _ = observed.AddEdge(b, a)
		_, _ = observed.AddEdge(c, a)
		_, _ = observed.AddEdge(b, c)
		log = nil
		observed.RemoveVertices(a, b, a, nil, gograph.NewVertex("missing"))
		wantEvents(t, log, "[e-A>B e-B>A e-C>A v-A e-B>C v-B]")
		if observed.Order() != 1 || observed.GetVertexByID("C") == nil || observed.Size() != 0 {
			t.Errorf("remaining graph: order=%d size=%d", observed.Order(), observed.Size())
		}
	})
	t.Run("undirected", func(t *testing.T) {
		var log eventLog[string]
		observed := gograph.Observe(gograph.New[string](), log.hooks())
		a := observed.AddVertexByLabel("A")
		b := observed.AddVertexByLabel("B")
		_, _ = observed.AddEdge(a, b)
		_, _ = observed.AddEdge(b, observed.AddVertexByLabel("C"))
		log = nil
		observed.RemoveVertices(a, b)
		wantEvents(t, log, "[e-A>B v-A e-B>C v-B]")
		if observed.Order() != 1 || observed.Size() != 0 {
			t.Errorf("remaining graph: order=%d size=%d", observed.Order(), observed.Size())
		}
	})
}

func TestObserveZeroHooksMatchesPlain(t *testing.T) {
	for _, options := range [][]gograph.GraphOptionFunc{nil, {gograph.Directed()}, {gograph.Acyclic()}, {gograph.Directed(), gograph.Weighted()}} {
		t.Run(fmt.Sprintf("options=%d", len(options)), func(t *testing.T) {
			plain := gograph.New[int](options...)
			observed := gograph.Observe(gograph.New[int](options...), gograph.Hooks[int]{})
			for step := range 24 {
				from, to := step%5, (step+2)%5
				for _, g := range []gograph.Graph[int]{plain, observed} {
					switch {
					case step%5 == 4:
						if v := g.GetVertexByID(from); v != nil {
							g.RemoveVertices(v)
						}
					case step%3 == 2:
						if e := g.GetEdge(g.GetVertexByID(from), g.GetVertexByID(to)); e != nil {
							g.RemoveEdges(e)
						} else {
							_, _ = g.AddEdge(gograph.NewVertex(from), gograph.NewVertex(to), gograph.WithEdgeWeight(float64(step%4)))
						}
					default:
						_, _ = g.AddEdge(gograph.NewVertex(from), gograph.NewVertex(to), gograph.WithEdgeWeight(float64(step%4)))
					}
				}
				if got, want := snapshot(observed), snapshot(plain); got != want {
					t.Fatalf("step %d\nobserved %s\nplain    %s", step, got, want)
				}
			}
		})
	}
}

func TestObserveForwardsReads(t *testing.T) {
	for _, options := range [][]gograph.GraphOptionFunc{{gograph.Directed(), gograph.Weighted()}, nil} {
		g := gograph.New[string](options...)
		a := g.AddVertexByLabel("A", gograph.WithVertexWeight(2))
		b := g.AddVertexByLabel("B")
		c := g.AddVertexByLabel("C")
		_, _ = g.AddEdge(a, b, gograph.WithEdgeWeight(3), gograph.WithEdgeLabel("ab"))
		_, _ = g.AddEdge(a, c)
		observed := gograph.Observe(g, gograph.Hooks[string]{})
		checks := []struct {
			name      string
			got, want any
		}{
			{"IsDirected", observed.IsDirected(), g.IsDirected()},
			{"IsAcyclic", observed.IsAcyclic(), g.IsAcyclic()},
			{"IsWeighted", observed.IsWeighted(), g.IsWeighted()},
			{"GetAllEdges", observed.GetAllEdges(a, b), g.GetAllEdges(a, b)},
			{"AllEdges", observed.AllEdges(), g.AllEdges()},
			{"GetEdge", observed.GetEdge(a, b), g.GetEdge(a, b)},
			{"EdgesOf", observed.EdgesOf(a), g.EdgesOf(a)},
			{"GetVertexByID", observed.GetVertexByID("A"), g.GetVertexByID("A")},
			{"GetAllVerticesByID", observed.GetAllVerticesByID("C", "missing", "A"), g.GetAllVerticesByID("C", "missing", "A")},
			{"GetAllVertices", observed.GetAllVertices(), g.GetAllVertices()},
			{"ContainsEdge", observed.ContainsEdge(a, b), g.ContainsEdge(a, b)},
			{"ContainsVertex", observed.ContainsVertex(b), g.ContainsVertex(b)},
			{"Order", observed.Order(), g.Order()},
			{"Size", observed.Size(), g.Size()},
		}
		for _, check := range checks {
			if !reflect.DeepEqual(check.got, check.want) {
				t.Errorf("%s: got %v, want %v", check.name, check.got, check.want)
			}
		}
	}
}

func TestObserveReentryPanics(t *testing.T) {
	const message = "gograph: graph hooks must not modify the graph"
	reactions := []struct {
		name string
		call func(gograph.Graph[string])
	}{
		{"AddVertexByLabel", func(g gograph.Graph[string]) { g.AddVertexByLabel("B") }},
		{"AddVertex", func(g gograph.Graph[string]) { g.AddVertex(gograph.NewVertex("B")) }},
		{"AddEdge", func(g gograph.Graph[string]) { _, _ = g.AddEdge(gograph.NewVertex("B"), gograph.NewVertex("C")) }},
		{"RemoveEdges", func(g gograph.Graph[string]) { g.RemoveEdges(nil) }},
		{"RemoveVertices", func(g gograph.Graph[string]) { g.RemoveVertices(nil) }},
	}
	for _, reaction := range reactions {
		t.Run(reaction.name, func(t *testing.T) {
			var observed gograph.Graph[string]
			observed = gograph.Observe(gograph.New[string](), gograph.Hooks[string]{
				VertexAdded: func(*gograph.Vertex[string]) { reaction.call(observed) },
			})
			mustPanic(t, message, func() { observed.AddVertexByLabel("A") })
			if observed.Order() != 1 || observed.GetVertexByID("A") == nil {
				t.Fatalf("re-entrant change applied: order %d", observed.Order())
			}
		})
	}
}

func TestObserveHookPanic(t *testing.T) {
	var observed gograph.Graph[string]
	observed = gograph.Observe(gograph.New[string](), gograph.Hooks[string]{
		VertexAdded: func(*gograph.Vertex[string]) { panic("boom") },
	})
	mustPanic(t, "boom", func() { observed.AddVertexByLabel("A") })
	if observed.GetVertexByID("A") == nil {
		t.Fatal("change not applied")
	}
	observed.RemoveVertices(observed.GetVertexByID("A"))
	if observed.Order() != 0 {
		t.Fatal("wrapper stuck after hook panic")
	}
}

func ExampleObserve() {
	graph := gograph.New[string](gograph.Directed())
	var vertices, edges int
	var audit []string
	observed := gograph.Observe(graph, gograph.Hooks[string]{
		VertexAdded:   func(*gograph.Vertex[string]) { vertices++; audit = append(audit, "v+") },
		VertexRemoved: func(*gograph.Vertex[string]) { vertices--; audit = append(audit, "v-") },
		EdgeAdded:     func(*gograph.Edge[string]) { edges++; audit = append(audit, "e+") },
		EdgeRemoved:   func(*gograph.Edge[string]) { edges--; audit = append(audit, "e-") },
	})

	a := observed.AddVertexByLabel("A")
	_, _ = observed.AddEdge(a, gograph.NewVertex("B"))
	fmt.Println(vertices, edges, observed.Order(), observed.Size())
	observed.RemoveVertices(a)
	fmt.Println(vertices, edges, observed.Order(), observed.Size())
	fmt.Println(audit)

	// Output:
	// 2 1 2 1
	// 1 0 1 0
	// [v+ v+ e+ e- v-]
}

func ExampleObserve_connectedComponents() {
	sets := unionfind.New[string]()
	observed := gograph.Observe(gograph.New[string](), gograph.Hooks[string]{
		VertexAdded: func(v *gograph.Vertex[string]) { sets.Add(v.Label()) },
		EdgeAdded:   func(e *gograph.Edge[string]) { sets.Union(e.Source().Label(), e.Destination().Label()) },
	})

	_, _ = observed.AddEdge(gograph.NewVertex("A"), gograph.NewVertex("B"))
	_, _ = observed.AddEdge(observed.GetVertexByID("B"), gograph.NewVertex("C"))
	observed.AddVertexByLabel("D")
	fmt.Println(sets.Connected("A", "C"), sets.Connected("A", "D"))

	// Output:
	// true false
}

func TestObserveAlgorithms(t *testing.T) {
	observed := gograph.Observe(gograph.New[int](gograph.Directed(), gograph.Weighted()), gograph.Hooks[int]{})
	_, _ = observed.AddEdge(gograph.NewVertex(1), gograph.NewVertex(2), gograph.WithEdgeWeight(2))
	_, _ = observed.AddEdge(gograph.NewVertex(2), gograph.NewVertex(3), gograph.WithEdgeWeight(3))
	_, _ = observed.AddEdge(gograph.NewVertex(1), gograph.NewVertex(3), gograph.WithEdgeWeight(10))

	order, err := gograph.TopologySort(observed)
	if err != nil || len(order) != 3 || order[0].Label() != 1 || order[1].Label() != 2 || order[2].Label() != 3 {
		t.Fatalf("TopologySort: order %v, err %v", order, err)
	}
	if got := path.Dijkstra(observed, 1)[3]; got != 5 {
		t.Errorf("Dijkstra distance = %v, want 5", got)
	}
	if groups := connectivity.Tarjan(observed); len(groups) != 3 {
		t.Errorf("Tarjan groups = %d, want 3", len(groups))
	}
}
