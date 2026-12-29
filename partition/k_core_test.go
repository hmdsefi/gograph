package partition

import (
	"errors"
	"math"
	"math/rand"
	"reflect"
	"testing"

	"github.com/hmdsefi/gograph"
)

func coreTestGraph(edges [][2]int, options ...gograph.GraphOptionFunc) gograph.Graph[int] {
	g := gograph.New[int](options...)
	for _, e := range edges {
		_, _ = g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1]))
	}

	return g
}

func vertexLabels(vertices []*gograph.Vertex[int]) []int {
	labels := make([]int, 0, len(vertices))
	for _, v := range vertices {
		labels = append(labels, v.Label())
	}

	return labels
}

func TestCoreNumbers(t *testing.T) {
	clique := [][2]int{{1, 2}, {1, 3}, {1, 4}, {2, 3}, {2, 4}, {3, 4}}

	tests := []struct {
		name    string
		edges   [][2]int
		options []gograph.GraphOptionFunc
		want    map[int]int
	}{
		{
			name: "empty graph",
			want: map[int]int{},
		},
		{
			name:  "clique with a pendant leaf",
			edges: append([][2]int{{4, 5}}, clique...),
			want:  map[int]int{1: 3, 2: 3, 3: 3, 4: 3, 5: 1},
		},
		{
			name:  "separate triangle",
			edges: append([][2]int{{6, 7}, {7, 8}, {8, 6}}, clique...),
			want:  map[int]int{1: 3, 2: 3, 3: 3, 4: 3, 6: 2, 7: 2, 8: 2},
		},
		{
			name:  "deleting a leaf lowers the next vertex of a path",
			edges: [][2]int{{1, 2}, {2, 3}, {3, 4}},
			want:  map[int]int{1: 1, 2: 1, 3: 1, 4: 1},
		},
		{
			name:    "directed edge counts for both ends",
			edges:   [][2]int{{1, 2}, {1, 3}, {2, 3}},
			options: []gograph.GraphOptionFunc{gograph.Directed()},
			want:    map[int]int{1: 2, 2: 2, 3: 2},
		},
		{
			name:    "directed edges in both directions count once",
			edges:   [][2]int{{1, 2}, {2, 1}},
			options: []gograph.GraphOptionFunc{gograph.Directed()},
			want:    map[int]int{1: 1, 2: 1},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CoreNumbers(coreTestGraph(tt.edges, tt.options...)); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("CoreNumbers() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestCoreNumbers_SelfLoop(t *testing.T) {
	for _, options := range [][]gograph.GraphOptionFunc{nil, {gograph.Directed()}} {
		g := coreTestGraph([][2]int{{1, 1}, {1, 2}, {3, 3}}, options...)
		if !g.ContainsEdge(gograph.NewVertex(1), gograph.NewVertex(1)) {
			t.Fatal("the graph has no self-loop")
		}

		want := map[int]int{1: 1, 2: 1, 3: 0}
		if got := CoreNumbers(g); !reflect.DeepEqual(got, want) {
			t.Fatalf("CoreNumbers() = %v, want %v", got, want)
		}
	}
}

func TestKCore(t *testing.T) {
	g := coreTestGraph([][2]int{{5, 4}, {4, 3}, {4, 2}, {3, 2}})
	g.AddVertexByLabel(9)

	tests := []struct {
		k    int
		want []int
	}{
		{0, []int{5, 4, 3, 2, 9}},
		{1, []int{5, 4, 3, 2}},
		{2, []int{4, 3, 2}},
		{3, []int{}},
	}
	for _, tt := range tests {
		core, err := KCore(g, tt.k)
		if err != nil {
			t.Fatalf("KCore(%d) returned %v", tt.k, err)
		}
		if core == nil {
			t.Fatalf("KCore(%d) returned a nil slice", tt.k)
		}
		if got := vertexLabels(core); !reflect.DeepEqual(got, tt.want) {
			t.Fatalf("KCore(%d) = %v, want %v", tt.k, got, tt.want)
		}
		for _, v := range core {
			if v != g.GetVertexByID(v.Label()) {
				t.Fatalf("KCore(%d) returned a copy of vertex %d", tt.k, v.Label())
			}
		}
	}
}

func TestKCore_InvalidK(t *testing.T) {
	core, err := KCore(coreTestGraph([][2]int{{1, 2}}), -1)
	if !errors.Is(err, ErrInvalidK) || core != nil {
		t.Fatalf("KCore(-1) = %v, %v, want nil, %v", core, err, ErrInvalidK)
	}
}

func TestKCore_EmptyGraph(t *testing.T) {
	core, err := KCore(gograph.New[int](), 0)
	if err != nil || core == nil || len(core) != 0 {
		t.Fatalf("KCore() = %v, %v, want an empty slice", core, err)
	}
}

// A NaN label can't be looked up, but its vertex has neighbors like any other.
func TestKCore_NaNLabel(t *testing.T) {
	for _, options := range [][]gograph.GraphOptionFunc{nil, {gograph.Directed()}} {
		g := gograph.New[float64](options...)
		for _, e := range [][2]float64{{0, 1}, {2, 3}, {2, math.NaN()}, {math.NaN(), 3}, {4, math.NaN()}} {
			_, _ = g.AddEdge(gograph.NewVertex(e[0]), gograph.NewVertex(e[1]))
		}

		// Every vertex has a neighbor, and for 4 it is a NaN vertex only.
		numbers := CoreNumbers(g)
		for label := range 5 {
			if got := numbers[float64(label)]; got != 1 {
				t.Fatalf("core number of %d = %d, want 1", label, got)
			}
		}

		core, err := KCore(g, 1)
		if err != nil || len(core) != len(g.GetAllVertices()) {
			t.Fatalf("KCore(1) = %d vertices, %v, want all %d", len(core), err, len(g.GetAllVertices()))
		}

		core, err = KCore(g, 2)
		if err != nil || len(core) != 0 {
			t.Fatalf("KCore(2) = %d vertices, %v, want none", len(core), err)
		}
	}
}

// peel finds the k-core from its definition: it deletes the vertices with
// fewer than k neighbors until none are left.
func peel(g gograph.Graph[int], k int) []int {
	neighbors := make(map[int]map[int]bool)
	for _, v := range g.GetAllVertices() {
		neighbors[v.Label()] = make(map[int]bool)
	}
	for _, e := range g.AllEdges() {
		a, b := e.Source().Label(), e.Destination().Label()
		if a != b {
			neighbors[a][b], neighbors[b][a] = true, true
		}
	}

	for changed := true; changed; {
		changed = false
		for v, set := range neighbors {
			if len(set) < k {
				for u := range set {
					delete(neighbors[u], v)
				}
				delete(neighbors, v)
				changed = true
			}
		}
	}

	core := make([]int, 0)
	for _, v := range g.GetAllVertices() {
		if _, ok := neighbors[v.Label()]; ok {
			core = append(core, v.Label())
		}
	}

	return core
}

func TestKCore_RandomGraphs(t *testing.T) {
	for seed := range int64(200) {
		rnd := rand.New(rand.NewSource(seed)) //nolint:gosec // a fixed seed keeps the test repeatable
		n := 1 + rnd.Intn(25)
		edges := make([][2]int, rnd.Intn(n*4))
		for i := range edges {
			edges[i] = [2]int{rnd.Intn(n), rnd.Intn(n)}
		}

		var options []gograph.GraphOptionFunc
		if seed%2 == 0 {
			options = append(options, gograph.Directed())
		}
		g := coreTestGraph(edges, options...)
		g.AddVertexByLabel(n)

		numbers := CoreNumbers(g)
		for k := range n + 1 {
			core, err := KCore(g, k)
			if err != nil {
				t.Fatal(err)
			}
			got := vertexLabels(core)

			filtered := make([]int, 0)
			for _, v := range g.GetAllVertices() {
				if numbers[v.Label()] >= k {
					filtered = append(filtered, v.Label())
				}
			}
			if !reflect.DeepEqual(got, filtered) {
				t.Fatalf("seed %d: KCore(%d) = %v, but CoreNumbers gives %v", seed, k, got, filtered)
			}
			if want := peel(g, k); !reflect.DeepEqual(got, want) {
				t.Fatalf("seed %d: KCore(%d) = %v, want %v", seed, k, got, want)
			}
		}
	}
}
