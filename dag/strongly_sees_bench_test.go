package dag

import (
	"math/rand/v2"
	"strconv"
	"testing"

	"github.com/hmdsefi/gograph"
)

// benchEvents has n vertices. Every vertex after the first has up to parents
// edges to earlier ones among the last window vertices, the way a new event
// points at recent events. So a vertex reaches older vertices, and the last
// vertex reaches almost all of them.
func benchEvents[T comparable](n, parents, window int, label func(int) T) gograph.Graph[T] {
	rng := rand.New(rand.NewPCG(1, 1)) //nolint:gosec // seeded so runs are comparable
	g := gograph.New[T](gograph.Directed())
	v := make([]*gograph.Vertex[T], n)
	for i := range v {
		v[i] = g.AddVertexByLabel(label(i))
	}
	for i := 1; i < n; i++ {
		low := max(0, i-window)
		for range parents {
			_, _ = g.AddEdge(v[i], v[low+rng.IntN(i-low)])
		}
	}
	return g
}

func benchStronglySees[T comparable](
	b *testing.B,
	g gograph.Graph[T],
	from, to T,
	author func(*gograph.Vertex[T]) T,
	members int,
	want bool,
) {
	b.Helper()
	b.ReportAllocs()
	for b.Loop() {
		got, err := StronglySees(g, from, to, author, members)
		if err != nil {
			b.Fatal(err)
		}
		if got != want {
			b.Fatalf("got %v, want %v", got, want)
		}
	}
}

func BenchmarkStronglySees(b *testing.B) {
	number := func(i int) int { return i }
	// by gives vertex i the author i%authors, so authors take turns.
	by := func(authors int) func(*gograph.Vertex[int]) int {
		return func(v *gograph.Vertex[int]) int { return v.Label() % authors }
	}

	for _, n := range []int{10_000, 100_000} {
		g := benchEvents(n, 5, 100, number)
		tip := n - 1
		size := "V=" + strconv.Itoa(n)

		// The quorum is there: 10 authors, 7 needed.
		b.Run(size+"/to=near/quorum", func(b *testing.B) { benchStronglySees(b, g, tip, tip-200, by(10), 10, true) })
		b.Run(size+"/to=middle/quorum", func(b *testing.B) { benchStronglySees(b, g, tip, n/2, by(10), 10, true) })
		b.Run(size+"/to=root/quorum", func(b *testing.B) { benchStronglySees(b, g, tip, 0, by(10), 10, true) })
		// Many members: 1,000 authors, 667 needed.
		b.Run(size+"/to=middle/quorum-of-1000", func(b *testing.B) {
			benchStronglySees(b, g, tip, n/2, by(1000), 1000, true)
		})
		// to is too close for a quorum: few vertices lie between the two.
		b.Run(size+"/to=near/no-quorum", func(b *testing.B) { benchStronglySees(b, g, tip, tip-3, by(10), 10, false) })
		// The vertices have 6 authors between them, and 7 are needed.
		b.Run(size+"/to=root/no-quorum", func(b *testing.B) { benchStronglySees(b, g, tip, 0, by(6), 10, false) })
		// to is newer than from, so from doesn't reach it.
		b.Run(size+"/to=unreachable", func(b *testing.B) { benchStronglySees(b, g, n/2, tip, by(10), 10, false) })
		b.Run(size+"/from=to", func(b *testing.B) { benchStronglySees(b, g, tip, tip, by(10), 10, false) })
	}

	const n = 100_000
	name := func(i int) string { return "event-" + strconv.Itoa(i) }
	text := benchEvents(n, 5, 100, name)
	authorOf := make(map[string]string, n)
	for i := range n {
		authorOf[name(i)] = "member-" + strconv.Itoa(i%10)
	}
	author := func(v *gograph.Vertex[string]) string { return authorOf[v.Label()] }
	b.Run("strings/V=100000/to=near/quorum", func(b *testing.B) {
		benchStronglySees(b, text, name(n-1), name(n-201), author, 10, true)
	})
	b.Run("strings/V=100000/to=root/quorum", func(b *testing.B) {
		benchStronglySees(b, text, name(n-1), name(0), author, 10, true)
	})
	b.Run("strings/V=100000/to=near/no-quorum", func(b *testing.B) {
		benchStronglySees(b, text, name(n-1), name(n-4), author, 10, false)
	})
}
