package partition_test

import (
	"fmt"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/partition"
)

// friends returns four people who all know each other, and a fifth who knows
// only one of them.
func friends() gograph.Graph[string] {
	g := gograph.New[string]()
	for _, pair := range [][2]string{
		{"ana", "ben"}, {"ana", "cleo"}, {"ana", "dan"},
		{"ben", "cleo"}, {"ben", "dan"}, {"cleo", "dan"},
		{"dan", "eve"},
	} {
		_, _ = g.AddEdge(gograph.NewVertex(pair[0]), gograph.NewVertex(pair[1]))
	}

	return g
}

func ExampleLouvain() {
	// Two groups of three who all know each other, and one friendship between
	// the groups.
	g := gograph.New[string]()
	for _, pair := range [][2]string{
		{"ana", "ben"}, {"ben", "cleo"}, {"cleo", "ana"},
		{"dan", "eve"}, {"eve", "finn"}, {"finn", "dan"},
		{"cleo", "dan"},
	} {
		_, _ = g.AddEdge(gograph.NewVertex(pair[0]), gograph.NewVertex(pair[1]))
	}

	communities, err := partition.Louvain(g)
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, community := range communities {
		var names []string
		for _, v := range community {
			names = append(names, v.Label())
		}
		fmt.Println(names)
	}
	// Output:
	// [ana ben cleo]
	// [dan eve finn]
}

func ExampleCoreNumbers() {
	numbers := partition.CoreNumbers(friends())
	fmt.Println(numbers["dan"], numbers["eve"])
	// Output: 3 1
}

func ExampleKCore() {
	core, err := partition.KCore(friends(), 3)
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, v := range core {
		fmt.Println(v.Label())
	}
	// Output:
	// ana
	// ben
	// cleo
	// dan
}
