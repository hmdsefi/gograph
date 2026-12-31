package traverse

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

// benchWalkUniform has n vertices and m edges between random pairs, with
// weights from 1 to 100. Without gograph.Weighted() the walks ignore them.
func benchWalkUniform[T comparable](n, m int, label func(int) T, opts ...gograph.GraphOptionFunc) gograph.Graph[T] {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[T](opts...)
	v := make([]*gograph.Vertex[T], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(label(i))
	}
	for range m {
		_, _ = g.AddEdge(v[rng.IntN(n)], v[rng.IntN(n)], gograph.WithEdgeWeight(float64(1+rng.IntN(100))))
	}
	return g
}

// benchWalkHubs joins each new vertex to d earlier ones, picked by how many
// edges they already have, so a few vertices end up with most of the edges.
func benchWalkHubs(n, d int) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(2, 2)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[int]()
	v := make([]*gograph.Vertex[int], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(i)
	}
	ends := make([]int, 0, 2*n*d)
	for i := 1; i < n; i++ {
		for range d {
			j := rng.IntN(i)
			if len(ends) > 0 && rng.IntN(2) == 0 {
				j = ends[rng.IntN(len(ends))]
			}
			if _, err := g.AddEdge(v[i], v[j]); err == nil {
				ends = append(ends, i, j)
			}
		}
	}
	return g
}

// benchWalks draws the walks with a new seeded source each time, so every
// call draws the same walks. With seeded false it leaves WithRand out.
func benchWalks[T comparable](b *testing.B, g gograph.Graph[T], seeded bool, opts ...WalkOption) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		all := opts[:len(opts):len(opts)]
		if seeded {
			all = append(all, WithRand(rand.New(rand.NewPCG(1, 2)))) //nolint:gosec // seeded so runs are comparable
		}
		if _, err := BiasedWalks(g, all...); err != nil {
			b.Fatal(err)
		}
	}
}

func BenchmarkBiasedWalks(b *testing.B) {
	number := func(i int) int { return i }
	biased := []WalkOption{WithReturn(0.5), WithInOut(2)}
	with := func(walks, length int, more ...WalkOption) []WalkOption {
		return append([]WalkOption{WithWalks(walks), WithWalkLength(length)}, more...)
	}

	small := benchWalkUniform(10_000, 50_000, number)
	b.Run("undirected/V=10000,E=50000/p=q=1", func(b *testing.B) { benchWalks(b, small, true, with(10_000, 20)...) })
	b.Run("undirected/V=10000,E=50000/biased", func(b *testing.B) { benchWalks(b, small, true, with(10_000, 20, biased...)...) })

	large := benchWalkUniform(100_000, 500_000, number)
	b.Run("undirected/V=100000,E=500000/p=q=1", func(b *testing.B) { benchWalks(b, large, true, with(100_000, 10)...) })
	b.Run("undirected/V=100000,E=500000/biased", func(b *testing.B) { benchWalks(b, large, true, with(100_000, 10, biased...)...) })
	// the walk length of the node2vec paper, from one vertex in ten
	b.Run("undirected/V=100000,E=500000/biased/length=80", func(b *testing.B) {
		benchWalks(b, large, true, with(10_000, 80, biased...)...)
	})
	// 10 walks of 10 vertices, all from one vertex
	b.Run("undirected/V=100000,E=500000/biased/one-source", func(b *testing.B) {
		benchWalks(b, large, true, append(biased[:2:2], WithSources(0))...)
	})
	// 10 walks of 10 vertices, from the first 10 vertices
	b.Run("undirected/V=100000,E=500000/biased/defaults", func(b *testing.B) { benchWalks(b, large, true, biased...) })
	// without WithRand
	b.Run("undirected/V=100000,E=500000/biased/no-WithRand", func(b *testing.B) {
		benchWalks(b, large, false, with(10_000, 10, biased...)...)
	})

	weighted := benchWalkUniform(100_000, 500_000, number, gograph.Weighted())
	b.Run("weighted/V=100000,E=500000/p=q=1", func(b *testing.B) { benchWalks(b, weighted, true, with(100_000, 10)...) })
	b.Run("weighted/V=100000,E=500000/biased", func(b *testing.B) { benchWalks(b, weighted, true, with(100_000, 10, biased...)...) })

	// 10 walks from every vertex, as node2vec draws them
	weightedSmall := benchWalkUniform(10_000, 50_000, number, gograph.Weighted())
	b.Run("weighted/V=10000,E=50000/biased/10-walks-a-vertex", func(b *testing.B) {
		benchWalks(b, weightedSmall, true, with(100_000, 10, biased...)...)
	})

	directed := benchWalkUniform(100_000, 500_000, number, gograph.Directed(), gograph.Weighted())
	b.Run("weighted-directed/V=100000,E=500000/biased", func(b *testing.B) {
		benchWalks(b, directed, true, with(100_000, 10, biased...)...)
	})

	hubs := benchWalkHubs(100_000, 5)
	b.Run("hubs/V=100000,E=500000/biased", func(b *testing.B) { benchWalks(b, hubs, true, with(10_000, 10, biased...)...) })

	dense := benchWalkUniform(2_000, 1_000_000, number, gograph.Weighted())
	b.Run("weighted-dense/V=2000/biased", func(b *testing.B) { benchWalks(b, dense, true, with(2_000, 10, biased...)...) })

	text := benchWalkUniform(100_000, 500_000, func(i int) string { return "account-" + strconv.Itoa(i) }, gograph.Weighted())
	b.Run("weighted-strings/V=100000,E=500000/biased", func(b *testing.B) {
		benchWalks(b, text, true, with(100_000, 10, biased...)...)
	})
}
