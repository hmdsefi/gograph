package path

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

// tourComplete returns a complete undirected graph whose edge weights are the
// Manhattan distances between the given points. Vertex i has the label
// names[i].
func tourComplete(names []string, points [][2]int) gograph.Graph[string] {
	g := gograph.New[string](gograph.Weighted())
	vertices := make([]*gograph.Vertex[string], len(names))
	for i, name := range names {
		vertices[i] = g.AddVertexByLabel(name)
	}
	for i := range points {
		for j := i + 1; j < len(points); j++ {
			d := math.Abs(float64(points[i][0]-points[j][0])) + math.Abs(float64(points[i][1]-points[j][1]))
			_, _ = g.AddEdge(vertices[i], vertices[j], gograph.WithEdgeWeight(d))
		}
	}
	return g
}

// tourCost returns the cost of visiting stops in order and returning to the
// first, each leg the cheapest path under the edge weights.
func tourCost(t *testing.T, g gograph.Graph[string], tour []*gograph.Vertex[string]) float64 {
	t.Helper()
	total := 0.0
	for i, v := range tour {
		next := tour[(i+1)%len(tour)]
		paths, err := DijkstraPaths(g, v.Label())
		if err != nil {
			t.Fatal(err)
		}
		d, ok := paths.Distance(next.Label())
		if !ok {
			t.Fatalf("%s can't reach %s", v.Label(), next.Label())
		}
		total += d
	}
	return total
}

func TestTour_FourStopsFindsTheBestTour(t *testing.T) {
	// The corners of a 3 by 1 rectangle: going around costs 8, and any tour
	// that crosses costs more.
	g := tourComplete([]string{"A", "C", "B", "D"}, [][2]int{{0, 0}, {3, 1}, {3, 0}, {0, 1}})
	tour, cost, err := Tour(g, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cost != 8 {
		t.Fatalf("cost = %v, want 8 for %v", cost, pathLabels(tour))
	}
	if tour[0].Label() != "A" || len(tour) != 4 {
		t.Fatalf("tour = %v, want 4 stops starting at A", pathLabels(tour))
	}
}

func TestTour_TwoOptImprovesNearestNeighbor(t *testing.T) {
	names := []string{"A", "B", "C", "D", "E"}
	g := tourComplete(names, [][2]int{{4, 5}, {3, 0}, {3, 3}, {1, 3}, {1, 5}})

	// Nearest neighbor alone: A C D E, then B, costs 20.
	s, err := newTourSearch(g, g.GetAllVertices(), (*gograph.Edge[string]).Weight)
	if err != nil {
		t.Fatal(err)
	}
	nn := newTwoOpt(s.distances())
	if !nn.nearestNeighbor() || nn.total() != 20 {
		t.Fatalf("nearest neighbor costs %v, want 20", nn.total())
	}

	tour, cost, err := Tour(g, names, nil)
	if err != nil {
		t.Fatal(err)
	}
	if cost != 16 {
		t.Fatalf("cost = %v, want 16 after 2-opt, for %v", cost, pathLabels(tour))
	}
	if got := tourCost(t, g, tour); got != cost {
		t.Fatalf("the tour %v costs %v, but Tour reports %v", pathLabels(tour), got, cost)
	}
}

func TestTour_OneAndTwoStops(t *testing.T) {
	g := directedWeighted(weightedEdge{"A", "B", 2}, weightedEdge{"B", "C", 3}, weightedEdge{"C", "A", 4})

	tour, cost, err := Tour(g, []string{"B"}, nil)
	if err != nil || !reflect.DeepEqual(pathLabels(tour), []string{"B"}) || cost != 0 {
		t.Errorf("one stop: got %v, %v, %v; want [B], 0", pathLabels(tour), cost, err)
	}

	// A to B costs 2, and B back to A goes through C for 3+4.
	tour, cost, err = Tour(g, []string{"A", "B"}, nil)
	if err != nil || !reflect.DeepEqual(pathLabels(tour), []string{"A", "B"}) || cost != 9 {
		t.Errorf("two stops: got %v, %v, %v; want [A B], 9", pathLabels(tour), cost, err)
	}
	if tour[0] != g.GetVertexByID("A") || tour[1] != g.GetVertexByID("B") {
		t.Error("the stops are not the graph's own pointers")
	}
}

func TestTour_PathsGoThroughOtherVertices(t *testing.T) {
	// A road network: the stops have no edges between them, only through
	// the junction J.
	g := gograph.New[string](gograph.Weighted())
	j := g.AddVertexByLabel("J")
	for name, w := range map[string]float64{"A": 1, "B": 2, "C": 3} {
		_, _ = g.AddEdge(g.AddVertexByLabel(name), j, gograph.WithEdgeWeight(w))
	}

	tour, cost, err := Tour(g, []string{"A", "B", "C"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Each leg goes through J: (1+2) + (2+3) + (3+1).
	if cost != 12 || len(tour) != 3 || tour[0].Label() != "A" {
		t.Fatalf("got %v, %v; want 3 stops from A costing 12", pathLabels(tour), cost)
	}
}

func TestTour_Errors(t *testing.T) {
	g := directedWeighted(weightedEdge{"A", "B", 1}, weightedEdge{"B", "A", 1}, weightedEdge{"C", "A", 1})
	negative := directedWeighted(weightedEdge{"A", "B", 1}, weightedEdge{"B", "A", -1})
	negativeSelfLoop := directedWeighted(weightedEdge{"A", "A", -1}, weightedEdge{"A", "B", 1}, weightedEdge{"B", "A", 1})
	negativeAfterOneStop := directedWeighted(weightedEdge{"A", "B", 1}, weightedEdge{"B", "C", -1})

	tests := []struct {
		name  string
		g     gograph.Graph[string]
		stops []string
		want  error
	}{
		{"missing stop", g, []string{"A", "X"}, gograph.ErrVertexDoesNotExist},
		{"repeated stop", g, []string{"A", "B", "A"}, ErrInvalidStops},
		{"no way to the next stop", g, []string{"A", "C"}, ErrUnreachable},
		{"no way back to the first stop", g, []string{"C", "A"}, ErrUnreachable},
		{"negative cost", negative, nil, ErrNegativeWeight},
		{"negative self-loop", negativeSelfLoop, nil, ErrNegativeWeight},
		{"negative cost reachable from a single stop", negativeAfterOneStop, []string{"A"}, ErrNegativeWeight},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			tour, cost, err := Tour(tc.g, tc.stops, nil)
			if !errors.Is(err, tc.want) || tour != nil || cost != 0 {
				t.Errorf("got %v, %v, %v; want nil, 0, %v", pathLabels(tour), cost, err, tc.want)
			}
		})
	}

	tour, cost, err := Tour(gograph.New[string](), nil, nil)
	if tour != nil || cost != 0 || err != nil {
		t.Errorf("empty graph: got %v, %v, %v; want nil, 0, nil", tour, cost, err)
	}
}

func TestTour_CostFunctionAndSkippedEdges(t *testing.T) {
	g := gograph.New[string](gograph.Weighted())
	a, b, c := g.AddVertexByLabel("A"), g.AddVertexByLabel("B"), g.AddVertexByLabel("C")
	_, _ = g.AddEdge(a, b, gograph.WithEdgeWeight(math.NaN()))
	_, _ = g.AddEdge(b, c, gograph.WithEdgeWeight(math.Inf(1)))
	_, _ = g.AddEdge(a, c, gograph.WithEdgeWeight(5))
	_, _ = g.AddEdge(a, a, gograph.WithEdgeWeight(0.5)) // a self-loop never makes a path cheaper

	// Under the weights, A-B and B-C are unusable, so B can't be reached.
	if _, _, err := Tour(g, nil, nil); !errors.Is(err, ErrUnreachable) {
		t.Errorf("weights: error = %v, want ErrUnreachable", err)
	}

	// Counting edges instead, every pair is one edge apart.
	hops := func(*gograph.Edge[string]) float64 { return 1 }
	tour, cost, err := Tour(g, nil, hops)
	if err != nil || cost != 3 || len(tour) != 3 {
		t.Errorf("hops: got %v, %v, %v; want 3 stops costing 3", pathLabels(tour), cost, err)
	}
}

func TestTour_DirectedRunIsCostedBackward(t *testing.T) {
	// One-way streets in a ring A -> B -> C -> D -> A cost 1 each, and the
	// other way costs 10. Reversing any run would make it cost more, so the
	// tour follows the ring.
	var edges []weightedEdge
	ring := []string{"A", "B", "C", "D"}
	for i, from := range ring {
		to := ring[(i+1)%len(ring)]
		edges = append(edges, weightedEdge{from, to, 1}, weightedEdge{to, from, 10})
	}
	g := directedWeighted(edges...)
	tour, cost, err := Tour(g, []string{"A", "C", "B", "D"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A", "B", "C", "D"}; !reflect.DeepEqual(pathLabels(tour), want) || cost != 4 {
		t.Fatalf("got %v, %v; want %v, 4", pathLabels(tour), cost, want)
	}
}

// tourRandom returns a random graph with n vertices, about m edges with
// weights from 1 to 9, directed or not.
func tourRandom(rng *rand.Rand, n, m int, directed bool) gograph.Graph[string] {
	var g gograph.Graph[string]
	if directed {
		g = gograph.New[string](gograph.Directed(), gograph.Weighted())
	} else {
		g = gograph.New[string](gograph.Weighted())
	}
	vertices := make([]*gograph.Vertex[string], n)
	for i := range vertices {
		vertices[i] = g.AddVertexByLabel(strconv.Itoa(i))
	}
	for range m {
		_, _ = g.AddEdge(vertices[rng.IntN(n)], vertices[rng.IntN(n)], gograph.WithEdgeWeight(float64(1+rng.IntN(9))))
	}
	return g
}

// bestTour returns the cheapest tour cost over every order of the stops that
// keeps the first one first, from the matrix of cheapest costs.
func bestTour(dist [][]float64) float64 {
	m := len(dist)
	order := make([]int, m)
	for i := range order {
		order[i] = i
	}
	best := math.Inf(1)
	var permute func(k int)
	permute = func(k int) {
		if k == m {
			sum := 0.0
			for i := range order {
				sum += dist[order[i]][order[(i+1)%m]]
			}
			best = min(best, sum)
			return
		}
		for i := k; i < m; i++ {
			order[k], order[i] = order[i], order[k]
			permute(k + 1)
			order[k], order[i] = order[i], order[k]
		}
	}
	permute(1)
	return best
}

func TestTour_RandomGraphs(t *testing.T) {
	rng := rand.New(rand.NewPCG(13, 21)) //nolint:gosec // seeded so failures are reproducible
	for trial := range 600 {
		n := 2 + rng.IntN(10)
		directed := trial%2 == 0
		g := tourRandom(rng, n, n+rng.IntN(3*n), directed)
		var stops []string
		for _, i := range rng.Perm(n)[:1+rng.IntN(min(n, 7))] {
			stops = append(stops, strconv.Itoa(i))
		}

		tour, cost, err := Tour(g, stops, nil)
		if errors.Is(err, ErrUnreachable) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		if len(tour) != len(stops) || tour[0].Label() != stops[0] {
			t.Fatalf("trial %d: tour %v for stops %v", trial, pathLabels(tour), stops)
		}
		seen := map[string]bool{}
		for _, v := range tour {
			if seen[v.Label()] || g.GetVertexByID(v.Label()) != v {
				t.Fatalf("trial %d: tour %v repeats a stop or isn't the graph's own", trial, pathLabels(tour))
			}
			seen[v.Label()] = true
		}
		if len(tour) > 1 {
			if got := tourCost(t, g, tour); got != cost {
				t.Fatalf("trial %d: the tour %v costs %v, but Tour reports %v", trial, pathLabels(tour), got, cost)
			}
		}

		// No single reversal of a run makes the tour cheaper, and the tour
		// is never cheaper than the best one.
		vertices := make([]*gograph.Vertex[string], len(tour))
		copy(vertices, tour)
		s, _ := newTourSearch(g, vertices, (*gograph.Edge[string]).Weight)
		dist := s.distances()
		local := &twoOpt{dist: dist, order: make([]int, len(tour))}
		for i := range local.order {
			local.order[i] = i
		}
		for i := 1; i < len(tour)-1; i++ {
			for j := i + 1; j < len(tour); j++ {
				local.reverse(i, j)
				if local.total() < cost-1e-9 {
					t.Fatalf("trial %d: reversing %d..%d of %v gives %v, below %v", trial, i, j, pathLabels(tour), local.total(), cost)
				}
				local.reverse(i, j)
			}
		}
		if best := bestTour(dist); cost < best-1e-9 {
			t.Fatalf("trial %d: cost %v is below the best tour %v", trial, cost, best)
		}
	}
}

func TestTour_SameTourOnEveryRun(t *testing.T) {
	rng := rand.New(rand.NewPCG(8, 8)) //nolint:gosec // seeded so failures are reproducible
	g := tourRandom(rng, 40, 160, false)
	first, firstCost, err := Tour(g, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	for range 5 {
		again, cost, _ := Tour(g, nil, nil)
		if !reflect.DeepEqual(first, again) || cost != firstCost {
			t.Fatal("two runs differ")
		}
	}
}

func ExampleTour() {
	// A depot and three customers on a road network. The customers have no
	// road between them except through the junction.
	g := gograph.New[string](gograph.Weighted())
	depot, junction := g.AddVertexByLabel("depot"), g.AddVertexByLabel("junction")
	north, east, south := g.AddVertexByLabel("north"), g.AddVertexByLabel("east"), g.AddVertexByLabel("south")
	_, _ = g.AddEdge(depot, junction, gograph.WithEdgeWeight(2))
	_, _ = g.AddEdge(junction, north, gograph.WithEdgeWeight(3))
	_, _ = g.AddEdge(junction, east, gograph.WithEdgeWeight(4))
	_, _ = g.AddEdge(junction, south, gograph.WithEdgeWeight(5))
	_, _ = g.AddEdge(north, east, gograph.WithEdgeWeight(1))

	tour, cost, err := Tour(g, []string{"depot", "south", "east", "north"}, nil)
	if err != nil {
		fmt.Println(err)
		return
	}
	fmt.Println(pathLabels(tour), cost)
	// Output:
	// [depot north east south] 22
}

func BenchmarkTour(b *testing.B) {
	const n = 100
	g := astarGrid(n)
	rng := rand.New(rand.NewPCG(6, 6)) //nolint:gosec // seeded so runs are comparable
	for _, m := range []int{20, 100} {
		stops := make([]int, m)
		for i, v := range rng.Perm(n * n)[:m] {
			stops[i] = v
		}
		b.Run("stops="+strconv.Itoa(m), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, _, err := Tour(g, stops, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
