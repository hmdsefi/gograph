package gograph

// Hooks holds optional callbacks for changes made through an observed graph.
// A nil callback is ignored. Callbacks run synchronously after the change is
// applied and must not modify the observed graph. A hook panic propagates, with
// the change applied. A bulk call applies all its changes before callbacks run;
// the wrapper adds no locking. Direct changes to the wrapped graph bypass it.
type Hooks[T comparable] struct {
	VertexAdded   func(v *Vertex[T]) // the stored vertex, after it is added
	VertexRemoved func(v *Vertex[T]) // the removed vertex, after its incident edges
	EdgeAdded     func(e *Edge[T])   // the new edge, after it is added
	EdgeRemoved   func(e *Edge[T])   // the removed edge, after it is removed
}

// Observe returns a graph that forwards every call to g and calls the matching
// hook after each successful change. A zero Hooks adds no callbacks; a nil g
// panics. Read methods and graph type methods are promoted from g.
//
// AddEdge reports missing endpoints first, in from then to order, then the edge.
// AddVertex and AddVertexByLabel report only a new vertex. A failed AddEdge
// reports nothing, although g may have added a missing endpoint before failing.
//
// RemoveEdges reports existing edges once each, in argument order, and an
// undirected edge once. RemoveVertices reports each removed vertex in argument
// order after its incident edges in EdgesOf order, once each. Nil or missing
// items are ignored; both methods apply all changes before running hooks.
//
// Hooks must not modify the graph through the returned graph; doing so panics.
// Direct changes to g, or through another wrapper, bypass these hooks. The
// wrapper does not lock; do not modify the graph concurrently.
func Observe[T comparable](g Graph[T], hooks Hooks[T]) Graph[T] {
	if g == nil {
		panic("gograph: Observe requires a non-nil graph")
	}

	return &observedGraph[T]{Graph: g, hooks: hooks}
}

type observedGraph[T comparable] struct {
	Graph[T]
	hooks  Hooks[T]
	inHook bool
}

func notify[T comparable, A any](g *observedGraph[T], hook func(A), arg A) {
	if hook == nil {
		return
	}

	g.inHook = true
	defer func() { g.inHook = false }()
	hook(arg)
}

func (g *observedGraph[T]) checkMutation() {
	if g.inHook {
		panic("gograph: graph hooks must not modify the graph")
	}
}

func markEdge[T comparable](seen map[[2]T]struct{}, edge *Edge[T], directed bool) bool {
	key := [2]T{edge.Source().Label(), edge.Destination().Label()}
	if _, ok := seen[key]; ok {
		return false
	}
	seen[key] = struct{}{}
	if !directed {
		seen[[2]T{key[1], key[0]}] = struct{}{}
	}
	return true
}

func (g *observedGraph[T]) AddEdge(from, to *Vertex[T], options ...EdgeOptionFunc) (*Edge[T], error) {
	g.checkMutation()

	fromAdded := from != nil && g.Graph.GetVertexByID(from.Label()) == nil
	toAdded := to != nil && g.Graph.GetVertexByID(to.Label()) == nil
	if from != nil && to != nil && from.Label() == to.Label() {
		toAdded = false
	}

	edge, err := g.Graph.AddEdge(from, to, options...)
	if err != nil {
		return edge, err
	}

	if fromAdded {
		if v := g.Graph.GetVertexByID(from.Label()); v != nil {
			notify(g, g.hooks.VertexAdded, v)
		}
	}
	if toAdded {
		if v := g.Graph.GetVertexByID(to.Label()); v != nil {
			notify(g, g.hooks.VertexAdded, v)
		}
	}
	if edge != nil {
		notify(g, g.hooks.EdgeAdded, edge)
	}

	return edge, nil
}

func (g *observedGraph[T]) RemoveEdges(edges ...*Edge[T]) {
	g.checkMutation()

	removed := make([]*Edge[T], 0, len(edges))
	seen := make(map[[2]T]struct{}, len(edges)*2)
	directed := g.Graph.IsDirected()
	for _, edge := range edges {
		if edge == nil {
			continue
		}
		actual := g.Graph.GetEdge(edge.Source(), edge.Destination())
		if actual != nil && markEdge(seen, actual, directed) {
			removed = append(removed, actual)
		}
	}

	g.Graph.RemoveEdges(edges...)
	for _, edge := range removed {
		notify(g, g.hooks.EdgeRemoved, edge)
	}
}

func (g *observedGraph[T]) AddVertexByLabel(label T, options ...VertexOptionFunc) *Vertex[T] {
	g.checkMutation()

	existed := g.Graph.GetVertexByID(label) != nil
	v := g.Graph.AddVertexByLabel(label, options...)
	if v != nil && !existed {
		notify(g, g.hooks.VertexAdded, v)
	}

	return v
}

func (g *observedGraph[T]) AddVertex(v *Vertex[T]) {
	g.checkMutation()

	existed := v != nil && g.Graph.GetVertexByID(v.Label()) != nil
	g.Graph.AddVertex(v)
	if v != nil && !existed {
		if added := g.Graph.GetVertexByID(v.Label()); added != nil {
			notify(g, g.hooks.VertexAdded, added)
		}
	}
}

func (g *observedGraph[T]) RemoveVertices(vertices ...*Vertex[T]) {
	g.checkMutation()

	removedVertices := make([]*Vertex[T], 0, len(vertices))
	removedEdges := make([][]*Edge[T], 0, len(vertices))
	seenVertices := make(map[T]struct{}, len(vertices))
	seenEdges := make(map[[2]T]struct{}, len(vertices))
	directed := g.Graph.IsDirected()
	for _, v := range vertices {
		if v == nil {
			continue
		}
		label := v.Label()
		if _, ok := seenVertices[label]; ok {
			continue
		}
		seenVertices[label] = struct{}{}
		actual := g.Graph.GetVertexByID(label)
		if actual == nil {
			continue
		}

		var incident []*Edge[T]
		for _, edge := range g.Graph.EdgesOf(actual) {
			if edge != nil && markEdge(seenEdges, edge, directed) {
				incident = append(incident, edge)
			}
		}
		removedVertices = append(removedVertices, actual)
		removedEdges = append(removedEdges, incident)
	}

	g.Graph.RemoveVertices(vertices...)
	for i, v := range removedVertices {
		for _, edge := range removedEdges[i] {
			notify(g, g.hooks.EdgeRemoved, edge)
		}
		notify(g, g.hooks.VertexRemoved, v)
	}
}
