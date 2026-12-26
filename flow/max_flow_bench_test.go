package flow

import (
	"math/rand/v2"
	"testing"

	"github.com/hmdsefi/gograph"
)

type benchGraph struct {
	name         string
	g            gograph.Graph[int]
	source, sink int
}

func benchVertices(g gograph.Graph[int], n int) []*gograph.Vertex[int] {
	vertices := make([]*gograph.Vertex[int], n)
	for i := range vertices {
		vertices[i] = g.AddVertexByLabel(i)
	}
	return vertices
}

func benchRandom(n, m int) (gograph.Graph[int], int, int) {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	v := benchVertices(g, n)
	for range m {
		_, _ = g.AddEdge(v[rng.IntN(n)], v[rng.IntN(n)], gograph.WithEdgeWeight(float64(1+rng.IntN(100))))
	}
	return g, 0, n / 2
}

// benchGrid is an undirected square grid, with the source joined to its left
// side and the sink to its right side. It takes many phases.
func benchGrid(side int) (gograph.Graph[int], int, int) {
	rng := rand.New(rand.NewPCG(2, 2)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Weighted())
	v := benchVertices(g, side*side+2)
	source, sink := side*side, side*side+1
	for y := range side {
		for x := range side {
			i := y*side + x
			if x+1 < side {
				_, _ = g.AddEdge(v[i], v[i+1], gograph.WithEdgeWeight(float64(1+rng.IntN(100))))
			}
			if y+1 < side {
				_, _ = g.AddEdge(v[i], v[i+side], gograph.WithEdgeWeight(float64(1+rng.IntN(100))))
			}
		}
		_, _ = g.AddEdge(v[source], v[y*side], gograph.WithEdgeWeight(1000))
		_, _ = g.AddEdge(v[y*side+side-1], v[sink], gograph.WithEdgeWeight(1000))
	}
	return g, source, sink
}

// benchMatching is a bipartite graph with n vertices a side and unit
// capacities.
func benchMatching(n, degree int) (gograph.Graph[int], int, int) {
	rng := rand.New(rand.NewPCG(3, 3)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	v := benchVertices(g, 2*n+2)
	source, sink := 2*n, 2*n+1
	for i := range n {
		_, _ = g.AddEdge(v[source], v[i], gograph.WithEdgeWeight(1))
		_, _ = g.AddEdge(v[n+i], v[sink], gograph.WithEdgeWeight(1))
		for range degree {
			_, _ = g.AddEdge(v[i], v[n+rng.IntN(n)], gograph.WithEdgeWeight(1))
		}
	}
	return g, source, sink
}

// benchSharedPath is one path that ends in as many routes to the sink as it
// has edges, so every route shares the whole path.
func benchSharedPath(n int) (gograph.Graph[int], int, int) {
	g := gograph.New[int](gograph.Directed(), gograph.Weighted())
	v := benchVertices(g, 2*n+2)
	sink := 2*n + 1
	for i := range n {
		_, _ = g.AddEdge(v[i], v[i+1], gograph.WithEdgeWeight(float64(n)))
		_, _ = g.AddEdge(v[n], v[n+1+i], gograph.WithEdgeWeight(1))
		_, _ = g.AddEdge(v[n+1+i], v[sink], gograph.WithEdgeWeight(1))
	}
	return g, 0, sink
}

func benchGraphs() []benchGraph {
	var graphs []benchGraph
	add := func(name string, g gograph.Graph[int], source, sink int) {
		graphs = append(graphs, benchGraph{name, g, source, sink})
	}

	g, s, t := benchRandom(10_000, 50_000)
	add("random/V=10000,E=50000", g, s, t)
	g, s, t = benchRandom(100_000, 500_000)
	add("random/V=100000,E=500000", g, s, t)
	g, s, t = benchGrid(100)
	add("grid/100x100", g, s, t)
	g, s, t = benchGrid(300)
	add("grid/300x300", g, s, t)
	g, s, t = benchMatching(20_000, 5)
	add("matching/n=20000", g, s, t)
	g, s, t = benchSharedPath(10_000)
	add("shared-path/n=10000", g, s, t)

	return graphs
}

func BenchmarkMaxFlow(b *testing.B) {
	for _, bg := range benchGraphs() {
		b.Run(bg.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := MaxFlow(bg.g, bg.source, bg.sink, nil); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
