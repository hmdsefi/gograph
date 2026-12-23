package flow_test

import (
	"fmt"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/flow"
)

func ExampleMaxFlow() {
	// Pipes from a reservoir to a city, with their capacity in liters per second.
	g := gograph.New[string](gograph.Directed(), gograph.Weighted())
	pipes := []struct {
		from, to string
		capacity float64
	}{
		{"reservoir", "pump A", 10},
		{"reservoir", "pump B", 5},
		{"pump A", "pump B", 15},
		{"pump A", "city", 4},
		{"pump B", "city", 10},
	}
	for _, p := range pipes {
		_, _ = g.AddEdge(gograph.NewVertex(p.from), gograph.NewVertex(p.to), gograph.WithEdgeWeight(p.capacity))
	}

	r, err := flow.MaxFlow(g, "reservoir", "city", nil)
	if err != nil {
		fmt.Println(err)
		return
	}

	fmt.Println("liters per second:", r.Value())
	for _, e := range r.MinCut() {
		fmt.Printf("bottleneck: %s -> %s\n", e.Source().Label(), e.Destination().Label())
	}

	// Output:
	// liters per second: 14
	// bottleneck: pump A -> city
	// bottleneck: pump B -> city
}
