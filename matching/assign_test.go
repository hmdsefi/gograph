package matching

import (
	"errors"
	"maps"
	"math"
	"math/rand/v2"
	"testing"

	"github.com/hmdsefi/gograph"
)

type pair struct {
	left, right string
	cost        float64
}

func newGraph(pairs []pair, opts ...gograph.GraphOptionFunc) gograph.Graph[string] {
	g := gograph.New[string](append(opts, gograph.Weighted())...)
	for _, label := range []string{"a", "b", "c", "x", "y", "z"} {
		g.AddVertexByLabel(label)
	}
	for _, p := range pairs {
		_, _ = g.AddEdge(g.GetVertexByID(p.left), g.GetVertexByID(p.right), gograph.WithEdgeWeight(p.cost))
	}
	return g
}

func TestAssign(t *testing.T) {
	ab, abc := []string{"a", "b"}, []string{"a", "b", "c"}
	xy, xyz := []string{"x", "y"}, []string{"x", "y", "z"}

	for _, tc := range []struct {
		name        string
		edges       []pair
		left, right []string
		pairs       map[string]string
		cost        float64
	}{
		{
			name:  "the cheapest pair isn't in the cheapest matching",
			edges: []pair{{"a", "x", 1}, {"a", "y", 2}, {"b", "x", 3}, {"b", "y", 9}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "y", "b": "x"}, cost: 5,
		},
		{
			name:  "a missing edge forces a higher cost",
			edges: []pair{{"a", "x", 1}, {"a", "y", 2}, {"b", "y", 9}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "x", "b": "y"}, cost: 10,
		},
		{
			name:  "more on the left",
			edges: []pair{{"a", "x", 5}, {"a", "y", 9}, {"b", "x", 4}, {"b", "y", 9}, {"c", "x", 9}, {"c", "y", 1}},
			left:  abc, right: xy,
			pairs: map[string]string{"b": "x", "c": "y"}, cost: 5,
		},
		{
			name:  "more on the right",
			edges: []pair{{"a", "x", 5}, {"a", "y", 9}, {"a", "z", 2}, {"b", "x", 3}, {"b", "y", 9}, {"b", "z", 1}},
			left:  ab, right: xyz,
			pairs: map[string]string{"a": "z", "b": "x"}, cost: 5,
		},
		{
			name:  "a vertex without an edge",
			edges: []pair{{"a", "x", 5}, {"a", "y", 9}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "x"}, cost: 5,
		},
		{
			name:  "two that can only have the same one",
			edges: []pair{{"a", "x", 5}, {"b", "x", 3}, {"c", "x", 4}, {"c", "y", 8}},
			left:  abc, right: xyz,
			pairs: map[string]string{"b": "x", "c": "y"}, cost: 11,
		},
		{
			name:  "a pair is made even if it costs more",
			edges: []pair{{"a", "x", -10}, {"a", "y", 100}, {"b", "x", 50}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "y", "b": "x"}, cost: 150,
		},
		{
			name:  "negative costs",
			edges: []pair{{"a", "x", -1}, {"a", "y", -5}, {"b", "x", 2}, {"b", "y", -4}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "x", "b": "y"}, cost: -5,
		},
		{
			name:  "ties go by the order of the sides",
			edges: []pair{{"b", "y", 0}, {"b", "x", 0}, {"a", "y", 0}, {"a", "x", 0}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "x", "b": "y"}, cost: 0,
		},
		{
			name:  "costs near the largest float64",
			edges: []pair{{"a", "x", -math.MaxFloat64}, {"a", "y", math.MaxFloat64}, {"b", "x", 0}, {"b", "y", math.MaxFloat64}},
			left:  ab, right: xy,
			pairs: map[string]string{"a": "x", "b": "y"}, cost: 0,
		},
		{
			name:  "edges outside the two sides",
			edges: []pair{{"a", "b", 1}, {"x", "y", 1}, {"a", "z", 1}, {"c", "x", 1}, {"a", "a", 1}},
			left:  ab, right: xy,
			pairs: map[string]string{}, cost: 0,
		},
		{
			name:  "no left side",
			edges: []pair{{"a", "x", 1}},
			right: xy,
			pairs: map[string]string{}, cost: 0,
		},
		{
			name:  "no right side",
			edges: []pair{{"a", "x", 1}},
			left:  ab,
			pairs: map[string]string{}, cost: 0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for _, opts := range [][]gograph.GraphOptionFunc{{gograph.Directed()}, nil} {
				pairs, cost, err := Assign(newGraph(tc.edges, opts...), tc.left, tc.right)
				if err != nil {
					t.Fatalf("Expect Assign doesn't return error, but got %s", err)
				}
				if pairs == nil || !maps.Equal(pairs, tc.pairs) || cost != tc.cost {
					t.Errorf("Expect pairs %v with cost %v, but got %v with cost %v", tc.pairs, tc.cost, pairs, cost)
				}
			}
		})
	}
}

func TestAssign_Direction(t *testing.T) {
	edges := []pair{{"x", "a", 3}}

	pairs, cost, err := Assign(newGraph(edges, gograph.Directed()), []string{"a"}, []string{"x"})
	if err != nil || len(pairs) != 0 || cost != 0 {
		t.Errorf("Expect no pairs from an edge from right to left, but got %v, %v and %v", pairs, cost, err)
	}

	pairs, cost, err = Assign(newGraph(edges), []string{"a"}, []string{"x"})
	if err != nil || pairs["a"] != "x" || cost != 3 {
		t.Errorf("Expect an undirected edge to be allowed in either role, but got %v, %v and %v", pairs, cost, err)
	}
}

func TestAssign_Unweighted(t *testing.T) {
	g := gograph.New[string](gograph.Directed())
	for _, e := range [][2]string{{"a", "x"}, {"a", "y"}, {"b", "x"}} {
		_, _ = g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1]))
	}

	pairs, cost, err := Assign(g, []string{"a", "b"}, []string{"x", "y"})
	if err != nil {
		t.Fatalf("Expect Assign doesn't return error, but got %s", err)
	}
	if expected := map[string]string{"a": "y", "b": "x"}; !maps.Equal(pairs, expected) || cost != 0 {
		t.Errorf("Expect pairs %v with cost 0, but got %v with cost %v", expected, pairs, cost)
	}
}

func TestAssign_Errors(t *testing.T) {
	for _, tc := range []struct {
		name        string
		left, right []string
		cost        float64
		expected    error
	}{
		{"missing on the left", []string{"a", "?"}, []string{"x"}, 1, gograph.ErrVertexDoesNotExist},
		{"missing on the right", []string{"a"}, []string{"?"}, 1, gograph.ErrVertexDoesNotExist},
		{"twice on the left", []string{"a", "b", "a"}, []string{"x"}, 1, ErrInvalidSides},
		{"twice on the right", []string{"a"}, []string{"x", "x"}, 1, ErrInvalidSides},
		{"on both sides", []string{"a", "x"}, []string{"x"}, 1, ErrInvalidSides},
		{"NaN cost", []string{"a"}, []string{"x"}, math.NaN(), ErrInvalidCost},
		{"infinite cost", []string{"a"}, []string{"x"}, math.Inf(1), ErrInvalidCost},
		{"negative infinite cost", []string{"a"}, []string{"x"}, math.Inf(-1), ErrInvalidCost},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := newGraph([]pair{{"a", "x", tc.cost}, {"b", "y", math.NaN()}}, gograph.Directed())
			pairs, cost, err := Assign(g, tc.left, tc.right)
			if !errors.Is(err, tc.expected) || pairs != nil || cost != 0 {
				t.Errorf("Expect error %v, but got %v, %v and %v", tc.expected, pairs, cost, err)
			}
		})
	}

	// The NaN is on an edge that isn't between the two sides.
	g := newGraph([]pair{{"a", "x", 1}, {"b", "y", math.NaN()}}, gograph.Directed())
	if _, cost, err := Assign(g, []string{"a"}, []string{"x", "y"}); err != nil || cost != 1 {
		t.Errorf("Expect cost 1 and no error, but got %v and %v", cost, err)
	}
}

// cheapest tries every matching. It returns the size of the largest one, and
// the lowest cost of that size.
func cheapest(costs [][]float64, l int, used []bool) (int, float64) {
	if l == len(costs) {
		return 0, 0
	}
	size, cost := cheapest(costs, l+1, used)
	for r, c := range costs[l] {
		if used[r] || math.IsNaN(c) {
			continue
		}
		used[r] = true
		s, rest := cheapest(costs, l+1, used)
		used[r] = false
		if s++; s > size || s == size && rest+c < cost {
			size, cost = s, rest+c
		}
	}
	return size, cost
}

func TestAssign_EveryMatching(t *testing.T) {
	r := rand.New(rand.NewPCG(194, 1)) //nolint:gosec // seeded so failures are reproducible
	for i := range 3000 {
		costs := make([][]float64, r.IntN(6))
		n, density := r.IntN(6), r.Float64()
		g := gograph.New[int](gograph.Directed(), gograph.Weighted())
		left, right := make([]int, len(costs)), make([]int, n)
		for y := range right {
			right[y] = 100 + y
			g.AddVertexByLabel(right[y])
		}
		for x := range costs {
			left[x] = x
			g.AddVertexByLabel(x)
			costs[x] = make([]float64, n)
			for y := range costs[x] {
				costs[x][y] = math.NaN()
				if r.Float64() < density {
					costs[x][y] = float64(r.IntN(21) - 10)
					_, _ = g.AddEdge(g.GetVertexByID(x), g.GetVertexByID(100+y), gograph.WithEdgeWeight(costs[x][y]))
				}
			}
		}

		size, expected := cheapest(costs, 0, make([]bool, n))
		pairs, cost, err := Assign(g, left, right)
		if err != nil {
			t.Fatalf("Expect Assign doesn't return error, but got %s", err)
		}
		var sum float64
		taken := make(map[int]bool)
		for x, y := range pairs {
			sum += costs[x][y-100] // NaN if the pair isn't allowed.
			taken[y] = true
		}
		if len(pairs) != size || len(taken) != size || cost != expected || sum != expected {
			t.Fatalf("Graph %d: expect %d pairs with cost %v, but got %v with cost %v", i, size, expected, pairs, cost)
		}
	}
}

// TestAssign_CloseCosts has two costs into x that are one float64 step apart.
func TestAssign_CloseCosts(t *testing.T) {
	none := math.NaN()
	costs := [][]float64{
		{none, 1, none},
		{math.Nextafter(6, 7), none, none},
		{3, none, math.Nextafter(math.Nextafter(1, 2), 2)},
		{none, 3, none},
		{6, none, none},
	}
	left, right := []string{"a", "b", "c", "d", "e"}, []string{"x", "y", "z"}
	g := gograph.New[string](gograph.Directed(), gograph.Weighted())
	for l, row := range costs {
		for r, cost := range row {
			if !math.IsNaN(cost) {
				_, _ = g.AddEdge(gograph.NewVertex(left[l]), gograph.NewVertex(right[r]), gograph.WithEdgeWeight(cost))
			}
		}
	}
	size, expected := cheapest(costs, 0, make([]bool, len(right)))
	got, cost, err := Assign(g, left, right)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != size || cost != expected {
		t.Errorf("Expect %d pairs at a cost of %v, but got %v at %v", size, expected, got, cost)
	}
}

func randomGraph(n int, seed uint64) (gograph.Graph[int], []int, []int) {
	r := rand.New(rand.NewPCG(194, seed)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	left, right := make([]int, n), make([]int, n)
	for i := range n {
		left[i], right[i] = i, n+i
		g.AddVertexByLabel(i)
		g.AddVertexByLabel(n + i)
	}
	for _, x := range left {
		for _, y := range right {
			_, _ = g.AddEdge(g.GetVertexByID(x), g.GetVertexByID(y), gograph.WithEdgeWeight(r.Float64()))
		}
	}
	return g, left, right
}

// TestAssign_CostOverflowsOnTheWay has costs whose sum overflows before the
// last one brings it back in range.
func TestAssign_CostOverflowsOnTheWay(t *testing.T) {
	most := math.MaxFloat64
	quarter := math.Nextafter(most, 0) / 4
	for _, tc := range []struct {
		costs [3]float64
		want  float64
	}{
		{[3]float64{most, most, -most}, most},
		// Rounding on the way would push this one over the limit.
		{[3]float64{quarter, -most, -quarter}, -most},
		{[3]float64{most, most, 1}, math.Inf(1)},
	} {
		g := newGraph([]pair{{"a", "x", tc.costs[0]}, {"b", "y", tc.costs[1]}, {"c", "z", tc.costs[2]}}, gograph.Directed())
		pairs, cost, err := Assign(g, []string{"a", "b", "c"}, []string{"x", "y", "z"})
		if err != nil {
			t.Fatal(err)
		}
		if len(pairs) != 3 || cost != tc.want {
			t.Errorf("Expect 3 pairs at a cost of %v for %v, but got %v at %v", tc.want, tc.costs, pairs, cost)
		}
	}
}

func TestAssign_Repeatable(t *testing.T) {
	g, left, right := randomGraph(30, 2)
	first, cost, err := Assign(g, left, right)
	if err != nil || len(first) != 30 {
		t.Fatalf("Expect 30 pairs, but got %v and %v", first, err)
	}
	for range 5 {
		if pairs, c, _ := Assign(g, left, right); !maps.Equal(pairs, first) || c != cost {
			t.Fatalf("Expect the same pairs on every run, but got %v and %v", first, pairs)
		}
	}
}
