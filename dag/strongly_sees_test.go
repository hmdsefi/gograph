package dag

import (
	"errors"
	"math"
	"testing"

	"github.com/hmdsefi/gograph"
)

func authorOf(authors map[string]string) func(*gograph.Vertex[string]) string {
	return func(v *gograph.Vertex[string]) string {
		return authors[v.Label()]
	}
}

func TestStronglySees(t *testing.T) {
	// 4 authors (A, B, C, D). Threshold is > 2*4/3 = 2, so 3 distinct authors.
	//
	//	from (a2) -> b1 -> to (a1)
	//	from (a2) -> c1 -> to (a1)
	//	from (a2) -> d_dead (cannot reach to)
	//	x_unreach (D) -> to (a1) (not reachable from from)
	//
	// Paths from a2 to a1 pass through authors A, B, C (3 authors).
	g := newGraph(t,
		[2]string{"a2", "b1"},
		[2]string{"a2", "c1"},
		[2]string{"b1", "a1"},
		[2]string{"c1", "a1"},
		[2]string{"a2", "d_dead"},
		[2]string{"x_unreach", "a1"},
	)

	threeAuthors := map[string]string{
		"a2":        "A",
		"b1":        "B",
		"c1":        "C",
		"a1":        "A",
		"d_dead":    "D",
		"x_unreach": "D",
	}

	// Same shape, but only 2 distinct authors (A and B) sit on paths from a2 to a1.
	twoAuthors := map[string]string{
		"a2":        "A",
		"b1":        "B",
		"c1":        "B",
		"a1":        "A",
		"d_dead":    "D",
		"x_unreach": "C",
	}

	tests := []struct {
		name    string
		g       gograph.Graph[string]
		from    string
		to      string
		authors map[string]string
		members int
		want    bool
	}{
		{
			name:    "3 of 4 authors on paths from from to to",
			g:       g,
			from:    "a2",
			to:      "a1",
			authors: threeAuthors,
			members: 4,
			want:    true,
		},
		{
			name:    "only 2 of 4 authors on paths ignores dead ends and unreachable vertices",
			g:       g,
			from:    "a2",
			to:      "a1",
			authors: twoAuthors,
			members: 4,
			want:    false,
		},
		{
			name:    "unreachable target returns false",
			g:       g,
			from:    "a1",
			to:      "a2",
			authors: threeAuthors,
			members: 1,
			want:    false,
		},
		{
			name:    "from equals to with 1 member is true",
			g:       g,
			from:    "a1",
			to:      "a1",
			authors: threeAuthors,
			members: 1,
			want:    true,
		},
		{
			name:    "from equals to with 2 members is false",
			g:       g,
			from:    "a1",
			to:      "a1",
			authors: threeAuthors,
			members: 2,
			want:    false,
		},
		{
			name:    "from equals to with 4 members is false",
			g:       g,
			from:    "a1",
			to:      "a1",
			authors: threeAuthors,
			members: 4,
			want:    false,
		},
		{
			name:    "large members does not overflow",
			g:       g,
			from:    "a2",
			to:      "a1",
			authors: threeAuthors,
			members: math.MaxInt,
			want:    false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := StronglySees(tc.g, tc.from, tc.to, authorOf(tc.authors), tc.members)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Fatalf("StronglySees(%q, %q, members=%d) = %v, want %v", tc.from, tc.to, tc.members, got, tc.want)
			}
		})
	}
}

func TestStronglySeesThresholds(t *testing.T) {
	// Chain of 5 vertices with 5 distinct authors: v1 -> v2 -> v3 -> v4 -> v5.
	g := newGraph(t,
		[2]string{"v1", "v2"},
		[2]string{"v2", "v3"},
		[2]string{"v3", "v4"},
		[2]string{"v4", "v5"},
	)
	authors := map[string]string{
		"v1": "A",
		"v2": "B",
		"v3": "C",
		"v4": "D",
		"v5": "E",
	}

	// For each members count, check the exact boundary: need > 2*members/3.
	tests := []struct {
		members int
		to      string // number of distinct authors on v1 -> ... -> to
		want    bool
	}{
		{members: 1, to: "v1", want: true},  // 1 > 0
		{members: 1, to: "v2", want: true},  // 1 > 0, counted at to
		{members: 2, to: "v1", want: false}, // 1 <= 1
		{members: 2, to: "v2", want: true},  // 2 > 1
		{members: 3, to: "v2", want: false}, // 2 <= 2
		{members: 3, to: "v3", want: true},  // 3 > 2
		{members: 4, to: "v2", want: false}, // 2 <= 2
		{members: 4, to: "v3", want: true},  // 3 > 2
		{members: 5, to: "v3", want: false}, // 3 <= 3
		{members: 5, to: "v4", want: true},  // 4 > 3
		{members: 6, to: "v4", want: false}, // 4 <= 4
		{members: 6, to: "v5", want: true},  // 5 > 4
	}

	for _, tc := range tests {
		got, err := StronglySees(g, "v1", tc.to, authorOf(authors), tc.members)
		if err != nil {
			t.Fatalf("members=%d to=%s: unexpected error: %v", tc.members, tc.to, err)
		}
		if got != tc.want {
			t.Fatalf("members=%d to=%s: got %v, want %v", tc.members, tc.to, got, tc.want)
		}
	}
}

func TestStronglySeesWithCycle(t *testing.T) {
	// Directed graph with a cycle: a -> b -> c -> a.
	g := newGraph(t,
		[2]string{"a", "b"},
		[2]string{"b", "c"},
		[2]string{"c", "a"},
	)
	authors := map[string]string{"a": "A", "b": "B", "c": "C"}

	got, err := StronglySees(g, "a", "a", authorOf(authors), 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Fatalf("expected true for 3 authors on cycle with 4 members")
	}
}

func TestStronglySeesVertexPointers(t *testing.T) {
	g := newGraph(t, [2]string{"a", "b"}, [2]string{"b", "c"})
	_, err := StronglySees(g, "a", "c", func(v *gograph.Vertex[string]) string {
		if v != g.GetVertexByID(v.Label()) {
			t.Fatalf("vertex %q is not the graph's own pointer", v.Label())
		}
		return v.Label()
	}, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestStronglySeesIntLabels(t *testing.T) {
	g := gograph.New[int](gograph.Directed())
	_, _ = g.AddEdge(gograph.NewVertex(10), gograph.NewVertex(20))
	_, _ = g.AddEdge(gograph.NewVertex(20), gograph.NewVertex(30))

	got, err := StronglySees(g, 10, 30, func(v *gograph.Vertex[int]) int {
		return v.Label() / 10
	}, 4)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got {
		t.Fatalf("expected true for 3 distinct int authors with 4 members")
	}
}

func TestStronglySeesErrors(t *testing.T) {
	undirected := gograph.New[string]()
	undirected.AddVertexByLabel("a")
	undirected.AddVertexByLabel("b")

	directed := newGraph(t, [2]string{"a", "b"})
	idAuthor := func(v *gograph.Vertex[string]) string { return v.Label() }

	t.Run("undirected graph", func(t *testing.T) {
		got, err := StronglySees(undirected, "a", "b", idAuthor, 1)
		if !errors.Is(err, gograph.ErrNotDirected) {
			t.Fatalf("err = %v, want %v", err, gograph.ErrNotDirected)
		}
		if got {
			t.Fatalf("got true, want false")
		}
	})

	t.Run("missing from vertex", func(t *testing.T) {
		got, err := StronglySees(directed, "missing", "b", idAuthor, 1)
		if !errors.Is(err, gograph.ErrVertexDoesNotExist) {
			t.Fatalf("err = %v, want %v", err, gograph.ErrVertexDoesNotExist)
		}
		if got {
			t.Fatalf("got true, want false")
		}
	})

	t.Run("missing to vertex", func(t *testing.T) {
		got, err := StronglySees(directed, "a", "missing", idAuthor, 1)
		if !errors.Is(err, gograph.ErrVertexDoesNotExist) {
			t.Fatalf("err = %v, want %v", err, gograph.ErrVertexDoesNotExist)
		}
		if got {
			t.Fatalf("got true, want false")
		}
	})

	t.Run("members below 1", func(t *testing.T) {
		for _, m := range []int{0, -1, -10} {
			got, err := StronglySees(directed, "a", "b", idAuthor, m)
			if !errors.Is(err, ErrInvalidArgument) {
				t.Fatalf("members=%d: err = %v, want %v", m, err, ErrInvalidArgument)
			}
			if got {
				t.Fatalf("members=%d: got true, want false", m)
			}
		}
	})

	t.Run("nil author function", func(t *testing.T) {
		got, err := StronglySees(directed, "a", "b", nil, 1)
		if !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("err = %v, want %v", err, ErrInvalidArgument)
		}
		if got {
			t.Fatalf("got true, want false")
		}
	})
}
