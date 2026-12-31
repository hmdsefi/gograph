package matching

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

// benchSides is a graph with l left and r right vertices and no edges yet.
// The left vertices are added first.
type benchSides[T comparable] struct {
	g           gograph.Graph[T]
	left, right []T
	l, r        []*gograph.Vertex[T]
}

func newBenchSides[T comparable](l, r int, label func(int) T, options ...gograph.GraphOptionFunc) benchSides[T] {
	s := benchSides[T]{g: gograph.New[T](options...)}
	for i := range l + r {
		v := s.g.AddVertexByLabel(label(i))
		if i < l {
			s.left, s.l = append(s.left, v.Label()), append(s.l, v)
		} else {
			s.right, s.r = append(s.right, v.Label()), append(s.r, v)
		}
	}
	return s
}

func benchNumber(i int) int { return i }

// benchDense allows every pair. cost gets the numbers of the left and the
// right vertex.
func benchDense[T comparable](l, r int, label func(int) T, cost func(x, y int, rng *rand.Rand) float64) benchSides[T] {
	rng := rand.New(rand.NewPCG(194, 1)) //nolint:gosec // seeded so runs are comparable
	s := newBenchSides(l, r, label, gograph.Directed(), gograph.Weighted())
	for x, from := range s.l {
		for y, to := range s.r {
			_, _ = s.g.AddEdge(from, to, gograph.WithEdgeWeight(cost(x, y, rng)))
		}
	}
	return s
}

// benchSparse allows up to degree pairs for each left vertex, with right
// vertices picked from the first pool ones. With pool below l, at most pool
// left vertices can be matched. The costs are whole numbers up to highest,
// and with highest 0 the edges have no weight.
func benchSparse(l, r, degree, pool, highest int, options ...gograph.GraphOptionFunc) benchSides[int] {
	rng := rand.New(rand.NewPCG(194, 2)) //nolint:gosec // seeded so runs are comparable
	s := newBenchSides(l, r, benchNumber, options...)
	for _, x := range s.l {
		for range degree {
			var weight []gograph.EdgeOptionFunc
			if highest > 0 {
				weight = append(weight, gograph.WithEdgeWeight(float64(1+rng.IntN(highest))))
			}
			_, _ = s.g.AddEdge(x, s.r[rng.IntN(pool)], weight...)
		}
	}
	return s
}

func benchAssign[T comparable](b *testing.B, name string, build func() benchSides[T]) {
	b.Helper()
	b.Run(name, func(b *testing.B) {
		s := build()
		b.ReportAllocs()
		for b.Loop() {
			if _, _, err := Assign(s.g, s.left, s.right); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkAssign(b *testing.B) {
	fraction := func(_, _ int, rng *rand.Rand) float64 { return rng.Float64() }
	// minutes are whole numbers up to 30, so many matchings cost the same.
	minutes := func(_, _ int, rng *rand.Rand) float64 { return float64(1 + rng.IntN(30)) }
	// With products, the search of every round goes through all the pairs
	// made so far.
	products := func(x, y int, _ *rand.Rand) float64 { return float64((x + 1) * (y + 1)) }
	// With sums, one left vertex is the cheapest for every right vertex.
	sums := func(x, y int, _ *rand.Rand) float64 { return float64(7*x + 3*y) }
	directed := []gograph.GraphOptionFunc{gograph.Directed(), gograph.Weighted()}

	for _, n := range []int{100, 300, 1000} {
		benchAssign(b, "dense/"+strconv.Itoa(n)+"x"+strconv.Itoa(n), func() benchSides[int] {
			return benchDense(n, n, benchNumber, fraction)
		})
	}
	benchAssign(b, "dense/300x300/whole-costs", func() benchSides[int] { return benchDense(300, 300, benchNumber, minutes) })
	benchAssign(b, "dense/300x300/products", func() benchSides[int] { return benchDense(300, 300, benchNumber, products) })
	benchAssign(b, "dense/300x300/sums", func() benchSides[int] { return benchDense(300, 300, benchNumber, sums) })
	benchAssign(b, "dense/300x300/strings", func() benchSides[string] {
		return benchDense(300, 300, func(i int) string { return "driver-or-order-" + strconv.Itoa(i) }, fraction)
	})
	benchAssign(b, "dense/200x1000", func() benchSides[int] { return benchDense(200, 1000, benchNumber, fraction) })
	benchAssign(b, "dense/1000x200", func() benchSides[int] { return benchDense(1000, 200, benchNumber, fraction) })

	benchAssign(b, "sparse/1000x1000/degree=5", func() benchSides[int] { return benchSparse(1000, 1000, 5, 1000, 1000, directed...) })
	benchAssign(b, "sparse/1000x1000/degree=10", func() benchSides[int] { return benchSparse(1000, 1000, 10, 1000, 1000, directed...) })
	benchAssign(b, "sparse/10000x10000/degree=5", func() benchSides[int] { return benchSparse(10_000, 10_000, 5, 10_000, 1000, directed...) })
	benchAssign(b, "sparse/1000x1000/degree=10/undirected", func() benchSides[int] {
		return benchSparse(1000, 1000, 10, 1000, 1000, gograph.Weighted())
	})
	// Every edge costs 0, so this is the largest matching alone.
	benchAssign(b, "unweighted/2000x2000/degree=5", func() benchSides[int] {
		return benchSparse(2000, 2000, 5, 2000, 0, gograph.Directed())
	})
	// 2,000 left vertices compete for 500 right ones, so 1,500 stay unmatched.
	benchAssign(b, "unmatched/2000x2000/degree=10/pool=500", func() benchSides[int] {
		return benchSparse(2000, 2000, 10, 500, 1000, directed...)
	})
}
