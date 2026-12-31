package centrality

import (
	"errors"
	"fmt"
	"maps"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/hmdsefi/gograph"
)

type edge struct {
	from, to string
	weight   float64
}

func newGraph(edges []edge, opts ...gograph.GraphOptionFunc) gograph.Graph[string] {
	g := gograph.New[string](opts...)
	for _, e := range edges {
		_, _ = g.AddEdge(gograph.NewVertex(e.from), gograph.NewVertex(e.to), gograph.WithEdgeWeight(e.weight))
	}
	return g
}

// exact makes the iteration run until the scores are as good as float64 allows.
var exact = []Option{WithTolerance(1e-15), WithMaxIterations(10_000)}

func mustRank(t *testing.T, g gograph.Graph[string], opts ...Option) map[string]float64 {
	t.Helper()
	scores, err := PageRank(g, opts...)
	if err != nil {
		t.Fatalf("Expect PageRank doesn't return error, but got %s", err)
	}
	return scores
}

func mustPersonalize(t *testing.T, g gograph.Graph[string], sources []string, opts ...Option) map[string]float64 {
	t.Helper()
	scores, err := PersonalizedPageRank(g, sources, opts...)
	if err != nil {
		t.Fatalf("Expect PersonalizedPageRank doesn't return error, but got %s", err)
	}
	return scores
}

func expectScores(t *testing.T, got, expected map[string]float64, tolerance float64) {
	t.Helper()
	if len(got) != len(expected) {
		t.Errorf("Expect %d scores, but got %d", len(expected), len(got))
	}
	for label, score := range expected {
		if s, ok := got[label]; !ok || !(math.Abs(s-score) <= tolerance) {
			t.Errorf("Expect score %v for %s, but got %v", score, label, s)
		}
	}
}

func expectSumOne(t *testing.T, scores map[string]float64) {
	t.Helper()
	var sum float64
	for _, s := range scores {
		sum += s
	}
	if !(math.Abs(sum-1) <= 1e-9) {
		t.Errorf("Expect the scores to sum to 1, but got %v", sum)
	}
}

var triangle = []edge{{"A", "B", 1}, {"A", "C", 1}, {"B", "C", 1}, {"C", "A", 1}}

func TestPageRank_Iterations(t *testing.T) {
	g := newGraph(triangle, gograph.Directed())

	a, b, c := 1.0/3, 1.0/3, 1.0/3
	for n := 1; n <= 4; n++ {
		a, b, c = 0.05+0.85*c, 0.05+0.85*a/2, 0.05+0.85*(a/2+b)
		scores := mustRank(t, g, WithTolerance(0), WithMaxIterations(n))
		expectScores(t, scores, map[string]float64{"A": a, "B": b, "C": c}, 1e-12)
		expectSumOne(t, scores)
	}
}

func TestPageRank_Converges(t *testing.T) {
	g := newGraph(triangle, gograph.Directed())

	// Solving a = 0.05 + 0.85c, b = 0.05 + 0.425a, c = 0.05 + 0.425a + 0.85b.
	a := 0.128625 / 0.3316875
	expected := map[string]float64{"A": a, "B": 0.05 + 0.425*a, "C": (a - 0.05) / 0.85}
	expectScores(t, mustRank(t, g, exact...), expected, 1e-12)
	expectScores(t, mustRank(t, g), expected, 1e-5)
}

func TestPageRank_NoOutgoingEdges(t *testing.T) {
	// b = 0.075 + 0.425b + 0.85a and a = 0.075 + 0.425b, since the walk at B
	// goes to A or B with an equal chance.
	a := 0.5 / 1.425
	g := newGraph([]edge{{"A", "B", 1}}, gograph.Directed())
	expectScores(t, mustRank(t, g, exact...), map[string]float64{"A": a, "B": 1 - a}, 1e-12)

	// PersonalizedPageRank sends it back to the source, A.
	a = 1 / 1.85
	expectScores(t, mustPersonalize(t, g, []string{"A"}, exact...), map[string]float64{"A": a, "B": 1 - a}, 1e-12)

	isolated := gograph.New[string]()
	isolated.AddVertexByLabel("A")
	isolated.AddVertexByLabel("B")
	expectScores(t, mustRank(t, isolated), map[string]float64{"A": 0.5, "B": 0.5}, 1e-12)
	expectScores(t, mustPersonalize(t, isolated, []string{"B"}), map[string]float64{"A": 0, "B": 1}, 1e-12)
}

func TestPageRank_Undirected(t *testing.T) {
	path := []edge{{"A", "B", 1}, {"B", "C", 1}, {"C", "D", 1}}
	bothWays := append([]edge{{"B", "A", 1}, {"C", "B", 1}, {"D", "C", 1}}, path...)

	scores := mustRank(t, newGraph(path), exact...)
	expectScores(t, scores, mustRank(t, newGraph(bothWays, gograph.Directed()), exact...), 1e-12)
	expectSumOne(t, scores)

	// Without restarts, the score of a vertex would be its share of the edge
	// ends, so close to that the order must be right.
	if !(scores["B"] > scores["A"]) || math.Abs(scores["B"]-scores["C"]) > 1e-12 {
		t.Errorf("Expect B and C to have equal scores above that of A, but got %v", scores)
	}
}

func TestPageRank_SelfLoop(t *testing.T) {
	// A walk at A stays or goes to B, each with an equal chance.
	scores := mustRank(t, newGraph([]edge{{"A", "A", 1}, {"A", "B", 1}, {"B", "A", 1}}, gograph.Directed()), exact...)
	b := (0.075 + 0.425) / 1.425
	expectScores(t, scores, map[string]float64{"A": 1 - b, "B": b}, 1e-12)
}

func TestPageRank_Weights(t *testing.T) {
	// Scores of B and C after one step from A alone: the chance of each edge.
	chances := func(b, c float64, opts ...gograph.GraphOptionFunc) map[string]float64 {
		g := newGraph([]edge{{"A", "B", b}, {"A", "C", c}}, append(opts, gograph.Directed())...)
		scores := mustPersonalize(t, g, []string{"A"}, WithDamping(0.5), WithMaxIterations(1))
		return map[string]float64{"B": 2 * scores["B"], "C": 2 * scores["C"]}
	}

	for _, tc := range []struct{ b, c, chanceB, chanceC float64 }{
		{1, 3, 0.25, 0.75},
		{1, 0, 1, 0},
		{1, -5, 1, 0},
		{0, -5, 0, 0}, // as if A had no outgoing edges.
		{math.NaN(), 2, 0, 1},
		{math.Inf(1), math.MaxFloat64, 1, 0},
		{math.Inf(1), math.Inf(1), 0.5, 0.5},
		{math.MaxFloat64, math.MaxFloat64, 0.5, 0.5},
	} {
		t.Run(fmt.Sprintf("%g and %g", tc.b, tc.c), func(t *testing.T) {
			expectScores(t, chances(tc.b, tc.c, gograph.Weighted()), map[string]float64{"B": tc.chanceB, "C": tc.chanceC}, 1e-12)
			expectScores(t, chances(tc.b, tc.c), map[string]float64{"B": 0.5, "C": 0.5}, 1e-12)
		})
	}
}

// TestPageRank_ManyWeightedEdges has more edges than are read from the graph
// at a time, each with a weight of its own.
func TestPageRank_ManyWeightedEdges(t *testing.T) {
	const leaves = 150
	var edges []edge
	expected := map[string]float64{"hub": 0.5}
	for i := 1; i <= leaves; i++ {
		leaf := fmt.Sprintf("leaf %d", i)
		edges = append(edges, edge{"hub", leaf, float64(i)}, edge{leaf, "hub", 1})
		expected[leaf] = 0.5 * float64(i) / (leaves * (leaves + 1) / 2)
	}
	g := newGraph(edges, gograph.Directed(), gograph.Weighted())

	// One step from the hub alone: half of the walk restarts at the hub, and
	// the other half follows one of its edges.
	scores := mustPersonalize(t, g, []string{"hub"}, WithDamping(0.5), WithMaxIterations(1))
	expectScores(t, scores, expected, 1e-12)
}

// TestPageRank_NaNLabel has a neighbor whose label isn't equal to itself, so
// it can't be found by its label.
func TestPageRank_NaNLabel(t *testing.T) {
	g := gograph.New[float64](gograph.Directed())
	if _, err := g.AddEdge(gograph.NewVertex(1.0), gograph.NewVertex(math.NaN())); err != nil {
		t.Fatal(err)
	}
	scores, err := PageRank(g)
	if err != nil {
		t.Fatal(err)
	}
	for label, score := range scores {
		if math.IsNaN(label) != (score > 0.5) {
			t.Errorf("Expect only the vertex with the NaN label to score above 0.5, but %v scores %v", label, score)
		}
	}
}

func TestPageRank_ZeroDamping(t *testing.T) {
	g := newGraph(triangle, gograph.Directed())
	expectScores(t, mustRank(t, g, WithDamping(0)), map[string]float64{"A": 1.0 / 3, "B": 1.0 / 3, "C": 1.0 / 3}, 1e-12)
	expectScores(t, mustPersonalize(t, g, []string{"B"}, WithDamping(0)), map[string]float64{"A": 0, "B": 1, "C": 0}, 1e-12)
}

func TestPersonalizedPageRank_NearSource(t *testing.T) {
	path := []edge{{"A", "B", 1}, {"B", "C", 1}, {"C", "D", 1}, {"D", "E", 1}, {"E", "F", 1}, {"F", "G", 1}}
	scores := mustPersonalize(t, newGraph(path), []string{"A"}, exact...)
	expectSumOne(t, scores)

	// A has one edge and B has two, so B can score above A. From B on, the
	// scores fall with the distance.
	labels := []string{"B", "C", "D", "E", "F", "G"}
	for i := 1; i < len(labels); i++ {
		if !(scores[labels[i]] < scores[labels[i-1]]) {
			t.Errorf("Expect %s to score below %s, but got %v", labels[i], labels[i-1], scores)
		}
	}
	if near := scores["A"] + scores["B"]; near < 0.5 {
		t.Errorf("Expect A and B to have more than half of the total, but got %v", near)
	}
}

func TestPersonalizedPageRank_Sources(t *testing.T) {
	g := newGraph(append([]edge{{"X", "A", 1}}, triangle...), gograph.Directed())

	scores := mustPersonalize(t, g, []string{"A"}, exact...)
	if scores["X"] != 0 {
		t.Errorf("Expect score 0 for X, which A doesn't reach, but got %v", scores["X"])
	}

	// The scores for two sources are the mean of the scores for each of them.
	a, b := scores, mustPersonalize(t, g, []string{"X"}, exact...)
	expected := make(map[string]float64)
	for label := range a {
		expected[label] = (a[label] + b[label]) / 2
	}
	expectScores(t, mustPersonalize(t, g, []string{"A", "X"}, exact...), expected, 1e-12)
	expectScores(t, mustPersonalize(t, g, []string{"X", "A", "X"}, exact...), expected, 1e-12)
}

func TestPersonalizedPageRank_EverySource(t *testing.T) {
	g := newGraph(triangle, gograph.Directed())
	expectScores(t, mustPersonalize(t, g, []string{"A", "B", "C"}, exact...), mustRank(t, g, exact...), 1e-12)
}

// TestPageRank_RandomWalk compares the scores with a simulation of the walk
// that the doc comment describes.
func TestPageRank_RandomWalk(t *testing.T) {
	r := rand.New(rand.NewPCG(187, 1)) //nolint:gosec // seeded so failures are reproducible
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	const n = 12
	for i := range n {
		g.AddVertexByLabel(i)
	}
	for range 25 {
		_, _ = g.AddEdge(g.GetVertexByID(r.IntN(n-1)), g.GetVertexByID(r.IntN(n)), gograph.WithEdgeWeight(float64(r.IntN(5))))
	}

	const total = 1_000_000
	var visits [n]int
	current := 0
	for range total {
		visits[current]++
		var weights [n]float64
		var sum float64
		for x := range g.GetVertexByID(current).AllNeighbors() {
			weights[x.Label()] = g.GetEdge(g.GetVertexByID(current), x).Weight()
			sum += weights[x.Label()]
		}
		if sum == 0 || r.Float64() >= 0.85 {
			current = r.IntN(n)
			continue
		}
		target := r.Float64() * sum
		for current = 0; target >= weights[current]; current++ {
			target -= weights[current]
		}
	}

	scores, err := PageRank(g)
	if err != nil {
		t.Fatalf("Expect PageRank doesn't return error, but got %s", err)
	}
	for i, count := range visits {
		if share := float64(count) / total; math.Abs(share-scores[i]) > 0.005 {
			t.Errorf("Expect score %v for %d, as in the simulation, but got %v", share, i, scores[i])
		}
	}
}

func TestPageRank_Repeatable(t *testing.T) {
	g := newGraph(append([]edge{{"D", "A", 2}, {"C", "D", 7}, {"D", "B", 0.3}}, triangle...), gograph.Weighted())
	first := mustRank(t, g)
	for range 10 {
		if again := mustRank(t, g); !maps.Equal(first, again) {
			t.Fatalf("Expect the same scores on every run, but got %v and %v", first, again)
		}
	}
}

func TestPageRank_EmptyGraph(t *testing.T) {
	scores := mustRank(t, gograph.New[string]())
	if scores == nil || len(scores) != 0 {
		t.Errorf("Expect an empty map, but got %v", scores)
	}
}

func TestPageRank_Errors(t *testing.T) {
	g := newGraph(triangle, gograph.Directed())

	for _, tc := range []struct {
		name     string
		opt      Option
		expected error
	}{
		{"negative damping", WithDamping(-0.1), ErrInvalidDamping},
		{"damping of 1", WithDamping(1), ErrInvalidDamping},
		{"NaN damping", WithDamping(math.NaN()), ErrInvalidDamping},
		{"negative tolerance", WithTolerance(-1), ErrInvalidTolerance},
		{"NaN tolerance", WithTolerance(math.NaN()), ErrInvalidTolerance},
		{"no iterations", WithMaxIterations(0), ErrInvalidMaxIterations},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if scores, err := PageRank(g, tc.opt); scores != nil || !errors.Is(err, tc.expected) {
				t.Errorf("Expect PageRank to return error %v, but got %v and %v", tc.expected, scores, err)
			}
			if scores, err := PersonalizedPageRank(g, []string{"A"}, tc.opt); scores != nil || !errors.Is(err, tc.expected) {
				t.Errorf("Expect PersonalizedPageRank to return error %v, but got %v and %v", tc.expected, scores, err)
			}
		})
	}

	for _, sources := range [][]string{nil, {}, {"Z"}, {"A", "Z"}} {
		scores, err := PersonalizedPageRank(g, sources)
		if scores != nil || !errors.Is(err, gograph.ErrVertexDoesNotExist) {
			t.Errorf("Expect error %v for sources %v, but got %v and %v", gograph.ErrVertexDoesNotExist, sources, scores, err)
		}
	}
}
