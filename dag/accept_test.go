package dag

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hmdsefi/gograph"
)

func TestAccept_Chain(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"}, [2]string{"b", "c"})

	var calls []string
	got, err := Accept(g, func(v *gograph.Vertex[string], sample int) bool {
		if sample != 2 {
			t.Errorf("query sample = %d, want 2", sample)
		}
		calls = append(calls, v.Label())
		return true
	}, 2, 2, 2)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	if want := []string{"a", "b", "c"}; !slices.Equal(labels(got), want) {
		t.Fatalf("Accept = %v, want %v", labels(got), want)
	}
	for _, v := range got {
		if v != g.GetVertexByID(v.Label()) {
			t.Errorf("Accept returned a copy of %s", v.Label())
		}
	}
	// The first round gives every vertex one success; the second reaches beta
	// and accepts the chain from its root.
	if want := []string{"a", "b", "c", "a", "b", "c"}; !slices.Equal(calls, want) {
		t.Fatalf("query calls = %v, want %v", calls, want)
	}
}

func TestAccept_RoundsLimit(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"}, [2]string{"b", "c"})
	got, err := Accept(g, func(*gograph.Vertex[string], int) bool { return true }, 1, 2, 1)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("Accept = %v, want none", labels(got))
	}
}

func TestAccept_StopsWhenAllAccepted(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"})
	calls := 0
	got, err := Accept(g, func(*gograph.Vertex[string], int) bool {
		calls++
		return true
	}, 1, 1, 5)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	if want := []string{"a", "b"}; !slices.Equal(labels(got), want) {
		t.Fatalf("Accept = %v, want %v", labels(got), want)
	}
	if calls != 2 {
		t.Fatalf("query calls = %d, want 2", calls)
	}
}

func TestAccept_ChildrenFollowParentsNotVertexOrder(t *testing.T) {
	// GetAllVertices order is c, b, a while the edges go a -> b -> c.
	g := gograph.New[string](gograph.Directed())
	for _, label := range []string{"c", "b", "a"} {
		g.AddVertexByLabel(label)
	}
	for _, e := range [][2]string{{"a", "b"}, {"b", "c"}} {
		if _, err := g.AddEdge(g.GetVertexByID(e[0]), g.GetVertexByID(e[1])); err != nil {
			t.Fatalf("AddEdge(%s, %s): %v", e[0], e[1], err)
		}
	}

	var calls []string
	got, err := Accept(g, func(v *gograph.Vertex[string], _ int) bool {
		calls = append(calls, v.Label())
		return true
	}, 1, 1, 1)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	if want := []string{"c", "b", "a"}; !slices.Equal(labels(got), want) {
		t.Fatalf("Accept = %v, want %v", labels(got), want)
	}
	if want := []string{"c", "b", "a"}; !slices.Equal(calls, want) {
		t.Fatalf("query calls = %v, want %v", calls, want)
	}
}

func TestAccept_ConsecutiveSuccesses(t *testing.T) {
	tests := []struct {
		name    string
		rounds  int
		success func(call int) bool
		want    []string
	}{
		{"two in a row", 2, func(int) bool { return true }, []string{"a"}},
		{"alternating, starting with a success", 6, func(call int) bool { return call%2 == 1 }, nil},
		{"alternating, starting with a failure", 6, func(call int) bool { return call%2 == 0 }, nil},
		{"a failure resets the run", 3, func(call int) bool { return call != 2 }, nil},
		{"two in a row after a failure", 4, func(call int) bool { return call != 2 }, []string{"a"}},
		{"rounds end before beta", 1, func(int) bool { return true }, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := gograph.New[string](gograph.Directed())
			g.AddVertexByLabel("a")
			call := 0
			got, err := Accept(g, func(*gograph.Vertex[string], int) bool {
				call++
				return tt.success(call)
			}, 1, 2, tt.rounds)
			if err != nil {
				t.Fatalf("Accept: unexpected error: %v", err)
			}
			if !slices.Equal(labels(got), tt.want) {
				t.Fatalf("Accept = %v, want %v", labels(got), tt.want)
			}
		})
	}
}

func TestAccept_KeepsRunsSeparate(t *testing.T) {
	g := gograph.New[string](gograph.Directed())
	g.AddVertexByLabel("a")
	g.AddVertexByLabel("b")

	calls := map[string]int{}
	got, err := Accept(g, func(v *gograph.Vertex[string], _ int) bool {
		calls[v.Label()]++
		if v.Label() == "a" {
			return true
		}
		return calls[v.Label()]%2 == 1
	}, 1, 2, 3)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	if want := []string{"a"}; !slices.Equal(labels(got), want) {
		t.Fatalf("Accept = %v, want %v", labels(got), want)
	}
	// a accepts after two rounds and isn't sampled again. b's failures don't
	// reset a, and a's successes don't let b accept.
	if calls["a"] != 2 || calls["b"] != 3 {
		t.Fatalf("query calls = %v, want a: 2, b: 3", calls)
	}
}

func TestAccept_Parents(t *testing.T) {
	t.Run("child waits for a parent that never accepts", func(t *testing.T) {
		g := newGraph(t, [2]string{"a", "b"})
		got, err := Accept(g, func(v *gograph.Vertex[string], _ int) bool {
			return v.Label() == "b"
		}, 1, 1, 4)
		if err != nil {
			t.Fatalf("Accept: unexpected error: %v", err)
		}
		if len(got) != 0 {
			t.Fatalf("Accept = %v, want none", labels(got))
		}
	})

	t.Run("every parent must accept", func(t *testing.T) {
		g := newGraph(t, [2]string{"a", "c"}, [2]string{"b", "c"})
		got, err := Accept(g, func(v *gograph.Vertex[string], _ int) bool {
			return v.Label() != "b"
		}, 1, 1, 3)
		if err != nil {
			t.Fatalf("Accept: unexpected error: %v", err)
		}
		if want := []string{"a"}; !slices.Equal(labels(got), want) {
			t.Fatalf("Accept = %v, want %v", labels(got), want)
		}
	})

	t.Run("a parent accepted later lets the child accept", func(t *testing.T) {
		g := newGraph(t, [2]string{"a", "b"})
		calls := map[string]int{}
		got, err := Accept(g, func(v *gograph.Vertex[string], _ int) bool {
			calls[v.Label()]++
			return v.Label() != "a" || calls["a"] > 1
		}, 1, 2, 3)
		if err != nil {
			t.Fatalf("Accept: unexpected error: %v", err)
		}
		if want := []string{"a", "b"}; !slices.Equal(labels(got), want) {
			t.Fatalf("Accept = %v, want %v", labels(got), want)
		}
		// b has two successes after round 2 but is still sampled in round 3,
		// when a finally accepts.
		if calls["a"] != 3 || calls["b"] != 3 {
			t.Fatalf("query calls = %v, want a: 3, b: 3", calls)
		}
	})
}

func TestAccept_InvalidArguments(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"})
	tests := []struct {
		name     string
		nilQuery bool
		sample   int
		beta     int
		rounds   int
		wantErr  string
	}{
		{"nil query", true, 1, 1, 1, "query is nil"},
		{"sample 0", false, 0, 1, 1, "sample"},
		{"sample negative", false, -1, 1, 1, "sample"},
		{"beta 0", false, 1, 0, 1, "beta"},
		{"beta negative", false, 1, -2, 1, "beta"},
		{"rounds 0", false, 1, 1, 0, "rounds"},
		{"rounds negative", false, 1, 1, -3, "rounds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			var query func(*gograph.Vertex[string], int) bool
			if !tt.nilQuery {
				query = func(*gograph.Vertex[string], int) bool {
					calls++
					return true
				}
			}
			got, err := Accept(g, query, tt.sample, tt.beta, tt.rounds)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Fatalf("error = %v, want one that mentions %q", err, tt.wantErr)
			}
			if got != nil || calls != 0 {
				t.Fatalf("Accept = %v with %d queries, want nil with no queries", labels(got), calls)
			}
		})
	}
}

func TestAccept_InvalidGraphs(t *testing.T) {
	undirected := gograph.New[string]()
	_, _ = undirected.AddEdge(gograph.NewVertex("a"), gograph.NewVertex("b"))
	tests := []struct {
		name string
		g    gograph.Graph[string]
		want error
	}{
		{"cycle", newGraph(t, [2]string{"a", "b"}, [2]string{"b", "c"}, [2]string{"c", "a"}), gograph.ErrDAGHasCycle},
		{"cycle after a DAG part", newGraph(t, [2]string{"x", "a"}, [2]string{"a", "b"}, [2]string{"b", "a"}), gograph.ErrDAGHasCycle},
		{"self-loop", newGraph(t, [2]string{"a", "b"}, [2]string{"b", "b"}), gograph.ErrDAGHasCycle},
		{"undirected", undirected, gograph.ErrNotDirected},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			got, err := Accept(tt.g, func(*gograph.Vertex[string], int) bool {
				calls++
				return true
			}, 1, 1, 2)
			if !errors.Is(err, tt.want) || got != nil {
				t.Fatalf("Accept = %v, %v, want nil, %v", labels(got), err, tt.want)
			}
			if calls != 0 {
				t.Fatalf("query was called %d times for an invalid graph", calls)
			}
		})
	}
}

func TestAccept_EmptyGraph(t *testing.T) {
	calls := 0
	got, err := Accept(gograph.New[string](gograph.Directed()), func(*gograph.Vertex[string], int) bool {
		calls++
		return true
	}, 1, 1, 3)
	if err != nil || got != nil || calls != 0 {
		t.Fatalf("Accept = %v, %v with %d queries, want nil, nil with no queries", labels(got), err, calls)
	}
}

func TestAccept_Deterministic(t *testing.T) {
	g := gograph.New[string](gograph.Directed())
	for _, e := range [][2]string{{"a", "b"}, {"a", "c"}, {"b", "d"}, {"c", "d"}, {"x", "y"}} {
		if _, err := g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1])); err != nil {
			t.Fatalf("AddEdge(%s, %s): %v", e[0], e[1], err)
		}
	}
	ok := map[string]bool{"a": true, "c": true, "d": true, "x": true}
	query := func(v *gograph.Vertex[string], _ int) bool { return ok[v.Label()] }
	// a, c and x accept on their own; d needs b, which never succeeds.
	want := []string{"a", "c", "x"}
	for run := range 3 {
		got, err := Accept(g, query, 3, 2, 4)
		if err != nil {
			t.Fatalf("run %d: unexpected error: %v", run, err)
		}
		if !slices.Equal(labels(got), want) {
			t.Fatalf("run %d: Accept = %v, want %v", run, labels(got), want)
		}
	}
}
