package matching_test

import (
	"fmt"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/matching"
)

func ExampleAssign() {
	// Minutes each driver needs to reach an order. Ben can't take the third.
	g := gograph.New[string](gograph.Directed(), gograph.Weighted())
	for _, e := range []struct {
		driver, order string
		minutes       float64
	}{
		{"Ada", "order 1", 4}, {"Ada", "order 2", 6}, {"Ada", "order 3", 9},
		{"Ben", "order 1", 3}, {"Ben", "order 2", 9},
		{"Cem", "order 1", 5}, {"Cem", "order 2", 8}, {"Cem", "order 3", 7},
	} {
		_, _ = g.AddEdge(gograph.NewVertex(e.driver), gograph.NewVertex(e.order), gograph.WithEdgeWeight(e.minutes))
	}

	drivers := []string{"Ada", "Ben", "Cem"}
	pairs, minutes, err := matching.Assign(g, drivers, []string{"order 1", "order 2", "order 3"})
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, driver := range drivers {
		fmt.Println(driver, "takes", pairs[driver])
	}
	fmt.Println(minutes, "minutes in total")
	// Output:
	// Ada takes order 2
	// Ben takes order 1
	// Cem takes order 3
	// 16 minutes in total
}
