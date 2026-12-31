# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [Unreleased]

### Added

- New `flow` package. `flow.MaxFlow` returns the largest flow from a source to
  a sink and a minimum cut whose capacities add up to it, with Dinic's
  algorithm in O(V²E) time. Capacities come from a function, or from the edge
  weights when it's nil. An undirected edge carries flow either way and its
  two stored copies share one capacity. A negative capacity returns
  `flow.ErrNegativeCapacity`, and a NaN or infinite one
  `flow.ErrInvalidCapacity`. ([#193])
- New `matching` package. `matching.Assign` pairs the vertices of two sides: as
  many pairs as the edges allow, at the lowest total cost, in
  O(min(l, r)·(r + m·log(l+r))) time for sides of l and r vertices and m allowed
  pairs. Costs are the edge weights and can be negative. A label given twice
  returns `matching.ErrInvalidSides`, and a NaN or infinite cost
  `matching.ErrInvalidCost`. ([#194])

## [0.12.0] - 2026-12-09

### Added

- `path.Tour` returns an order of stops and the cost of visiting them in that
  order and returning to the first, with the cheapest path between each pair
  through the rest of the graph, so a road network works as it is. The tour is
  approximate: nearest neighbor, then 2-opt, with a reversed run costed in its
  new direction on a directed graph. One Dijkstra search per stop gives the
  costs, O(m·(V+E) log V) for m stops, and prefix sums check each 2-opt run in
  O(1), so a pass takes O(m² + a·m) for the a runs it tries to reverse. On a
  100 by 100 grid, 100 stops take 66 ms and 3.5 MB, where a `DijkstraPaths`
  search per stop and 2-opt that adds up the whole tour for each move take
  237 ms and 198 MB. The new `path.ErrInvalidStops` reports a stop given
  twice. ([#196], [#317])
- `dag.OrderByAncestorScore` ranks the vertices of a DAG by the ratio of two
  sums over each vertex and its ancestors, highest first, the way a
  transaction pool ranks by the fee rate of a transaction and everything it
  needs. Each ancestor counts once, however many paths lead from it. The sums
  are found 64 vertices at a time with bit masks and tables of subset sums,
  for O(⌈V/64⌉·(V+E) + V log V) time and O(V+E) extra space. On a DAG of
  10,000 vertices and 50,000 edges it takes 12 ms, where a search back from
  each vertex takes 48 ms. The new `dag.ErrZeroDenominator` reports a set
  whose denominators sum to 0. ([#203], [#316])
- `util.TopK` returns up to k items of a list, the best first by a caller's
  comparison, with ties in their original order. It keeps the k best in a
  heap, so time is O(n log k) and extra space is O(k), and the list is left as
  it was. On a million integers, the top 10 take 0.86 ms and 160 B, where a
  stable sort of a copy takes 150 ms and 8 MB. `util.ErrInvalidK` reports a k
  below 0, and `util.ErrNilBetter` a nil comparison. ([#202], [#315])
- `path.IDAStar` returns the cheapest path from one vertex to another and its
  cost, with the cost and heuristic contract of `path.AStar`. It repeats a
  depth-first search with a rising limit on the estimated total and keeps only
  the current path, so extra space is O(L·d) for a search path of up to L
  vertices with at most d neighbors each: it grows with how deep the search
  goes, not with how many vertices it reaches. It repeats work, and `AStar` is
  faster when its frontier fits in memory. On a tree of 87,381 vertices,
  finding the cheapest leaf takes 3.5 ms and 2.4 KB, where `AStar` takes 6.7 ms
  and 6.7 MB. On a 7 by 7 grid with no heuristic it takes 4.8 ms, where `AStar`
  takes 0.008 ms. ([#201], [#313])
- `path.AllSimplePaths` returns every path from one vertex to another that
  doesn't repeat a vertex, in depth-first order, and `path.AllSimplePathsSeq`
  yields them lazily. `WithMaxLength` limits the number of edges and
  `WithLimit` the number of paths, and a value below 1 returns
  `path.ErrInvalidLimit`. A vertex that can't reach the goal around the
  current path is blocked, as in Johnson's algorithm, so time is
  O((V+E)·(N+1)) for N paths, or O(L²·(V+E)·(N+1)) with a maximum length L,
  and extra space is O(V+E). On a 10 by 10 grid, the 621,452 paths of at most
  20 edges between opposite corners take 0.14 s, where a depth-first search
  that skips only the vertices that can't reach the goal takes 2.2 s.
  ([#119], [#312])
- `path.Cycles` returns the elementary cycles of a directed graph, up to a
  limit, with Johnson's algorithm. Each cycle starts at its earliest vertex in
  `GetAllVertices` order, and the same graph and limit give the same cycles in
  the same order. Time is O((V+E)·(c+1)) for the c cycles returned, and extra
  space is O(V+E). The strongly connected components are found once, and only
  the component of the last start is split again. On a random graph of 1,000
  vertices and 3,000 edges, the first cycle takes 0.07 ms and 10,000 cycles
  take 9.6 ms, where a depth-first search without Johnson's blocking found no
  cycle in 3 minutes. A chain of 16,000 vertices with a self-loop each takes
  1.2 ms, where finding the components again from each start takes 1.1 s. The
  new `path.ErrInvalidLimit` reports a limit below 1. ([#195], [#311])
- New `tree` package. `tree.Kruskal` and `tree.Prim` return a minimum
  spanning forest of an undirected graph: the edges of a minimum spanning tree
  of each connected component, and their total weight. Each undirected edge
  counts once, and both functions return the same edges in the same order,
  with ties broken by vertex order. `Kruskal` takes O(V + E log E) time and
  O(V+E) extra space. `Prim` keeps the vertices outside the tree in an indexed
  d-ary heap with d = max(2, E/V), for O(E log_d V + V log V) time and O(V)
  extra space. On a complete graph of 1,000 vertices, `Prim` takes 42 ms and
  0.11 MB, where a heap with an entry for each edge takes 557 ms and 136 MB.
  ([#112], [#310])
- New `unionfind` package. `unionfind.Sets` merges labels into disjoint groups
  as pairs arrive, with `Add`, `Union`, `Find`, `Connected` and `Groups`, using
  union by rank and path compression. Groups and their members come back in
  the order the labels were first added. A label that isn't equal to itself,
  such as a float NaN, is never stored, since a map can't find it again: `Add`
  ignores it, `Union` adds only the other label, and `Find` and `Connected`
  report it as never added.
  ([#204], [#255], [#314])

### Changed

- `.agents/skills/gograph/SKILL.md` has a row for each function added for
  v0.12.0: `tree.Kruskal`, `tree.Prim`, `util.TopK`, `dag.OrderByAncestorScore`,
  and in `path`, `Cycles`, `AllSimplePaths`, `AllSimplePathsSeq`, `IDAStar` and
  `Tour`. The `unionfind.New` row says that a label not equal to itself is
  never stored. ([#223], [#318])

## [0.11.0] - 2026-11-17

### Added

- `path.DijkstraPaths`, `path.BellmanFordPaths` and `path.BFSPaths` return a
  `path.ShortestPaths` with the shortest path from one vertex to each vertex it
  reaches. `Distance` and `PathTo` report `false` for a vertex out of reach,
  where `Dijkstra` gives `math.MaxFloat64` and `BellmanFord` `+Inf`.
  `DijkstraPaths` and `BFSPaths` read only what the start reaches and use O(V)
  extra space for it. On a graph of 10,000 vertices and 50,000 edges,
  `DijkstraPaths` takes 3.9 ms and 2.4 MB where `Dijkstra` takes 4.7 ms and
  2.7 MB, and 0.008 ms where the start reaches 100 of the vertices.
  `BellmanFordPaths` gives the distances and errors of `BellmanFord`, and its
  paths never loop when rounding makes a zero cycle look negative.
  ([#110], [#306])
- `path.KShortest` returns up to k cheapest simple paths from one vertex to
  another, cheapest first. It's Yen's algorithm with Lawler's change, and each
  branch search is A* guided by the exact cost to the goal, found once. It keeps
  at most k-1 candidate paths and skips a branch that can't beat the worst of
  them, so extra space is O(V+E+k·V). On a 100 by 100 grid, 100 paths take
  8 ms and 5 MB, where Dijkstra branch searches take 613 ms and an unbounded
  candidate list 8.4 MB. ([#189], [#304])
- `path.Beam` returns a path from one vertex to another, keeping at most
  `width` partial paths at each step, ranked by a caller-supplied score. A small
  width can miss the cheapest path. Extra space is O(L·width) for a path of L
  edges: the kept paths share their common starts, and a step never holds more
  than `width` candidates. On a graph of 30 layers of 300 vertices, width 100
  takes 48 ms and 0.19 MB, where sorting every candidate takes 121 ms and
  80 MB. The new `path.ErrInvalidWidth` reports a width below 1. ([#200], [#305])
- `path.AStar` returns the cheapest path from one vertex to another and its
  cost, stopping at the goal. The caller supplies the edge cost and a heuristic
  for the remaining cost. Extra space is O(V). A heuristic that isn't consistent
  still gives the cheapest path, in O(V²) expansions where plain A* can take
  exponentially many. On a 300 by 300 grid, a Manhattan-distance heuristic takes
  0.19 ms and 165 KB, where no heuristic takes 34 ms and 10.5 MB. ([#185], [#303])
- `path.Bidirectional` returns the cheapest path from one vertex to another
  and its cost, searching forward from the start and backward from the goal
  until they meet. A caller-supplied cost replaces the edge weight, and the
  new `path.ErrUnreachable` reports a goal the start can't reach. ([#199], [#302])
- `path.NegativeCycle` returns one cycle whose edge weights sum to less than
  zero, searching the whole graph. ([#186], [#300])
- `connectivity.Bridges` and `connectivity.ArticulationPoints` find the edges
  and vertices whose removal splits an undirected graph into more pieces, in
  O(V+E). `gograph.UndirectedCuts` returns both from one search. A directed
  graph returns the new `gograph.ErrNotUndirected`. ([#113], [#235])

### Changed

- `.agents/skills/gograph/SKILL.md` has a row for each function added for
  v0.11.0 that had none: `UndirectedCuts`, and in `path`, `DijkstraPaths`,
  `BFSPaths`, `BellmanFordPaths`, `NegativeCycle`, `AStar`, `Bidirectional`,
  `KShortest` and `Beam`. The rows of `path.Dijkstra`, `path.BellmanFord`,
  `path.DijkstraMultiSource` and `traverse.BFSWithDepth` point to them.
  ([#222], [#307])

## [0.10.0] - 2026-11-01

### Added

- `Vertex.AllNeighbors` returns an iterator over the neighbors of a vertex.
  For a vertex of a graph, it yields the graph's own vertices without copying
  them. ([#107], [#287])
- `traverse.BFS`, `BFSWithDepth`, `DFS`, `ClosestFirst` and `Topological`
  return traversals as sequences for a `range` loop, in the order of the
  matching iterators. `BFSWithDepth` gives each vertex with its number of
  edges from the start, and `ClosestFirst` with its distance. ([#115], [#289])
- `Vertices` and `Edges` range over all the vertices and edges of a graph. For
  a graph from `New` they allocate nothing: ranging over the edges of a graph
  with 10,000 vertices and 50,000 edges takes 0.44 ms, where `AllEdges` takes
  0.93 ms and 2 MiB. ([#115], [#289])
- `traverse.DFSEvents` and `DFSEventsAll` give the steps of a depth-first
  search as a sequence: each vertex when the search discovers and finishes
  it, and each edge as a tree, back, forward or cross edge, with its depth.
  They keep their own stack, so a path of 100,000 vertices is safe to search,
  and a `range` loop can stop at any event. ([#132], [#295])
- `connectivity.FindCycle` returns the vertices of one cycle in order, such
  as an import cycle to show in an error. It reports a cycle exactly when
  `HasCycle` does, in O(V+E) time. ([#132], [#295])
- The `gographtest` package helps test code that uses gograph.
  `IsTopologicalOrder` accepts any valid topological order of a graph, and
  `SameGroups` compares groups of vertices, such as components or cliques, in
  any order. `Path`, `Cycle`, `Complete`, `Grid`, `Random` and `RandomDAG`
  build graphs with the labels 0 to n-1. `Random` and `RandomDAG` take a
  seeded `*rand.Rand` and run in O(n + m) expected time for m edges: a random
  directed graph with 10,000 vertices takes 9 ms, where a draw for each pair
  takes 362 ms. ([#126], [#296])
- `Diff` returns the vertices, edges, weights and edge labels that changed
  between two graphs, and whether they became weighted or acyclic. It matches
  vertices by label, so the graphs can be built in any order.
  `GraphDiff.String` prints one change per line, the diff encodes as JSON,
  and `Apply` makes the same changes to a copy of a graph.
  `WithWeightTolerance` treats close weights as equal. On a graph with 10,000
  vertices and 50,000 edges, `Diff` takes 3.2 ms and allocates only the diff
  it returns. ([#125], [#298])
- `gographtest.Equal` fails a test unless two graphs have the same vertices,
  edges, weights, edge labels and properties, and lists what differs, one
  change per line. ([#126], [#298])

### Changed

- Each vertex of a graph from `New` keeps the edges that end at it.
  `InDegree` reads that list in O(1), `EdgesOf` takes O(d log d) time for a
  vertex with d edges, and `RemoveVertices` visits only the neighbors of each
  removed vertex. On a graph with 2,000 vertices and 10,000 edges, calling
  `EdgesOf` on every vertex takes 0.3 ms instead of 54 ms, and removing every
  vertex takes 0.7 ms instead of 37 ms. ([#107], [#287])
- On a graph created with `Acyclic`, `AddEdge` keeps a topological order of
  the vertices to check each new edge. An edge that agrees with the order, an
  edge from a vertex with no incoming edges, and an edge to a vertex with no
  outgoing edges go in at once. Any other edge searches around its
  endpoints, in at most O(R log R) time for the R vertices and edges reachable
  from its destination. Building a chain of 4,000 edges takes 1.1 ms instead
  of 618 ms, and a random DAG with 2,000 vertices and 10,000 edges 1.8 ms
  instead of 2.2 s. ([#107], [#124], [#287], [#288])
- The traversal iterators, `Dijkstra`, the strongly connected component
  functions, the dag helpers and the encoders read the stored neighbors
  through `AllNeighbors`. The breadth-first and depth-first iterators run
  about 60% faster on a graph of 10,000 vertices and allocate 99% less
  often. ([#107], [#287])
- A vertex takes 16 more bytes, and each edge one more pointer in the list of
  its destination. An acyclic graph also keeps one int per vertex for its
  order. Removing an edge takes time proportional to the in-degree of its
  destination as well as the out-degree of its source. ([#287], [#288])
- `BellmanFord` keeps its distances in slices and stops after a pass that
  changes none of them. `FloydWarshall` keeps its distances in one flat
  matrix and skips each row with no path to the middle vertex. On a random
  graph with 10,000 vertices and 50,000 edges, `BellmanFord` takes 2.7 ms
  instead of 11.9 s, and `FloydWarshall` on 300 vertices takes 9 ms instead
  of 1.66 s. ([#294])
- `.agents/skills/gograph/SKILL.md` has a row for each function added in this
  release, and the `connectivity.HasCycle` row points to `FindCycle`. Eight
  rows link to the gograph.dev pages added since v0.9.0. ([#221], [#299])

### Fixed

- `BellmanFord` and `FloydWarshall` give `-Inf` for a path through a `-Inf`
  weight on a graph with no cycle, as v0.9.0 did. A cycle through a `-Inf`
  weight, and a negative cycle that a `-Inf` weight leads into, return
  `ErrNegativeWeightCycle`. ([#291], [#294])
- `FloydWarshall` returns `ErrNegativeWeightCycle` only for a negative cycle.
  A check after the main loop added the weights in another order, and its
  rounding reported a cycle on some graphs with none, such as the path
  1 -> 3 -> 2 -> 0 with weights 3.3, 3.3 and 1.1. ([#294])

## [0.9.1] - 2026-10-26

### Added

- `Clone` returns a copy of a graph that can be changed without changing the
  original. It keeps the directed, weighted and acyclic properties, the
  weights, edge labels and metadata, and the order of vertices and edges.
  ([#108], [#251])

### Changed

- On an undirected graph, `GirvanNewman` breaks ties between equally busy
  edges in `AllEdges` order. A graph with such ties can split into different,
  equally valid communities than before. ([#251])
- The closest-first iterator can return vertices at equal distances in a
  different order than before. ([#261], [#273])
- `BellmanFord` and `FloydWarshall` return `ErrNegativeWeightCycle` when a
  distance reaches `-Inf`, from a `-Inf` weight or from weights that add up
  below the float64 range. That includes a path through a `-Inf` weight on a
  graph with no cycle, which [#291] tracks. `DijkstraMultiSource` reports a
  vertex behind a `+Inf` weight as unreachable, as `Dijkstra` does.
  ([#262], [#285])
- The docs say that an undirected edge is stored in both directions and a
  self-loop once, how the `Weighted` option relates to the edge weights in
  each shortest-path function, and what each one returns for a vertex it
  can't reach. Four new examples show them. ([#103], [#248])
- The doc comments of `DijkstraMultiSource`, `KCenter`, `dag.Descendants`,
  `dag.Affected`, `dag.Ancestors`, `GetAllEdges` and `EdgesOf`, and the
  traversal guide in `traverse/README.md`, describe what the code does.
  ([#268], [#278])
- A pull request for an issue in a later milestone goes to that milestone's
  `release/vX.Y.Z` branch. The contributing guide and the pull request
  template say so. ([#257])

### Fixed

- `ConnectedComponents` keeps `GetAllVertices` order for a directed `Graph`
  that isn't from `New`, and reads it in O((V+E)·α(V)) instead of O(V²).
  ([#267], [#271])
- `InducedSubgraph` copies each edge's insertion index, so ties in
  `DijkstraMultiSource` and other functions that use `InsertionIndex` break
  the same way as on the original graph. ([#265], [#272])
- `Dijkstra` no longer expands a vertex again for each outdated queue entry,
  and the closest-first iterator keeps at most one queue entry per vertex. On
  a hub graph with 1,000 branches, `Dijkstra` takes 0.7 ms instead of 63 ms.
  ([#261], [#273])
- `RemoveVertices` clears the neighbors and in-degree of a removed vertex, so
  its `Neighbors`, `OutDegree`, `InDegree` and `HasNeighbor` no longer report
  edges the graph doesn't have. A directed self-loop no longer leaves its
  in-degree at -1. A vertex of another graph with the same label keeps its
  edges. ([#266], [#275], [#290], [#292])
- `TopologySort`, `StableTopologySort` and `traverse.NewTopologicalIterator`
  return `ErrNotDirected` when given an undirected graph. Previously,
  graphs with edges reported `ErrDAGHasCycle`, while edge-free graphs
  sorted successfully. ([#264], [#281])
- `GirvanNewman` counts each shortest path once. On an undirected graph it
  counted each path twice at every level, so a search 1,024 levels deep
  overflowed to `+Inf`, every betweenness value turned into NaN, and
  `GirvanNewman` never returned. It returns an error when two vertices have
  more shortest paths between them than a float64 can count. One betweenness
  pass on a path of 1,025 vertices takes 0.4 s instead of 9.1 s.
  ([#258], [#282])
- `GirvanNewman` removes the first edge in `AllEdges()` order among the edges
  tied for the highest betweenness, as its doc says. Values within one part in
  a billion of the highest count as tied, since float sums added in a
  different order can differ in the last bits. ([#259], [#283])
- `GirvanNewman` returns directed communities for a directed graph. When the
  graph had both `a->b` and `b->a`, the second edge was lost with its weight
  and label. ([#260], [#284])
- `FloydWarshall` skips an edge with a NaN weight, as `BellmanFord` and
  `Dijkstra` do. It kept NaN as the distance even when another path existed.
  `BellmanFord` finds a negative cycle once its distances reach `-Inf`. The
  closest-first iterator skips a NaN weight and visits a vertex behind a
  `+Inf` weight after every vertex at a finite distance, and
  `util.VertexPriorityQueue` orders a NaN priority after every number.
  ([#262], [#285])
- The breadth-first, depth-first and closest-first iterators skip a queued
  vertex that was removed from the graph. Breadth-first and depth-first
  panicked in `Next`, closest-first returned the removed vertex, and `HasNext`
  returned true in all three. After the start vertex is removed, `Reset`
  leaves nothing to visit. ([#263], [#286])
- Mermaid labels write `%` as `#37;` and `:` as `#58;`, since Mermaid reads
  both inside quoted labels. The class names `default` and `node` return the
  invalid class name error, since Mermaid applies them to every node.
  ([#269], [#279])
- `encoding/dot` writes text that Graphviz reads back as given. A value is
  written as is only when Graphviz reads all of it as one HTML-like string.
  Quoted strings write `&` as `&amp;` and NUL as U+FFFD, and IDs such as the
  graph name escape only `"`. A name or attribute name with a backslash at the
  end, or before a `"` or a line break, returns an error. ([#270], [#280])

## [0.9.0] - 2026-10-16

### Added

- `WithEdgeLabel` and `Edge.Label()` to give an edge a short label, such as
  "imports" or "calls". The Mermaid and DOT output show it by default, and
  `TransitiveReduction` and `GirvanNewman` keep it. ([#191], [#217])
- `InducedSubgraph` returns a new graph with the given vertices and every edge
  between them. It has the same directed, weighted and acyclic properties as
  the input, and copies the weights, edge labels and metadata. ([#118], [#234])
- `Edge.InsertionIndex()` reports the order in which an edge was added to its
  graph. ([#233])
- `dag.Levels` groups the vertices of a DAG so that every edge goes from a lower
  level to a higher one, and the vertices of one level can run at the same time.
  `dag.Tracker` hands out each vertex as soon as every vertex it depends on is
  done, so a slow vertex only holds up the ones that depend on it. `Done`
  returns `dag.ErrNotReady` or `dag.ErrAlreadyDone` for a vertex it can't mark
  done. ([#120], [#181])
- `dag.CriticalPath` and `dag.CriticalPathFunc` to find the most expensive chain
  of dependent vertices, such as the steps that set how long a build takes. The
  path runs from a vertex with no incoming edges to one with no outgoing edges,
  and its cost is the sum of the vertex and edge weights. ([#121], [#228])
- `dag.Sources` and `dag.Sinks` to find the vertices with no incoming edges and
  no outgoing edges, in `GetAllVertices()` order. ([#116], [#247])
- `connectivity.Condense` replaces each strongly connected component with one
  vertex and returns the resulting DAG, with the components numbered in
  topological order, the members of each one, and the component of each
  vertex. `WithComponentWeight` and `WithCrossingWeight` set the weights of the
  new vertices and edges. ([#128], [#183])
- `connectivity.ConnectedComponents` returns the connected components of an
  undirected graph and the weakly connected components of a directed one.
  `connectivity.HasCycle` reports whether a graph has a cycle, including a
  self-loop. Both call `gograph.ConnectedComponents` and `gograph.HasCycle`,
  which read the neighbor lists stored on the vertices. ([#111], [#250], [#252])
- `path.DijkstraMultiSource` finds the nearest of several sources for every
  vertex in one search, which costs the same as Dijkstra from a single start.
  `NearestSources` gives the distance, the source and the path for each vertex.
  ([#218], [#233])
- `path.KCenter` chooses k centers so that the vertex farthest from its nearest
  center is as close to one as it can make it, and can start from centers that
  are already open. On an undirected graph the radius is at most twice the
  smallest possible. It returns `path.ErrInvalidK` for a k that's too small and
  `path.ErrNegativeWeight` for a negative edge weight, which
  `DijkstraMultiSource` returns too. ([#219], [#232])
- The `encoding/dot` package writes a graph in the DOT language of Graphviz,
  with options for the graph name and the graph, vertex and edge attributes. A
  graph built the same way gives the same text on every run. ([#123], [#182])
- `mermaid` in `examples/gomodgraph` draws a module with the modules it requires
  directly and the modules that require it directly. ([#127], [#237])
- `versions` and `diff -selected` in `examples/gomodgraph`. `versions` groups
  the module versions by path and marks the one that builds, and `diff -selected`
  compares the version of each module that builds, like `go list -m all` on
  both commits. ([#246], [#249])
- `.agents/skills/gograph/SKILL.md`, a skill that picks the gograph function for
  a graph question and names the constraint that makes a nearby function the
  wrong one. ([#220], [#238])

### Changed

- Raise the minimum Go version to 1.26 and update golangci-lint to v2.14.0.
  Projects using an older local toolchain can stay on v0.8.x. ([#177], [#216])
- The directed graph example in the README added an edge from 2 to 2, where the
  diagram shows an edge from 2 to 4. The README and `ExampleNew_directed` now
  add the edge from 2 to 4, and the example prints every edge. ([#230])

## [0.8.2] - 2026-10-02

### Fixed

- `GirvanNewman` removed every edge tied for the highest betweenness at once, so
  it could split the graph into more than k communities. It now removes one edge
  per step, the first tied one in the order of `AllEdges()`, and returns exactly
  k communities when the graph has at least k vertices and at most k connected
  components. The communities also keep the vertex and edge weights, and are
  weighted when the input graph is. ([#101], [#178])
- `RandomizedKCut` kept only one cut edge between two supernodes, and returned no
  cut edges when k was the number of vertices. It now returns every edge between
  two different supernodes, with each edge of an undirected graph listed once.
  The supernodes follow the order of `GetAllVertices()` instead of a random
  order. ([#102], [#179])
- `Gabow` ran the same search as `Tarjan`. It now runs Gabow's path-based
  algorithm, and the result is the same as before, including the order of the
  components. ([#105], [#180])
- `TransitiveReduction` returned a graph without `Acyclic()` even when the input
  was created with it, so `AddEdge` on the result accepted edges that create a
  cycle. The result is now acyclic when the input is. ([#148], [#197])

### Changed

- CI builds the commit that was pushed instead of the default branch, also
  builds with the latest Go release, and uses current versions of the GitHub
  Actions. ([#106], [#176])
- Fixed doc comments that were out of date or copied from other functions,
  including the closest-first iterator, which was described as a random walk,
  and the note on using a graph from more than one goroutine. The note on
  `Kosaraju` that said it needs a connected graph and doesn't handle self-loops
  is removed, because neither is true. ([#150], [#180], [#184])

## [0.8.1] - 2026-09-30

### Fixed

- `NewVertex` ignored its options, so a weight set with `WithVertexWeight` was
  lost, including for vertices passed to `AddVertex` and `AddEdge`. It now
  applies them. ([#97], [#172])
- The weighted random walk panicked when the edge weights of a vertex added up
  to less than 1, and picked neighbors with the wrong odds when the weights
  weren't whole numbers. Each step now picks a neighbor with a probability
  proportional to the weight of the edge to it. Edges with a weight of zero or
  less are never picked, unless no edge of the vertex has a positive weight.
  Then each edge has an equal chance. ([#98], [#173])
- The closest-first iterator and the random walk returned copies of the
  vertices after the start vertex, and `Kosaraju` returned the vertices of the
  reversed graph it builds, which have no weight and neighbors that point the
  other way. They now return the vertices stored in the graph. ([#100], [#174])

## [0.8.0] - 2026-09-30

### Added

- `StableTopologySort`, a topological sort that takes a compare function and
  picks the smallest ready vertex at each step, so the result doesn't depend on
  the order the graph was built in. ([#114], [#167])
- `dag` package with `Descendants`, `Ancestors` and `Affected`, to find what a
  vertex depends on, what depends on it, and what a change to it affects.
  ([#117], [#168])
- `encoding/mermaid` package that writes a graph as a Mermaid flowchart, with
  options for the direction, the vertex and edge labels, and classes. ([#122],
  [#169])
- `gograph.ErrNotDirected`. `path.ErrNotDirected` is now the same error, so
  existing `errors.Is` checks keep working. ([#168])
- `examples/gomodgraph`, an example program that finds cycles, dependents and
  dependency paths in `go mod graph` output, and compares two of them. ([#127],
  [#170])

### Changed

- `GetAllVertices` returns vertices in the order they were added. `AllEdges`
  groups edges by source vertex in that order, with the edges of each vertex in
  the order they were added. `EdgesOf` returns the edges that start from the
  vertex first, in the order they were added, and then the edges that end at it,
  in the order of their source vertices. The order used to be random. ([#114],
  [#167])
- `TopologySort`, `Tarjan`, `Kosaraju`, `Gabow`, `MaximalCliques`,
  `GirvanNewman` and `TransitiveReduction` give the same result on every run for
  a graph built the same way. ([#114], [#167])

### Fixed

- A random walk from a vertex without outgoing edges returned nothing. It now
  returns the start vertex. ([#147], [#157])
- `MaximalCliques` returned wrong cliques for graphs with more than six vertices.
  It now finds every maximal clique. ([#95], [#166])
- `TransitiveReduction` dropped vertex weights, and dropped edge weights when the
  input graph wasn't created with `Weighted()`. It now keeps both. ([#148],
  [#157])
- `FloydWarshall` reported the weight of a self-loop as a vertex's distance to
  itself. It now reports 0, and a negative loop is still reported as a negative
  cycle. ([#145], [#165])
- `BellmanFord` returned distances for a start vertex that isn't in the graph. It
  now returns `gograph.ErrVertexDoesNotExist`. ([#99], [#165])
- `VertexPriorityQueue.Pop` panicked on an empty queue, and `Push(nil)` and
  `Vertex.HasNeighbor(nil)` panicked too. `Pop` now returns nil, `Push` ignores
  nil, and `HasNeighbor` returns false. ([#146], [#159])
- In directed graphs, `RemoveVertices` didn't subtract the outgoing edges of the
  removed vertex, so `Size()` stayed too high. ([#96], [#164])
- In undirected graphs, a self-loop was counted twice in some places and once in
  others, and removing it left the vertex listed as its own neighbor. A loop is
  now stored once, so it adds 1 to `Size()`, `InDegree()` and `OutDegree()`, and
  `GetAllEdges(a, a)` returns it once. ([#142], [#164])

## [0.7.2] - 2026-09-29

### Fixed

- `RemoveEdges` lowered `Size()` for edges that weren't in the graph, so `Size()`
  could stop matching `len(AllEdges())`. It now only counts the edges it removes.
  ([#141], [#151])
- A vertex added to a second graph was shared by both graphs, so edges added to
  either graph showed up in the other. `AddVertex` and `AddEdge` now store a copy
  when the vertex already belongs to a graph. ([#143], [#152])
- `MaximalCliques` dropped cliques that contain a self-loop and gave random
  results on directed graphs. It now ignores self-loops and treats directed edges
  as undirected. ([#144], [#153])
- `Tarjan`, `Gabow` and `Kosaraju` crashed with a stack overflow on long paths.
  They no longer use recursion, and their results are the same as before.
  ([#149], [#154])

### Changed

- Rewrote the README quick start. The README examples are now checked by tests.
  ([#138])
- Added a contributing guide, issue and pull request templates, and a security
  policy. ([#137])
- CI checks test coverage with go-test-coverage instead of Codecov. ([#140], [#139])

## [0.7.1] - 2026-07-19

### Fixed

- `Dijkstra` skips a neighbor when there is no edge to it instead of panicking.
  ([#94])
- `FloydWarshall` also reports a negative weight cycle when a vertex's distance
  to itself becomes negative. ([#94])
- `VertexPriorityQueue.Pop` returns nil when the popped item isn't a vertex.
  ([#94])

## [0.7.0] - 2025-09-06

### Added

- `partition` package with:
  - Girvan-Newman community detection for undirected graphs.
  - Approximate k-cut of an undirected graph using randomized contraction, a
    generalization of Karger's min-cut.
  - Bron-Kerbosch with pivot selection, degeneracy ordering and bitsets, to find
    all maximal cliques.

## [0.6.0] - 2025-08-22

### Added

- Transitive reduction algorithm.

## [0.5.0] - 2025-05-18

### Changed

- Go version raised to 1.24.2.
- Code cleanup and formatting, and an updated golangci-lint config.

## [0.4.2] - 2024-08-01

### Added

- `Order` and `Size` methods on `Graph`. ([#76])

## [0.4.1] - 2024-07-22

### Fixed

- Adding edges and new vertices to a graph with cycles.

## [0.4.0] - 2023-04-06

### Added

- `path` package with a simple and a standard implementation of Dijkstra's
  algorithm.

## [0.3.0] - 2023-03-16

### Added

- `connectivity` package with Tarjan's, Kosaraju's and Gabow's algorithms to find
  strongly connected components.

## [0.2.0] - 2023-03-08

### Added

- `traverse` package documentation.
- Closest-first iterator.
- Random walk iterator.
- Vertex method for the total degree.
- Edge methods for the source and destination vertices.

## [0.1.0] - 2023-03-01

### Added

- Core graph data structures.
- Basic traversal iterators.

[Unreleased]: https://github.com/hmdsefi/gograph/compare/v0.12.0...HEAD
[0.12.0]: https://github.com/hmdsefi/gograph/compare/v0.11.0...v0.12.0
[0.11.0]: https://github.com/hmdsefi/gograph/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/hmdsefi/gograph/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/hmdsefi/gograph/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/hmdsefi/gograph/compare/v0.8.2...v0.9.0
[0.8.2]: https://github.com/hmdsefi/gograph/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/hmdsefi/gograph/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/hmdsefi/gograph/compare/v0.7.2...v0.8.0
[0.7.2]: https://github.com/hmdsefi/gograph/compare/v0.7.1...v0.7.2
[0.7.1]: https://github.com/hmdsefi/gograph/compare/v0.7.0...v0.7.1
[0.7.0]: https://github.com/hmdsefi/gograph/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/hmdsefi/gograph/compare/v0.5.0...v0.6.0
[0.5.0]: https://github.com/hmdsefi/gograph/compare/v0.4.2...v0.5.0
[0.4.2]: https://github.com/hmdsefi/gograph/compare/v0.4.1...v0.4.2
[0.4.1]: https://github.com/hmdsefi/gograph/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/hmdsefi/gograph/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/hmdsefi/gograph/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/hmdsefi/gograph/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/hmdsefi/gograph/releases/tag/v0.1.0

[#76]: https://github.com/hmdsefi/gograph/pull/76
[#94]: https://github.com/hmdsefi/gograph/pull/94
[#95]: https://github.com/hmdsefi/gograph/issues/95
[#96]: https://github.com/hmdsefi/gograph/issues/96
[#97]: https://github.com/hmdsefi/gograph/issues/97
[#98]: https://github.com/hmdsefi/gograph/issues/98
[#99]: https://github.com/hmdsefi/gograph/issues/99
[#100]: https://github.com/hmdsefi/gograph/issues/100
[#101]: https://github.com/hmdsefi/gograph/issues/101
[#102]: https://github.com/hmdsefi/gograph/issues/102
[#105]: https://github.com/hmdsefi/gograph/issues/105
[#106]: https://github.com/hmdsefi/gograph/issues/106
[#114]: https://github.com/hmdsefi/gograph/issues/114
[#116]: https://github.com/hmdsefi/gograph/issues/116
[#117]: https://github.com/hmdsefi/gograph/issues/117
[#121]: https://github.com/hmdsefi/gograph/issues/121
[#122]: https://github.com/hmdsefi/gograph/issues/122
[#127]: https://github.com/hmdsefi/gograph/issues/127
[#137]: https://github.com/hmdsefi/gograph/pull/137
[#138]: https://github.com/hmdsefi/gograph/pull/138
[#139]: https://github.com/hmdsefi/gograph/pull/139
[#140]: https://github.com/hmdsefi/gograph/pull/140
[#141]: https://github.com/hmdsefi/gograph/issues/141
[#142]: https://github.com/hmdsefi/gograph/issues/142
[#143]: https://github.com/hmdsefi/gograph/issues/143
[#144]: https://github.com/hmdsefi/gograph/issues/144
[#145]: https://github.com/hmdsefi/gograph/issues/145
[#146]: https://github.com/hmdsefi/gograph/issues/146
[#147]: https://github.com/hmdsefi/gograph/issues/147
[#148]: https://github.com/hmdsefi/gograph/issues/148
[#149]: https://github.com/hmdsefi/gograph/issues/149
[#150]: https://github.com/hmdsefi/gograph/issues/150
[#151]: https://github.com/hmdsefi/gograph/pull/151
[#152]: https://github.com/hmdsefi/gograph/pull/152
[#153]: https://github.com/hmdsefi/gograph/pull/153
[#154]: https://github.com/hmdsefi/gograph/pull/154
[#157]: https://github.com/hmdsefi/gograph/pull/157
[#159]: https://github.com/hmdsefi/gograph/pull/159
[#164]: https://github.com/hmdsefi/gograph/pull/164
[#165]: https://github.com/hmdsefi/gograph/pull/165
[#166]: https://github.com/hmdsefi/gograph/pull/166
[#167]: https://github.com/hmdsefi/gograph/pull/167
[#168]: https://github.com/hmdsefi/gograph/pull/168
[#169]: https://github.com/hmdsefi/gograph/pull/169
[#170]: https://github.com/hmdsefi/gograph/pull/170
[#172]: https://github.com/hmdsefi/gograph/pull/172
[#173]: https://github.com/hmdsefi/gograph/pull/173
[#174]: https://github.com/hmdsefi/gograph/pull/174
[#176]: https://github.com/hmdsefi/gograph/pull/176
[#177]: https://github.com/hmdsefi/gograph/issues/177
[#216]: https://github.com/hmdsefi/gograph/pull/216
[#178]: https://github.com/hmdsefi/gograph/pull/178
[#179]: https://github.com/hmdsefi/gograph/pull/179
[#180]: https://github.com/hmdsefi/gograph/pull/180
[#184]: https://github.com/hmdsefi/gograph/pull/184
[#186]: https://github.com/hmdsefi/gograph/issues/186
[#191]: https://github.com/hmdsefi/gograph/issues/191
[#197]: https://github.com/hmdsefi/gograph/pull/197
[#217]: https://github.com/hmdsefi/gograph/pull/217
[#228]: https://github.com/hmdsefi/gograph/pull/228
[#247]: https://github.com/hmdsefi/gograph/pull/247
[#246]: https://github.com/hmdsefi/gograph/issues/246
[#249]: https://github.com/hmdsefi/gograph/pull/249
[#118]: https://github.com/hmdsefi/gograph/issues/118
[#120]: https://github.com/hmdsefi/gograph/issues/120
[#123]: https://github.com/hmdsefi/gograph/issues/123
[#128]: https://github.com/hmdsefi/gograph/issues/128
[#218]: https://github.com/hmdsefi/gograph/issues/218
[#219]: https://github.com/hmdsefi/gograph/issues/219
[#220]: https://github.com/hmdsefi/gograph/issues/220
[#181]: https://github.com/hmdsefi/gograph/pull/181
[#182]: https://github.com/hmdsefi/gograph/pull/182
[#183]: https://github.com/hmdsefi/gograph/pull/183
[#230]: https://github.com/hmdsefi/gograph/pull/230
[#232]: https://github.com/hmdsefi/gograph/pull/232
[#233]: https://github.com/hmdsefi/gograph/pull/233
[#234]: https://github.com/hmdsefi/gograph/pull/234
[#237]: https://github.com/hmdsefi/gograph/pull/237
[#238]: https://github.com/hmdsefi/gograph/pull/238
[#252]: https://github.com/hmdsefi/gograph/pull/252
[#111]: https://github.com/hmdsefi/gograph/issues/111
[#250]: https://github.com/hmdsefi/gograph/pull/250
[#108]: https://github.com/hmdsefi/gograph/issues/108
[#251]: https://github.com/hmdsefi/gograph/pull/251
[#113]: https://github.com/hmdsefi/gograph/issues/113
[#235]: https://github.com/hmdsefi/gograph/pull/235
[#261]: https://github.com/hmdsefi/gograph/issues/261
[#264]: https://github.com/hmdsefi/gograph/issues/264
[#265]: https://github.com/hmdsefi/gograph/issues/265
[#266]: https://github.com/hmdsefi/gograph/issues/266
[#267]: https://github.com/hmdsefi/gograph/issues/267
[#271]: https://github.com/hmdsefi/gograph/pull/271
[#272]: https://github.com/hmdsefi/gograph/pull/272
[#273]: https://github.com/hmdsefi/gograph/pull/273
[#275]: https://github.com/hmdsefi/gograph/pull/275
[#281]: https://github.com/hmdsefi/gograph/pull/281
[#103]: https://github.com/hmdsefi/gograph/issues/103
[#258]: https://github.com/hmdsefi/gograph/issues/258
[#259]: https://github.com/hmdsefi/gograph/issues/259
[#260]: https://github.com/hmdsefi/gograph/issues/260
[#262]: https://github.com/hmdsefi/gograph/issues/262
[#263]: https://github.com/hmdsefi/gograph/issues/263
[#268]: https://github.com/hmdsefi/gograph/issues/268
[#269]: https://github.com/hmdsefi/gograph/issues/269
[#270]: https://github.com/hmdsefi/gograph/issues/270
[#290]: https://github.com/hmdsefi/gograph/issues/290
[#291]: https://github.com/hmdsefi/gograph/issues/291
[#248]: https://github.com/hmdsefi/gograph/pull/248
[#257]: https://github.com/hmdsefi/gograph/pull/257
[#278]: https://github.com/hmdsefi/gograph/pull/278
[#279]: https://github.com/hmdsefi/gograph/pull/279
[#280]: https://github.com/hmdsefi/gograph/pull/280
[#282]: https://github.com/hmdsefi/gograph/pull/282
[#283]: https://github.com/hmdsefi/gograph/pull/283
[#284]: https://github.com/hmdsefi/gograph/pull/284
[#285]: https://github.com/hmdsefi/gograph/pull/285
[#286]: https://github.com/hmdsefi/gograph/pull/286
[#292]: https://github.com/hmdsefi/gograph/pull/292
[#107]: https://github.com/hmdsefi/gograph/issues/107
[#287]: https://github.com/hmdsefi/gograph/pull/287
[#124]: https://github.com/hmdsefi/gograph/issues/124
[#288]: https://github.com/hmdsefi/gograph/pull/288
[#115]: https://github.com/hmdsefi/gograph/issues/115
[#289]: https://github.com/hmdsefi/gograph/pull/289
[#294]: https://github.com/hmdsefi/gograph/pull/294
[#221]: https://github.com/hmdsefi/gograph/issues/221
[#299]: https://github.com/hmdsefi/gograph/pull/299
[#132]: https://github.com/hmdsefi/gograph/issues/132
[#295]: https://github.com/hmdsefi/gograph/pull/295
[#126]: https://github.com/hmdsefi/gograph/issues/126
[#296]: https://github.com/hmdsefi/gograph/pull/296
[#300]: https://github.com/hmdsefi/gograph/pull/300
[#125]: https://github.com/hmdsefi/gograph/issues/125
[#298]: https://github.com/hmdsefi/gograph/pull/298
[#199]: https://github.com/hmdsefi/gograph/issues/199
[#302]: https://github.com/hmdsefi/gograph/pull/302
[#185]: https://github.com/hmdsefi/gograph/issues/185
[#303]: https://github.com/hmdsefi/gograph/pull/303
[#200]: https://github.com/hmdsefi/gograph/issues/200
[#305]: https://github.com/hmdsefi/gograph/pull/305
[#189]: https://github.com/hmdsefi/gograph/issues/189
[#304]: https://github.com/hmdsefi/gograph/pull/304
[#110]: https://github.com/hmdsefi/gograph/issues/110
[#306]: https://github.com/hmdsefi/gograph/pull/306
[#222]: https://github.com/hmdsefi/gograph/issues/222
[#307]: https://github.com/hmdsefi/gograph/pull/307
[#204]: https://github.com/hmdsefi/gograph/issues/204
[#255]: https://github.com/hmdsefi/gograph/pull/255
[#112]: https://github.com/hmdsefi/gograph/issues/112
[#310]: https://github.com/hmdsefi/gograph/pull/310
[#195]: https://github.com/hmdsefi/gograph/issues/195
[#311]: https://github.com/hmdsefi/gograph/pull/311
[#119]: https://github.com/hmdsefi/gograph/issues/119
[#312]: https://github.com/hmdsefi/gograph/pull/312
[#201]: https://github.com/hmdsefi/gograph/issues/201
[#313]: https://github.com/hmdsefi/gograph/pull/313
[#314]: https://github.com/hmdsefi/gograph/pull/314
[#202]: https://github.com/hmdsefi/gograph/issues/202
[#315]: https://github.com/hmdsefi/gograph/pull/315
[#203]: https://github.com/hmdsefi/gograph/issues/203
[#316]: https://github.com/hmdsefi/gograph/pull/316
[#196]: https://github.com/hmdsefi/gograph/issues/196
[#317]: https://github.com/hmdsefi/gograph/pull/317
[#223]: https://github.com/hmdsefi/gograph/issues/223
[#318]: https://github.com/hmdsefi/gograph/pull/318
[#193]: https://github.com/hmdsefi/gograph/issues/193
[#194]: https://github.com/hmdsefi/gograph/issues/194
