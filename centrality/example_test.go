package centrality_test

import (
	"fmt"

	"github.com/hmdsefi/gograph"
	"github.com/hmdsefi/gograph/centrality"
)

func ExamplePageRank() {
	// Papers and the papers they cite.
	g := gograph.New[string](gograph.Directed())
	survey := g.AddVertexByLabel("survey")
	method := g.AddVertexByLabel("method")
	dataset := g.AddVertexByLabel("dataset")
	_, _ = g.AddEdge(survey, method)
	_, _ = g.AddEdge(survey, dataset)
	_, _ = g.AddEdge(method, dataset)

	scores, err := centrality.PageRank(g)
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, v := range g.GetAllVertices() {
		fmt.Printf("%s %.2f\n", v.Label(), scores[v.Label()])
	}
	// Output:
	// survey 0.20
	// method 0.28
	// dataset 0.52
}

func ExamplePersonalizedPageRank() {
	// Two groups of friends who share one friend, Dan.
	g := gograph.New[string]()
	for _, pair := range [][2]string{
		{"Ann", "Bea"}, {"Bea", "Cem"}, {"Cem", "Ann"}, {"Cem", "Dan"},
		{"Dan", "Eli"}, {"Eli", "Fay"}, {"Fay", "Gus"}, {"Gus", "Eli"},
	} {
		_, _ = g.AddEdge(gograph.NewVertex(pair[0]), gograph.NewVertex(pair[1]))
	}

	scores, err := centrality.PersonalizedPageRank(g, []string{"Ann"})
	if err != nil {
		fmt.Println(err)
		return
	}

	for _, name := range []string{"Bea", "Dan", "Gus"} {
		fmt.Printf("%s %.2f\n", name, scores[name])
	}
	// Output:
	// Bea 0.21
	// Dan 0.09
	// Gus 0.03
}
