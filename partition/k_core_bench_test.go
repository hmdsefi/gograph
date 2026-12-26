package partition

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

func benchInts(n int, directed bool) (gograph.Graph[int], []*gograph.Vertex[int]) {
	var options []gograph.GraphOptionFunc
	if directed {
		options = append(options, gograph.Directed())
	}
	g := gograph.New[int](options...)
	v := make([]*gograph.Vertex[int], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(i)
	}
	return g, v
}

// benchUniform has m edges between random pairs.
func benchUniform(n, m int, directed bool) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g, v := benchInts(n, directed)
	for range m {
		_, _ = g.AddEdge(v[rng.IntN(n)], v[rng.IntN(n)])
	}
	return g
}

// benchHubs joins each new vertex to d earlier ones, picked by how many edges
// they already have, so a few vertices end up with most of the edges.
func benchHubs(n, d int) gograph.Graph[int] {
	rng := rand.New(rand.NewPCG(2, 2)) //nolint:gosec // seeded so runs are comparable
	g, v := benchInts(n, false)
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

// benchStrings is benchUniform with string labels, such as account ids.
func benchStrings(n, m int) gograph.Graph[string] {
	rng := rand.New(rand.NewPCG(3, 3)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[string](gograph.Directed())
	v := make([]*gograph.Vertex[string], n)
	for i := range v {
		v[i] = g.AddVertexByLabel("account-" + strconv.Itoa(i))
	}
	for range m {
		_, _ = g.AddEdge(v[rng.IntN(n)], v[rng.IntN(n)])
	}
	return g
}

func BenchmarkCoreNumbers(b *testing.B) {
	ints := []struct {
		name string
		g    gograph.Graph[int]
	}{
		{"undirected/V=10000,E=50000", benchUniform(10_000, 50_000, false)},
		{"undirected/V=100000,E=500000", benchUniform(100_000, 500_000, false)},
		{"directed/V=100000,E=500000", benchUniform(100_000, 500_000, true)},
		{"hubs/V=100000,E=500000", benchHubs(100_000, 5)},
		{"dense/V=2000", benchUniform(2_000, 1_000_000, false)},
	}
	for _, c := range ints {
		b.Run(c.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				_ = CoreNumbers(c.g)
			}
		})
	}
	s := benchStrings(100_000, 500_000)
	b.Run("strings/V=100000,E=500000", func(b *testing.B) {
		b.ReportAllocs()
		for b.Loop() {
			_ = CoreNumbers(s)
		}
	})
}

func BenchmarkKCore(b *testing.B) {
	g := benchUniform(100_000, 500_000, false)
	for _, k := range []int{1, 5, 8} {
		b.Run("undirected/V=100000,E=500000/k="+strconv.Itoa(k), func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				if _, err := KCore(g, k); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
