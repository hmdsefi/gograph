package partition

import (
	"math/rand/v2"
	"testing"

	"github.com/hmdsefi/gograph"
)

// benchGroups has groups of size vertices each. Every vertex gets inside edges
// to its own group, and one edge to any vertex.
func benchGroups(groups, size, inside int, options ...gograph.GraphOptionFunc) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(4, 4)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](options...)
	v := make([]*gograph.Vertex[int], groups*size)
	for i := range v {
		v[i] = g.AddVertexByLabel(i)
	}
	for i := range v {
		for range inside {
			_, _ = g.AddEdge(v[i], v[i/size*size+rng.IntN(size)], gograph.WithEdgeWeight(1+rng.Float64()))
		}
		_, _ = g.AddEdge(v[i], v[rng.IntN(len(v))], gograph.WithEdgeWeight(1+rng.Float64()))
	}
	return g
}

func BenchmarkLouvain(b *testing.B) {
	for _, c := range []struct {
		name string
		g    gograph.Graph[int]
	}{
		{"groups/V=10000,E=50000", benchGroups(100, 100, 4)},
		{"groups/V=100000,E=500000", benchGroups(1000, 100, 4)},
		{"weighted/V=100000,E=500000", benchGroups(1000, 100, 4, gograph.Weighted())},
		{"directed/V=100000,E=500000", benchGroups(1000, 100, 4, gograph.Directed())},
		{"hubs/V=100000,E=500000", benchHubs(100_000, 5)},
		{"uniform/V=100000,E=500000", benchUniform(100_000, 500_000, false)},
	} {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := Louvain(c.g); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
