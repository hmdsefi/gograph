package traverse

import (
	"errors"
	"math"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/hmdsefi/gograph"
)

type weightedEdge struct {
	from, to string
	weight   float64
}

func walkGraph(edges []weightedEdge, opts ...gograph.GraphOptionFunc) gograph.Graph[string] {
	g := gograph.New[string](opts...)
	for _, e := range edges {
		_, _ = g.AddEdge(
			gograph.NewVertex(e.from),
			gograph.NewVertex(e.to),
			gograph.WithEdgeWeight(e.weight),
		)
	}
	return g
}

func seeded() WalkOption {
	return WithRand(rand.New(rand.NewPCG(1, 2))) //nolint:gosec // seeded so failures are reproducible
}

func walkLabels(walks [][]*gograph.Vertex[string]) [][]string {
	out := make([][]string, 0, len(walks))
	for _, walk := range walks {
		labels := make([]string, 0, len(walk))
		for _, v := range walk {
			labels = append(labels, v.Label())
		}
		out = append(out, labels)
	}
	return out
}

func mustWalk(t *testing.T, g gograph.Graph[string], opts ...WalkOption) [][]string {
	t.Helper()
	walks, err := BiasedWalks(g, opts...)
	if err != nil {
		t.Fatalf("Expect BiasedWalks doesn't return error, but got %s", err)
	}
	return walkLabels(walks)
}

// share returns the part of the walks whose vertex at index i is label.
func share(walks [][]string, i int, label string) float64 {
	n := 0
	for _, walk := range walks {
		if walk[i] == label {
			n++
		}
	}
	return float64(n) / float64(len(walks))
}

func expectShare(t *testing.T, walks [][]string, i int, label string, expected float64) {
	t.Helper()
	if len(walks) == 0 {
		t.Fatal("Expect walks, but got none")
	}
	if got := share(walks, i, label); math.Abs(got-expected) > 0.03 {
		t.Errorf("Expect %s at index %d in about %.2f of the walks, but got %.2f", label, i, expected, got)
	}
}

func TestBiasedWalks_Defaults(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}, {"C", "A", 1}})

	walks, err := BiasedWalks(g)
	if err != nil {
		t.Fatalf("Expect BiasedWalks doesn't return error, but got %s", err)
	}
	if len(walks) != 10 {
		t.Fatalf("Expect 10 walks, but got %d", len(walks))
	}

	all := g.GetAllVertices()
	for i, walk := range walks {
		if len(walk) != 10 {
			t.Errorf("Expect walk %d to have 10 vertices, but got %d", i, len(walk))
		}
		if walk[0] != all[i%len(all)] {
			t.Errorf("Expect walk %d to begin at %s, but got %s", i, all[i%len(all)].Label(), walk[0].Label())
		}
		for j, v := range walk {
			if v != g.GetVertexByID(v.Label()) {
				t.Errorf("Expect the graph's own vertex for %s", v.Label())
			}
			if j > 0 && g.GetEdge(walk[j-1], v) == nil {
				t.Errorf("Expect an edge from %s to %s", walk[j-1].Label(), v.Label())
			}
		}
	}
}

func TestBiasedWalks_SameSeedSameWalks(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"A", "C", 2}, {"B", "C", 3}, {"C", "D", 4}}, gograph.Weighted())

	opts := func() []WalkOption {
		return []WalkOption{seeded(), WithWalks(20), WithReturn(0.5), WithInOut(2)}
	}
	first, second := mustWalk(t, g, opts()...), mustWalk(t, g, opts()...)
	if !slices.EqualFunc(first, second, slices.Equal[[]string]) {
		t.Errorf("Expect the same walks, but got %v and %v", first, second)
	}
}

func TestBiasedWalks_FollowsWeights(t *testing.T) {
	edges := []weightedEdge{{"A", "B", 1}, {"A", "C", 3}, {"A", "D", 6}, {"A", "E", 0}, {"A", "F", -2}}
	opts := []WalkOption{WithSources("A"), WithWalks(5000), WithWalkLength(2)}

	walks := mustWalk(t, walkGraph(edges, gograph.Weighted()), append(opts, seeded())...)
	for label, expected := range map[string]float64{"B": 0.1, "C": 0.3, "D": 0.6, "E": 0, "F": 0} {
		expectShare(t, walks, 1, label, expected)
	}

	walks = mustWalk(t, walkGraph(edges), append(opts, seeded())...)
	for _, label := range []string{"B", "C", "D", "E", "F"} {
		expectShare(t, walks, 1, label, 0.2)
	}
}

func TestBiasedWalks_NoPositiveWeight(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 0}, {"A", "C", -5}}, gograph.Weighted())

	for _, source := range []WalkOption{seeded(), WithRand(nil)} {
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(2), source)
		expectShare(t, walks, 1, "B", 0.5)
		expectShare(t, walks, 1, "C", 0.5)
	}
}

func TestBiasedWalks_ExtremeWeights(t *testing.T) {
	t.Run("infinite", func(t *testing.T) {
		g := walkGraph(
			[]weightedEdge{{"A", "B", math.Inf(1)}, {"A", "C", math.MaxFloat64}, {"A", "D", math.Inf(1)}},
			gograph.Weighted(),
		)
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(2), seeded())
		expectShare(t, walks, 1, "B", 0.5)
		expectShare(t, walks, 1, "D", 0.5)
	})

	t.Run("total above the largest float64", func(t *testing.T) {
		g := walkGraph([]weightedEdge{{"A", "B", math.MaxFloat64}, {"A", "C", math.MaxFloat64}}, gograph.Weighted())
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(2), seeded())
		expectShare(t, walks, 1, "B", 0.5)
	})

	t.Run("bias too small for a float64", func(t *testing.T) {
		g := walkGraph([]weightedEdge{{"A", "B", 1}})
		walks := mustWalk(t, g, WithSources("A"), WithWalks(1), WithWalkLength(4),
			WithReturn(math.MaxFloat64), WithInOut(math.SmallestNonzeroFloat64), seeded())
		if expected := []string{"A", "B", "A", "B"}; !slices.Equal(walks[0], expected) {
			t.Errorf("Expect walk %v, but got %v", expected, walks[0])
		}
	})

	t.Run("equal bias next to a much larger one", func(t *testing.T) {
		// No step returns to A, so p doesn't matter, however small it is.
		g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}, {"B", "D", 1}}, gograph.Directed())
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(3),
			WithReturn(math.SmallestNonzeroFloat64), WithInOut(math.MaxFloat64), seeded())
		expectShare(t, walks, 2, "C", 0.5)
		expectShare(t, walks, 2, "D", 0.5)
	})

	t.Run("weights that make up for the bias", func(t *testing.T) {
		// B steps back to A with a weight of 1e-300/1e-200, or on to C with 1e-100.
		g := walkGraph([]weightedEdge{{"A", "B", 1e-300}, {"B", "C", 1e-100}}, gograph.Weighted())
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(3),
			WithReturn(1e-200), seeded())
		expectShare(t, walks, 2, "A", 0.5)
		expectShare(t, walks, 2, "C", 0.5)
	})

	t.Run("subnormal weights", func(t *testing.T) {
		g := walkGraph([]weightedEdge{{"A", "B", 1e-310}, {"A", "C", 2e-310}}, gograph.Weighted())
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(2), seeded())
		expectShare(t, walks, 1, "B", 1.0/3)
		expectShare(t, walks, 1, "C", 2.0/3)
	})

	t.Run("subnormal bias", func(t *testing.T) {
		// Both the step back to A and the one on to C have a weight of 1e300.
		g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "A", 1e-10}, {"B", "C", 1e300}},
			gograph.Directed(), gograph.Weighted())
		walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(3),
			WithReturn(1e-310), seeded())
		expectShare(t, walks, 2, "A", 0.5)
		expectShare(t, walks, 2, "C", 0.5)
	})
}

func TestBiasedWalks_Return(t *testing.T) {
	// Every walk begins A, B. Then it steps back to A or onward to C.
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}})
	opts := []WalkOption{WithSources("A"), WithWalks(5000), WithWalkLength(3)}

	for _, tc := range []struct{ p, back float64 }{{0.01, 100.0 / 101}, {1, 0.5}, {4, 0.2}} {
		walks := mustWalk(t, g, append(opts, seeded(), WithReturn(tc.p))...)
		expectShare(t, walks, 2, "A", tc.back)
		expectShare(t, walks, 2, "C", 1-tc.back)
	}
}

func TestBiasedWalks_InOut(t *testing.T) {
	// A triangle A, B, C with a tail from B to D. After the step from A to B, C
	// is a neighbor of A and D isn't.
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}, {"C", "A", 0}, {"B", "D", 1}}, gograph.Weighted())
	opts := []WalkOption{WithSources("A"), WithWalks(5000), WithWalkLength(3)}

	for _, tc := range []struct{ q, near, far float64 }{
		{0.01, 1.0 / 102, 100.0 / 102},
		{1, 1.0 / 3, 1.0 / 3},
		{100, 1 / 2.01, 0.01 / 2.01},
	} {
		walks := mustWalk(t, g, append(opts, seeded(), WithInOut(tc.q))...)
		expectShare(t, walks, 2, "C", tc.near)
		expectShare(t, walks, 2, "D", tc.far)
	}
}

func TestBiasedWalks_DirectedNeighborsOfPrevious(t *testing.T) {
	// D has an edge to A, but A has none to D, so D isn't a neighbor of A.
	g := walkGraph(
		[]weightedEdge{{"A", "B", 1}, {"B", "C", 1}, {"B", "D", 1}, {"A", "C", 0}, {"D", "A", 1}},
		gograph.Directed(), gograph.Weighted(),
	)
	walks := mustWalk(t, g, WithSources("A"), WithWalks(5000), WithWalkLength(3), WithInOut(4), seeded())
	expectShare(t, walks, 2, "C", 0.8)
	expectShare(t, walks, 2, "D", 0.2)
}

func TestBiasedWalks_DeadEnd(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}}, gograph.Directed())

	walks := mustWalk(t, g, WithWalks(3))
	expected := [][]string{{"A", "B", "C"}, {"B", "C"}, {"C"}}
	if !slices.EqualFunc(walks, expected, slices.Equal[[]string]) {
		t.Errorf("Expect walks %v, but got %v", expected, walks)
	}
}

func TestBiasedWalks_Sources(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 1}, {"B", "C", 1}})
	starts := func(opts ...WalkOption) []string {
		out := make([]string, 0)
		for _, walk := range mustWalk(t, g, append(opts, WithWalkLength(1))...) {
			out = append(out, walk[0])
		}
		return out
	}

	if got, expected := starts(WithWalks(5), WithSources("C", "A")), []string{"C", "A", "C", "A", "C"}; !slices.Equal(got, expected) {
		t.Errorf("Expect starts %v, but got %v", expected, got)
	}
	if got, expected := starts(WithWalks(4), WithSources[string]()), []string{"A", "B", "C", "A"}; !slices.Equal(got, expected) {
		t.Errorf("Expect starts %v, but got %v", expected, got)
	}
	// fewer walks than vertices begin at the first vertices
	if got, expected := starts(WithWalks(2)), []string{"A", "B"}; !slices.Equal(got, expected) {
		t.Errorf("Expect starts %v, but got %v", expected, got)
	}
}

func TestBiasedWalks_EmptyGraph(t *testing.T) {
	walks, err := BiasedWalks(gograph.New[string]())
	if err != nil {
		t.Fatalf("Expect BiasedWalks doesn't return error, but got %s", err)
	}
	if walks == nil || len(walks) != 0 {
		t.Errorf("Expect no walks, but got %v", walks)
	}
}

func TestBiasedWalks_Errors(t *testing.T) {
	g := walkGraph([]weightedEdge{{"A", "B", 1}})

	for _, tc := range []struct {
		name     string
		opt      WalkOption
		expected error
	}{
		{"no walks", WithWalks(0), ErrInvalidWalk},
		{"no vertices", WithWalkLength(0), ErrInvalidWalk},
		{"zero p", WithReturn(0), ErrInvalidBias},
		{"NaN p", WithReturn(math.NaN()), ErrInvalidBias},
		{"negative q", WithInOut(-1), ErrInvalidBias},
		{"infinite q", WithInOut(math.Inf(1)), ErrInvalidBias},
		{"missing source", WithSources("A", "Z"), gograph.ErrVertexDoesNotExist},
		{"source of another type", WithSources(1), gograph.ErrVertexDoesNotExist},
	} {
		t.Run(tc.name, func(t *testing.T) {
			walks, err := BiasedWalks(g, tc.opt)
			if !errors.Is(err, tc.expected) {
				t.Errorf("Expect error %v, but got %v", tc.expected, err)
			}
			if walks != nil {
				t.Errorf("Expect no walks, but got %v", walks)
			}
		})
	}
}
