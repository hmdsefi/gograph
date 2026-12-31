package centrality

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

func benchVertices[T comparable](n int, label func(int) T, options ...gograph.GraphOptionFunc) (gograph.Graph[T], []*gograph.Vertex[T]) {
	g := gograph.New[T](options...)
	v := make([]*gograph.Vertex[T], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(label(i))
	}
	return g, v
}

// benchUniform has m edges between random pairs, with weights from 1 to 100.
// With sources above 0, only the first sources vertices have outgoing edges.
func benchUniform[T comparable](n, m, sources int, label func(int) T, options ...gograph.GraphOptionFunc) gograph.Graph[T] {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g, v := benchVertices(n, label, options...)
	if sources == 0 {
		sources = n
	}
	for range m {
		_, _ = g.AddEdge(v[rng.IntN(sources)], v[rng.IntN(n)], gograph.WithEdgeWeight(float64(1+rng.IntN(100))))
	}
	return g
}

// benchHubs gives each new vertex d edges to earlier ones, picked by how many
// edges already point at them, so a few vertices collect most of the links.
func benchHubs(n, d int) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(2, 2)) //nolint:gosec // seeded so runs are comparable
	g, v := benchVertices(n, func(i int) int { return i }, gograph.Directed())
	ends := make([]int, 0, n*d)
	for i := 1; i < n; i++ {
		for range d {
			j := rng.IntN(i)
			if len(ends) > 0 && rng.IntN(2) == 0 {
				j = ends[rng.IntN(len(ends))]
			}
			if _, err := g.AddEdge(v[i], v[j]); err == nil {
				ends = append(ends, j)
			}
		}
	}
	return g
}

func BenchmarkPageRank(b *testing.B) {
	number := func(i int) int { return i }
	directed := benchUniform(100_000, 500_000, 0, number, gograph.Directed())
	weighted := benchUniform(100_000, 500_000, 0, number, gograph.Directed(), gograph.Weighted())
	strict := []Option{WithTolerance(1e-10)}

	cases := []struct {
		name string
		g    gograph.Graph[int]
		opts []Option
	}{
		{"directed/V=10000,E=50000", benchUniform(10_000, 50_000, 0, number, gograph.Directed()), nil},
		{"directed/V=100000,E=500000", directed, nil},
		{"directed/tolerance=1e-10/V=100000,E=500000", directed, strict},
		{"weighted/V=100000,E=500000", weighted, nil},
		{"weighted/tolerance=1e-10/V=100000,E=500000", weighted, strict},
		{"undirected/V=100000,E=500000", benchUniform(100_000, 500_000, 0, number), nil},
		{"undirected-weighted/V=100000,E=500000", benchUniform(100_000, 500_000, 0, number, gograph.Weighted()), nil},
		{"hubs/V=100000,E=500000", benchHubs(100_000, 5), nil},
		// Nine vertices in ten have no outgoing edge.
		{"dangling/V=100000,E=500000", benchUniform(100_000, 500_000, 10_000, number, gograph.Directed()), nil},
		{"dense/V=2000", benchUniform(2_000, 1_000_000, 0, number, gograph.Directed()), nil},
		{"dense-weighted/V=2000", benchUniform(2_000, 1_000_000, 0, number, gograph.Directed(), gograph.Weighted()), nil},
	}
	for _, c := range cases {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := PageRank(c.g, c.opts...); err != nil {
					b.Fatal(err)
				}
			}
		})
	}

	text := benchUniform(100_000, 500_000, 0, func(i int) string { return "page-" + strconv.Itoa(i) },
		gograph.Directed(), gograph.Weighted())
	b.Run("strings-weighted/V=100000,E=500000", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			if _, err := PageRank(text); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkPersonalizedPageRank(b *testing.B) {
	g := benchUniform(100_000, 500_000, 0, func(i int) int { return i }, gograph.Directed())
	text := benchUniform(100_000, 500_000, 0, func(i int) string { return "page-" + strconv.Itoa(i) }, gograph.Directed())
	for _, n := range []int{1, 1000} {
		sources := make([]int, n)
		names := make([]string, n)
		for i := range sources {
			sources[i] = i * 97
			names[i] = "page-" + strconv.Itoa(i*97)
		}
		b.Run("directed/V=100000,E=500000/sources="+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := PersonalizedPageRank(g, sources); err != nil {
					b.Fatal(err)
				}
			}
		})
		b.Run("strings/V=100000,E=500000/sources="+strconv.Itoa(n), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := PersonalizedPageRank(text, names); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
