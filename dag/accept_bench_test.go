package dag

import (
	"math/rand/v2"
	"testing"

	"github.com/hmdsefi/gograph"
)

// benchDAG returns n vertices, each after the first with up to parents edges
// from earlier ones. A positive window limits parents to recent vertices.
func benchDAG(n, parents, window int) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int](gograph.Directed())
	v := make([]*gograph.Vertex[int], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(i)
	}
	for i := 1; i < n; i++ {
		low := 0
		if window > 0 {
			low = max(0, i-window)
		}
		for range parents {
			_, _ = g.AddEdge(v[low+rng.IntN(i-low)], v[i])
		}
	}
	return g
}

func benchAccept(b *testing.B, g gograph.Graph[int], beta, rounds int, query func(v *gograph.Vertex[int], call int) bool) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		call := 0
		if _, err := Accept(g, func(v *gograph.Vertex[int], _ int) bool { call++; return query(v, call) }, 20, beta, rounds); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkAccept(b *testing.B) {
	recent := benchDAG(100_000, 5, 100)
	uniform := benchDAG(100_000, 5, 0)
	small := benchDAG(10_000, 5, 100)
	first := recent.GetAllVertices()[0]
	always := func(*gograph.Vertex[int], int) bool { return true }
	mostly := func(_ *gograph.Vertex[int], call int) bool { return uint32(call)*2654435761>>16%10 != 0 } //nolint:gosec // wraps on purpose

	b.Run("recent/V=10000/all-succeed", func(b *testing.B) { benchAccept(b, small, 5, 20, always) })
	b.Run("recent/V=100000/all-succeed", func(b *testing.B) { benchAccept(b, recent, 5, 20, always) })
	b.Run("recent/V=100000/one-in-ten-fails", func(b *testing.B) { benchAccept(b, recent, 5, 30, mostly) })
	b.Run("uniform/V=100000/one-in-ten-fails", func(b *testing.B) { benchAccept(b, uniform, 5, 30, mostly) })
	b.Run("recent/V=100000/root-never-succeeds", func(b *testing.B) {
		benchAccept(b, recent, 5, 30, func(v *gograph.Vertex[int], _ int) bool { return v != first })
	})
}
