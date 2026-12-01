package dag

import (
	"errors"
	"fmt"
	"math"
	"math/rand/v2"
	"reflect"
	"slices"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

// byLabel returns a function that reads a value per label, 0 when missing.
func byLabel(values map[string]float64) func(*gograph.Vertex[string]) float64 {
	return func(v *gograph.Vertex[string]) float64 { return values[v.Label()] }
}

func TestOrderByAncestorScore_Chain(t *testing.T) {
	// A pays little, B pays well but needs A, C pays the most per byte alone
	// but needs both.
	g := newGraph(t, [2]string{"A", "B"}, [2]string{"B", "C"})
	fee := map[string]float64{"A": 1, "B": 9, "C": 20}
	size := map[string]float64{"A": 2, "B": 2, "C": 4}

	order, err := OrderByAncestorScore(g, byLabel(fee), byLabel(size))
	if err != nil {
		t.Fatal(err)
	}
	// A: 1/2 = 0.5, B: 10/4 = 2.5, C: 30/8 = 3.75.
	if want := []string{"C", "B", "A"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want %v", labels(order), want)
	}
	for i, v := range order {
		if v != g.GetVertexByID(v.Label()) {
			t.Errorf("vertex %d is not the graph's own pointer", i)
		}
	}
}

func TestOrderByAncestorScore_SharedAncestorCountsOnce(t *testing.T) {
	// D has two parents, B and C, that share the ancestor A. Its set is A, B,
	// C and D, so its score is 10/4 = 2.5. Counting A once per path would
	// give 20/5 = 4 and put D ahead of E, whose score is 3.
	g := newGraph(t, [2]string{"A", "B"}, [2]string{"A", "C"}, [2]string{"B", "D"}, [2]string{"C", "D"})
	g.AddVertexByLabel("E")
	fee := map[string]float64{"A": 10, "E": 3}
	order, err := OrderByAncestorScore(g, byLabel(fee), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A: 10, B: 5, C: 5 (a tie, in GetAllVertices order), E: 3, D: 2.5.
	if want := []string{"A", "B", "C", "E", "D"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want %v", labels(order), want)
	}
}

func TestOrderByAncestorScore_Denominators(t *testing.T) {
	g := newGraph(t, [2]string{"A", "B"})

	// B's own size is 0, but A's makes the sum 3.
	order, err := OrderByAncestorScore(g, byLabel(map[string]float64{"A": 3, "B": 9}), byLabel(map[string]float64{"A": 3}))
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"B", "A"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want %v", labels(order), want)
	}

	// A's set has only A, whose size is 0.
	order, err = OrderByAncestorScore(g, nil, byLabel(map[string]float64{"B": 1}))
	if !errors.Is(err, ErrZeroDenominator) || order != nil {
		t.Fatalf("got %v, %v; want nil, ErrZeroDenominator", labels(order), err)
	}

	// Sizes that cancel out are a zero sum too.
	_, err = OrderByAncestorScore(g, nil, byLabel(map[string]float64{"A": 2, "B": -2}))
	if !errors.Is(err, ErrZeroDenominator) {
		t.Fatalf("error = %v, want ErrZeroDenominator", err)
	}
}

func TestOrderByAncestorScore_CancellingSumsDependOnTheGrouping(t *testing.T) {
	// D's set is A, B and D. Left to right, 1e16 - 1e16 + 1 is 1, but the
	// sums are grouped differently and 1 is lost next to -1e16, so the set
	// sums to 0. The doc comment says cancelling values can do this. The
	// result is the same on every run.
	g := newGraph(t, [2]string{"A", "D"}, [2]string{"B", "D"})
	den := byLabel(map[string]float64{"A": 1e16, "B": -1e16, "D": 1})
	for range 3 {
		order, err := OrderByAncestorScore(g, nil, den)
		if !errors.Is(err, ErrZeroDenominator) || order != nil {
			t.Fatalf("got %v, %v; want nil, ErrZeroDenominator", labels(order), err)
		}
	}

	// Integers that stay below 2^53 add up exactly, so the same shape with
	// small values is fine.
	order, err := OrderByAncestorScore(g, nil, byLabel(map[string]float64{"A": 3, "B": -2, "D": 1}))
	if err != nil || len(order) != 3 {
		t.Fatalf("got %v, %v; want all three vertices", labels(order), err)
	}
}

func TestOrderByAncestorScore_NilFunctions(t *testing.T) {
	// With a nil den the score is the fee sum over the set divided by its
	// size, and with a nil num every score is 0, so the order is the
	// vertex order.
	g := newGraph(t, [2]string{"A", "C"}, [2]string{"B", "C"}, [2]string{"C", "D"})
	fee := map[string]float64{"A": 4, "B": 1, "C": 1, "D": 10}

	order, err := OrderByAncestorScore(g, byLabel(fee), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A: 4, B: 1, C: 6/3 = 2, D: 16/4 = 4, so D ties with A and comes after
	// it.
	if want := []string{"A", "D", "C", "B"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want %v", labels(order), want)
	}

	order, err = OrderByAncestorScore(g, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"A", "C", "B", "D"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want GetAllVertices order %v", labels(order), want)
	}
}

func TestOrderByAncestorScore_ReadsEachVertexOnce(t *testing.T) {
	g := newGraph(t, [2]string{"A", "B"}, [2]string{"A", "C"}, [2]string{"B", "D"}, [2]string{"C", "D"})
	numCalls, denCalls := map[string]int{}, map[string]int{}
	_, err := OrderByAncestorScore(g,
		func(v *gograph.Vertex[string]) float64 { numCalls[v.Label()]++; return 1 },
		func(v *gograph.Vertex[string]) float64 { denCalls[v.Label()]++; return 1 },
	)
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"A", "B", "C", "D"} {
		if numCalls[label] != 1 || denCalls[label] != 1 {
			t.Errorf("%s: num called %d times, den %d times, want once each", label, numCalls[label], denCalls[label])
		}
	}
}

func TestOrderByAncestorScore_NaNScoresGoLast(t *testing.T) {
	g := newGraph(t, [2]string{"A", "B"}, [2]string{"C", "D"})
	fee := map[string]float64{"A": math.NaN(), "C": math.Inf(1), "D": 1}
	order, err := OrderByAncestorScore(g, byLabel(fee), nil)
	if err != nil {
		t.Fatal(err)
	}
	// A and B have NaN sums, C and D +Inf.
	if want := []string{"C", "D", "A", "B"}; !reflect.DeepEqual(labels(order), want) {
		t.Fatalf("order = %v, want %v", labels(order), want)
	}
}

func TestOrderByAncestorScore_Errors(t *testing.T) {
	undirected := gograph.New[string]()
	_, _ = undirected.AddEdge(gograph.NewVertex("A"), gograph.NewVertex("B"))
	if _, err := OrderByAncestorScore(undirected, nil, nil); !errors.Is(err, gograph.ErrNotDirected) {
		t.Errorf("undirected: error = %v, want ErrNotDirected", err)
	}

	cycle := newGraph(t, [2]string{"A", "B"}, [2]string{"B", "C"}, [2]string{"C", "B"})
	if _, err := OrderByAncestorScore(cycle, nil, nil); !errors.Is(err, gograph.ErrDAGHasCycle) {
		t.Errorf("cycle: error = %v, want ErrDAGHasCycle", err)
	}

	selfLoop := newGraph(t, [2]string{"A", "A"})
	if _, err := OrderByAncestorScore(selfLoop, nil, nil); !errors.Is(err, gograph.ErrDAGHasCycle) {
		t.Errorf("self-loop: error = %v, want ErrDAGHasCycle", err)
	}

	order, err := OrderByAncestorScore(gograph.New[string](gograph.Directed()), nil, nil)
	if order != nil || err != nil {
		t.Errorf("empty graph: got %v, %v; want nil, nil", order, err)
	}
}

// bruteForceAncestorScores returns the ranking by a search back from each
// vertex, with the sums added in GetAllVertices order.
func bruteForceAncestorScores(g gograph.Graph[int], num, den map[int]float64) ([]int, error) {
	vertices := g.GetAllVertices()
	position := map[int]int{}
	for i, v := range vertices {
		position[v.Label()] = i
	}
	score := make([]float64, len(vertices))
	for i, v := range vertices {
		ancestors, err := Ancestors(g, v.Label())
		if err != nil {
			return nil, err
		}
		set := []int{v.Label()}
		for _, a := range ancestors {
			set = append(set, a.Label())
		}
		slices.SortFunc(set, func(a, b int) int { return position[a] - position[b] })
		n, d := 0.0, 0.0
		for _, label := range set {
			n += num[label]
			d += den[label]
		}
		if d == 0 {
			return nil, ErrZeroDenominator
		}
		score[i] = n / d
	}
	order := make([]int, len(vertices))
	for i := range order {
		order[i] = i
	}
	slices.SortStableFunc(order, func(a, b int) int {
		switch {
		case score[a] > score[b]:
			return -1
		case score[a] < score[b]:
			return 1
		}
		return 0
	})
	out := make([]int, len(order))
	for i, o := range order {
		out[i] = vertices[o].Label()
	}
	return out, nil
}

func TestOrderByAncestorScore_MatchesASearchFromEachVertex(t *testing.T) {
	rng := rand.New(rand.NewPCG(4, 40)) //nolint:gosec // seeded so failures are reproducible
	for trial := range 300 {
		// Up to 300 vertices, so the sums cross several blocks of 64.
		n := 1 + rng.IntN(300)
		g := gograph.New[int](gograph.Directed())
		vertices := make([]*gograph.Vertex[int], n)
		for i, label := range rng.Perm(n) {
			vertices[i] = g.AddVertexByLabel(label)
		}
		// Edges go from a lower position in a random order to a higher one,
		// so the graph is acyclic but its topological order differs from
		// GetAllVertices order.
		rank := rng.Perm(n)
		for range rng.IntN(4 * n) {
			a, b := rng.IntN(n), rng.IntN(n)
			if rank[a] < rank[b] {
				_, _ = g.AddEdge(vertices[a], vertices[b])
			}
		}
		// Small integers keep every sum exact, and few distinct values make
		// ties common.
		num, den := map[int]float64{}, map[int]float64{}
		for i := range n {
			num[i] = float64(rng.IntN(8))
			den[i] = float64(1 + rng.IntN(3))
		}

		want, err := bruteForceAncestorScores(g, num, den)
		if err != nil {
			t.Fatal(err)
		}
		got, err := OrderByAncestorScore(g,
			func(v *gograph.Vertex[int]) float64 { return num[v.Label()] },
			func(v *gograph.Vertex[int]) float64 { return den[v.Label()] },
		)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(labels(got), want) {
			t.Fatalf("trial %d, %d vertices: order = %v, want %v", trial, n, labels(got), want)
		}
	}
}

func TestOrderByAncestorScore_SameOrderOnEveryRun(t *testing.T) {
	rng := rand.New(rand.NewPCG(9, 9)) //nolint:gosec // seeded so failures are reproducible
	g := gograph.New[int](gograph.Directed())
	vertices := make([]*gograph.Vertex[int], 200)
	for i := range vertices {
		vertices[i] = g.AddVertexByLabel(i)
	}
	for range 800 {
		a, b := rng.IntN(200), rng.IntN(200)
		if a < b {
			_, _ = g.AddEdge(vertices[a], vertices[b])
		}
	}
	num := func(v *gograph.Vertex[int]) float64 { return float64(v.Label()%7) / 3 }
	first, _ := OrderByAncestorScore(g, num, nil)
	for range 5 {
		again, _ := OrderByAncestorScore(g, num, nil)
		if !reflect.DeepEqual(first, again) {
			t.Fatal("two runs differ")
		}
	}
}

func ExampleOrderByAncestorScore() {
	// A transaction can only be mined after the ones it spends from. Rank
	// each by the fee rate of itself and everything it needs.
	g := gograph.New[string](gograph.Directed())
	parent, child := g.AddVertexByLabel("parent"), g.AddVertexByLabel("child")
	g.AddVertexByLabel("other")
	_, _ = g.AddEdge(parent, child)

	fee := map[string]float64{"parent": 100, "child": 2000, "other": 900}
	size := map[string]float64{"parent": 200, "child": 200, "other": 300}

	order, err := OrderByAncestorScore(g,
		func(v *gograph.Vertex[string]) float64 { return fee[v.Label()] },
		func(v *gograph.Vertex[string]) float64 { return size[v.Label()] },
	)
	if err != nil {
		fmt.Println(err)
		return
	}
	for _, v := range order {
		fmt.Println(v.Label())
	}
	// Output:
	// child
	// other
	// parent
}

// ancestorScoreGraph returns a random DAG with n vertices and about m edges,
// each from a lower label to a higher one.
func ancestorScoreGraph(n, m int) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(5, 5)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Directed())
	vertices := make([]*gograph.Vertex[int], n)
	for i := range vertices {
		vertices[i] = g.AddVertexByLabel(i)
	}
	for range m {
		a, b := rng.IntN(n), rng.IntN(n)
		if a > b {
			a, b = b, a
		}
		if a != b {
			_, _ = g.AddEdge(vertices[a], vertices[b])
		}
	}
	return g
}

func BenchmarkOrderByAncestorScore(b *testing.B) {
	num := func(v *gograph.Vertex[int]) float64 { return float64(v.Label() % 100) }
	for _, n := range []int{1_000, 10_000} {
		g := ancestorScoreGraph(n, 5*n)
		b.Run("vertices="+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := OrderByAncestorScore(g, num, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
