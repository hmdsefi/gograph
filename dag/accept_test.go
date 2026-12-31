package dag

import (
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/hmdsefi/gograph"
)

// acceptLabels returns the labels of the vertices Accept accepted.
func acceptLabels(t *testing.T, g gograph.Graph[string], query func(*gograph.Vertex[string], int) bool, sample, beta, rounds int) []string {
	t.Helper()
	got, err := Accept(g, query, sample, beta, rounds)
	if err != nil {
		t.Fatalf("Accept: unexpected error: %v", err)
	}
	return labels(got)
}

func TestAccept_Chain(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"}, [2]string{"b", "c"})
	var calls []string
	got, err := Accept(g, func(v *gograph.Vertex[string], sample int) bool {
		if sample != 2 {
			t.Errorf("sample = %d, want 2", sample)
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
	if want := []string{"a", "b", "c", "a", "b", "c"}; !slices.Equal(calls, want) {
		t.Fatalf("query calls = %v, want %v", calls, want)
	}
}

func TestAccept_StopsWhenAllAccepted(t *testing.T) {
	calls := 0
	got := acceptLabels(t, newGraph(t, [2]string{"a", "b"}), func(*gograph.Vertex[string], int) bool {
		calls++
		return true
	}, 1, 1, 5)
	if want := []string{"a", "b"}; !slices.Equal(got, want) || calls != 2 {
		t.Fatalf("Accept = %v with %d calls, want %v with 2", got, calls, want)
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
			got := acceptLabels(t, g, func(*gograph.Vertex[string], int) bool {
				call++
				return tt.success(call)
			}, 1, 2, tt.rounds)
			if !slices.Equal(got, tt.want) {
				t.Fatalf("Accept = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestAccept_KeepsRunsSeparate(t *testing.T) {
	g := gograph.New[string](gograph.Directed())
	g.AddVertexByLabel("a")
	g.AddVertexByLabel("b")
	calls := map[string]int{}
	got := acceptLabels(t, g, func(v *gograph.Vertex[string], _ int) bool {
		calls[v.Label()]++
		return v.Label() == "a" || calls[v.Label()]%2 == 1
	}, 1, 2, 3)
	if want := []string{"a"}; !slices.Equal(got, want) || calls["a"] != 2 || calls["b"] != 3 {
		t.Fatalf("Accept = %v with calls %v, want [a] with a: 2, b: 3", got, calls)
	}
}

func TestAccept_Parents(t *testing.T) {
	t.Run("every parent must accept", func(t *testing.T) {
		g := newGraph(t, [2]string{"a", "c"}, [2]string{"b", "c"})
		got := acceptLabels(t, g, func(v *gograph.Vertex[string], _ int) bool { return v.Label() != "b" }, 1, 1, 3)
		if want := []string{"a"}; !slices.Equal(got, want) {
			t.Fatalf("Accept = %v, want %v", got, want)
		}
	})
	t.Run("a parent accepted later lets the child accept", func(t *testing.T) {
		g := newGraph(t, [2]string{"a", "b"})
		calls := map[string]int{}
		got := acceptLabels(t, g, func(v *gograph.Vertex[string], _ int) bool {
			calls[v.Label()]++
			return v.Label() != "a" || calls["a"] > 1
		}, 1, 2, 3)
		if want := []string{"a", "b"}; !slices.Equal(got, want) || calls["a"] != 3 || calls["b"] != 3 {
			t.Fatalf("Accept = %v with calls %v, want [a b] with a: 3, b: 3", got, calls)
		}
	})
}

func TestAccept_InvalidArguments(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"})
	called := false
	query := func(*gograph.Vertex[string], int) bool { called = true; return true }
	tests := []struct {
		name                 string
		query                func(*gograph.Vertex[string], int) bool
		sample, beta, rounds int
		wantErr              string
	}{
		{"nil query", nil, 1, 1, 1, "query is nil"},
		{"sample 0", query, 0, 1, 1, "sample"},
		{"sample negative", query, -1, 1, 1, "sample"},
		{"beta 0", query, 1, 0, 1, "beta"},
		{"beta negative", query, 1, -2, 1, "beta"},
		{"rounds 0", query, 1, 1, 0, "rounds"},
		{"rounds negative", query, 1, 1, -3, "rounds"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			called = false
			got, err := Accept(g, tt.query, tt.sample, tt.beta, tt.rounds)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) || got != nil || called {
				t.Fatalf("Accept = %v, %v, called: %t; want nil and an error mentioning %q", labels(got), err, called, tt.wantErr)
			}
		})
	}
}

func TestAccept_InvalidAndEmptyGraphs(t *testing.T) {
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
		{"empty", gograph.New[string](gograph.Directed()), nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0
			got, err := Accept(tt.g, func(*gograph.Vertex[string], int) bool { calls++; return true }, 1, 1, 3)
			if !errors.Is(err, tt.want) || got != nil || calls != 0 {
				t.Fatalf("Accept = %v, %v with %d calls, want nil, %v and no calls", labels(got), err, calls, tt.want)
			}
		})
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
	for range 3 {
		if got, want := acceptLabels(t, g, query, 3, 2, 4), []string{"a", "c", "x"}; !slices.Equal(got, want) {
			t.Fatalf("Accept = %v, want %v", got, want)
		}
	}
}

func TestAccept_ChildrenFollowParentsNotVertexOrder(t *testing.T) {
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
	got := acceptLabels(t, g, func(v *gograph.Vertex[string], _ int) bool {
		calls = append(calls, v.Label())
		return true
	}, 1, 1, 1)
	if want := []string{"c", "b", "a"}; !slices.Equal(got, want) || !slices.Equal(calls, want) {
		t.Fatalf("Accept = %v with calls %v, want both %v", got, calls, want)
	}
}
