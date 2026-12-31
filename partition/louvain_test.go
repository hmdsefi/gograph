package partition

import (
	"errors"
	"math"
	"math/rand/v2"
	"reflect"
	"testing"

	"github.com/hmdsefi/gograph"
)

type louvainEdge struct {
	from, to string
	weight   float64
}

// louvainGraph adds the vertices first, so they come first in GetAllVertices.
func louvainGraph(vertices []string, edges []louvainEdge, options ...gograph.GraphOptionFunc) gograph.Graph[string] {
	g := gograph.New[string](options...)
	for _, label := range vertices {
		g.AddVertexByLabel(label)
	}
	for _, e := range edges {
		_, _ = g.AddEdge(gograph.NewVertex(e.from), gograph.NewVertex(e.to), gograph.WithEdgeWeight(e.weight))
	}
	return g
}

// clique links every pair of the labels, each with a weight of 1.
func clique(labels ...string) []louvainEdge {
	var edges []louvainEdge
	for i, from := range labels {
		for _, to := range labels[i+1:] {
			edges = append(edges, louvainEdge{from, to, 1})
		}
	}
	return edges
}

func join(lists ...[]louvainEdge) []louvainEdge {
	var all []louvainEdge
	for _, list := range lists {
		all = append(all, list...)
	}
	return all
}

// labelsOf fails the test if a vertex isn't the one that g holds.
func labelsOf[T comparable](t *testing.T, g gograph.Graph[T], communities [][]*gograph.Vertex[T]) [][]T {
	t.Helper()
	var labels [][]T
	for _, community := range communities {
		var members []T
		for _, v := range community {
			if g.GetVertexByID(v.Label()) != v {
				t.Errorf("Expect the graph's own vertex for %v", v.Label())
			}
			members = append(members, v.Label())
		}
		labels = append(labels, members)
	}
	return labels
}

func TestLouvain(t *testing.T) {
	inf, nan := math.Inf(1), math.NaN()
	directed, weighted := gograph.Directed(), gograph.Weighted()
	bridge := []louvainEdge{{"c", "d", 1}}
	cliques := join(clique("a", "b", "c"), clique("d", "e", "f"), bridge)
	// square has two heavy sides, ab and cd, unless weights are ignored.
	square := func(heavy, light float64) []louvainEdge {
		return []louvainEdge{{"a", "b", heavy}, {"b", "c", light}, {"c", "d", heavy}, {"d", "a", light}}
	}

	tests := []struct {
		name     string
		vertices []string
		edges    []louvainEdge
		options  []gograph.GraphOptionFunc
		expected [][]string
	}{
		{name: "empty graph"},
		{name: "one vertex", vertices: []string{"a"}, expected: [][]string{{"a"}}},
		{
			name:     "no edges",
			vertices: []string{"a", "b"},
			expected: [][]string{{"a"}, {"b"}},
		},
		{
			name:     "two cliques joined by one edge",
			edges:    cliques,
			expected: [][]string{{"a", "b", "c"}, {"d", "e", "f"}},
		},
		{
			name:     "members and communities follow the vertex order",
			vertices: []string{"f", "b", "e", "c", "a", "d"},
			edges:    cliques,
			expected: [][]string{{"f", "e", "d"}, {"b", "c", "a"}},
		},
		{
			name:     "a triangle",
			edges:    clique("a", "b", "c"),
			expected: [][]string{{"a", "b", "c"}},
		},
		{
			name:     "a directed triangle",
			edges:    []louvainEdge{{"a", "b", 1}, {"b", "c", 1}, {"c", "a", 1}},
			options:  []gograph.GraphOptionFunc{directed},
			expected: [][]string{{"a", "b", "c"}},
		},
		{
			name:     "separate components and an isolated vertex",
			vertices: []string{"a", "lone", "c"},
			edges:    []louvainEdge{{"a", "b", 1}, {"c", "d", 1}},
			expected: [][]string{{"a", "b"}, {"lone"}, {"c", "d"}},
		},
		{
			name:     "weights decide",
			edges:    square(5, 1),
			options:  []gograph.GraphOptionFunc{weighted},
			expected: [][]string{{"a", "b"}, {"c", "d"}},
		},
		{
			name:     "weights decide in a directed graph",
			edges:    square(1, 5),
			options:  []gograph.GraphOptionFunc{directed, weighted},
			expected: [][]string{{"a", "d"}, {"b", "c"}},
		},
		{
			// With the weights, a and b would stay on their own.
			name:     "weights don't count without Weighted",
			edges:    []louvainEdge{{"a", "b", -1}},
			expected: [][]string{{"a", "b"}},
		},
		{
			// a and b are linked by 2 + 2, more than the 3 of their other links.
			name: "both directions are added up",
			edges: []louvainEdge{
				{"a", "b", 2}, {"b", "a", 2}, {"b", "c", 3}, {"c", "d", 4}, {"d", "a", 3},
			},
			options:  []gograph.GraphOptionFunc{directed, weighted},
			expected: [][]string{{"a", "b"}, {"c", "d"}},
		},
		{
			name: "weights that aren't above zero are ignored",
			edges: []louvainEdge{
				{"a", "b", 1}, {"b", "c", 0}, {"c", "d", 1}, {"d", "e", -5}, {"e", "f", 1}, {"f", "a", nan},
			},
			options:  []gograph.GraphOptionFunc{weighted},
			expected: [][]string{{"a", "b"}, {"c", "d"}, {"e", "f"}},
		},
		{
			name:     "no weight above zero",
			edges:    []louvainEdge{{"a", "b", 0}, {"b", "c", -1}, {"a", "a", -1}},
			options:  []gograph.GraphOptionFunc{weighted},
			expected: [][]string{{"a"}, {"b"}, {"c"}},
		},
		{
			name:     "only infinite weights count when there are any",
			edges:    []louvainEdge{{"a", "b", inf}, {"b", "c", math.MaxFloat64}, {"c", "d", inf}},
			options:  []gograph.GraphOptionFunc{weighted},
			expected: [][]string{{"a", "b"}, {"c", "d"}},
		},
		{
			name:     "weights whose sum overflows",
			edges:    square(math.MaxFloat64, math.MaxFloat64/5),
			options:  []gograph.GraphOptionFunc{weighted},
			expected: [][]string{{"a", "b"}, {"c", "d"}},
		},
		{
			name:     "a self-loop joins its vertex to no other",
			edges:    []louvainEdge{{"a", "a", 1}, {"b", "c", 1}},
			expected: [][]string{{"a"}, {"b", "c"}},
		},
		{
			// Without the self-loops, a and b are one community. Their degrees
			// then make one edge between them less than expected.
			name:     "self-loops add to the degree",
			edges:    []louvainEdge{{"a", "b", 1}, {"a", "a", 1}, {"b", "b", 1}},
			expected: [][]string{{"a"}, {"b"}},
		},
		{
			name:     "self-loops add to the degree in a directed graph",
			edges:    []louvainEdge{{"a", "b", 1}, {"a", "a", 1}, {"b", "b", 1}},
			options:  []gograph.GraphOptionFunc{directed},
			expected: [][]string{{"a"}, {"b"}},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			g := louvainGraph(tt.vertices, tt.edges, tt.options...)
			for range 3 {
				communities, err := Louvain(g)
				if err != nil {
					t.Fatal(err)
				}
				if got := labelsOf(t, g, communities); !reflect.DeepEqual(got, tt.expected) {
					t.Fatalf("Expect %v, but got %v", tt.expected, got)
				}
			}
		})
	}
}

// TestLouvain_NaNLabel has two vertices that both have a NaN label, which only
// their pointers tell apart.
func TestLouvain_NaNLabel(t *testing.T) {
	g := gograph.New[float64]()
	_, _ = g.AddEdge(gograph.NewVertex(1.0), gograph.NewVertex(2.0))
	_, _ = g.AddEdge(gograph.NewVertex(3.0), gograph.NewVertex(math.NaN()))
	communities, err := Louvain(g)
	if err != nil {
		t.Fatal(err)
	}
	if len(communities) != 2 || len(communities[0]) != 2 || len(communities[1]) != 2 {
		t.Errorf("Expect two pairs, but got %v", communities)
	}
}

func TestLouvain_Resolution(t *testing.T) {
	// A ring of six triangles, each linked to the next.
	g := gograph.New[int]()
	for i := range 6 {
		a := 3 * i
		for _, e := range [][2]int{{a, a + 1}, {a + 1, a + 2}, {a + 2, a}, {a + 2, (a + 3) % 18}} {
			_, _ = g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1]))
		}
	}

	tests := []struct {
		resolution float64
		expected   int
	}{
		{1e-9, 1}, {1, 6}, {100, 18}, {math.MaxFloat64, 18},
	}
	for _, tt := range tests {
		communities, err := Louvain(g, WithResolution(tt.resolution))
		if err != nil {
			t.Fatal(err)
		}
		if len(communities) != tt.expected {
			t.Errorf("Expect %d communities at a resolution of %v, but got %v",
				tt.expected, tt.resolution, labelsOf(t, g, communities))
		}
	}

	for _, r := range []float64{0, -1, math.NaN(), math.Inf(1), math.Inf(-1)} {
		for _, g := range []gograph.Graph[int]{g, gograph.New[int]()} {
			if communities, err := Louvain(g, WithResolution(r)); !errors.Is(err, ErrInvalidResolution) || communities != nil {
				t.Errorf("Expect ErrInvalidResolution at a resolution of %v, but got %v and %v", r, communities, err)
			}
		}
	}
}

// TestLouvain_SplitsDisconnected has a community that falls apart: a vertex
// that held two others together leaves it, and neither of them gains from
// leaving too.
func TestLouvain_SplitsDisconnected(t *testing.T) {
	edges := []struct {
		from, to int
		weight   float64
	}{
		{5, 12, 3}, {11, 12, 4}, {2, 8, 2}, {10, 12, 3}, {0, 3, 2},
		{4, 6, 1}, {8, 9, 1}, {7, 1, 1}, {5, 9, 3}, {3, 5, 1},
	}
	g := gograph.New[int](gograph.Weighted())
	const n = 13
	for i := range n {
		g.AddVertexByLabel(i)
	}
	strength := make([][]float64, n)
	for i := range strength {
		strength[i] = make([]float64, n)
	}
	for _, e := range edges {
		_, _ = g.AddEdge(gograph.NewVertex(e.from), gograph.NewVertex(e.to), gograph.WithEdgeWeight(e.weight))
		strength[e.from][e.to], strength[e.to][e.from] = e.weight, e.weight
	}

	communities, err := Louvain(g, WithResolution(0.5))
	if err != nil {
		t.Fatal(err)
	}
	for _, members := range communities {
		if !isConnected(strength, members) {
			t.Errorf("Community %v isn't connected", labelsOf(t, g, [][]*gograph.Vertex[int]{members})[0])
		}
	}
}

// modularity computes the definition: over all pairs of vertices in the same
// community, the weight between them less the weight expected from their
// degrees, as a share of the total.
func modularity(strength [][]float64, community []int, resolution float64) float64 {
	degree := make([]float64, len(strength))
	var total, q float64
	for i, row := range strength {
		for _, w := range row {
			degree[i] += w
		}
		total += degree[i]
	}
	for i, row := range strength {
		for j, w := range row {
			if community[i] == community[j] {
				q += w - resolution*degree[i]*degree[j]/total
			}
		}
	}
	return q / total
}

// TestLouvain_RandomGraphs checks what holds for every result: each vertex is
// in one community, each community is connected, and the modularity is at least
// that of every vertex alone, and can't be raised by joining two communities.
func TestLouvain_RandomGraphs(t *testing.T) {
	rng := rand.New(rand.NewPCG(1, 188)) //nolint:gosec // seeded so runs are comparable
	for range 3000 {
		n := 2 + rng.IntN(24)
		var options []gograph.GraphOptionFunc
		directed, weighted := rng.IntN(2) == 0, rng.IntN(2) == 0
		if directed {
			options = append(options, gograph.Directed())
		}
		if weighted {
			options = append(options, gograph.Weighted())
		}
		g := gograph.New[int](options...)
		for i := range n {
			g.AddVertexByLabel(i)
		}
		strength := make([][]float64, n)
		for i := range strength {
			strength[i] = make([]float64, n)
		}
		edges := 0
		for range 1 + rng.IntN(3*n) {
			from, to, weight := rng.IntN(n), rng.IntN(n), float64(rng.IntN(6)-1)
			if _, err := g.AddEdge(gograph.NewVertex(from), gograph.NewVertex(to), gograph.WithEdgeWeight(weight)); err != nil {
				continue
			}
			if !weighted {
				weight = 1
			}
			if weight > 0 {
				strength[from][to] += weight
				strength[to][from] += weight
				edges++
			}
		}
		if edges == 0 {
			continue
		}

		resolution := []float64{1, 0.5, 2}[rng.IntN(3)]
		communities, err := Louvain(g, WithResolution(resolution))
		if err != nil {
			t.Fatal(err)
		}

		community, alone := make([]int, n), make([]int, n)
		for i := range n {
			community[i], alone[i] = -1, i
		}
		for c, members := range communities {
			for _, v := range members {
				if community[v.Label()] != -1 {
					t.Fatalf("Vertex %d is in two communities", v.Label())
				}
				community[v.Label()] = c
			}
			if !isConnected(strength, members) {
				t.Fatalf("Community %v isn't connected, with weights %v", labelsOf(t, g, communities)[c], strength)
			}
		}
		for i, c := range community {
			if c == -1 {
				t.Fatalf("Vertex %d is in no community", i)
			}
		}

		const rounding = 1e-9
		got := modularity(strength, community, resolution)
		if least := modularity(strength, alone, resolution); got < least-rounding {
			t.Fatalf("Expect a modularity of at least %v, but got %v", least, got)
		}
		for a := range communities {
			for b := range a {
				merged := append([]int(nil), community...)
				for i, c := range merged {
					if c == a {
						merged[i] = b
					}
				}
				if more := modularity(strength, merged, resolution); more > got+rounding {
					t.Fatalf("Joining communities %d and %d of %v raises the modularity from %v to %v",
						a, b, labelsOf(t, g, communities), got, more)
				}
			}
		}
	}
}

func isConnected(strength [][]float64, members []*gograph.Vertex[int]) bool {
	left := make(map[int]bool, len(members))
	for _, v := range members {
		left[v.Label()] = true
	}
	stack := []int{members[0].Label()}
	delete(left, stack[0])
	for len(stack) > 0 {
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for u := range left {
			if strength[v][u] > 0 {
				delete(left, u)
				stack = append(stack, u)
			}
		}
	}
	return len(left) == 0
}
