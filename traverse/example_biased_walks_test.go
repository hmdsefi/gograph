package traverse_test

import (
	"fmt"
	"math/rand/v2"
	"strings"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/traverse"
)

func ExampleBiasedWalks() {
	g := gograph.New[string]()
	a := g.AddVertexByLabel("A")
	b := g.AddVertexByLabel("B")
	c := g.AddVertexByLabel("C")
	d := g.AddVertexByLabel("D")
	_, _ = g.AddEdge(a, b)
	_, _ = g.AddEdge(b, c)
	_, _ = g.AddEdge(c, d)

	// A large p makes a step back unlikely, so the walks move along the path.
	walks, err := traverse.BiasedWalks(g,
		traverse.WithSources("A", "D"),
		traverse.WithWalks(2),
		traverse.WithWalkLength(4),
		traverse.WithReturn(1e9),
		traverse.WithRand(rand.New(rand.NewPCG(1, 2))), //nolint:gosec // seeded so the output is the same
	)
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, walk := range walks {
		labels := make([]string, 0, len(walk))
		for _, v := range walk {
			labels = append(labels, v.Label())
		}
		fmt.Println(strings.Join(labels, " "))
	}
	// Output:
	// A B C D
	// D C B A
}
