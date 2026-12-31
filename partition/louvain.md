# gograph

## Louvain

Louvain finds communities: groups of vertices with more, or heavier, edges between them than their degrees alone would explain. It is fast enough for graphs with hundreds of thousands of vertices, where `GirvanNewman` is too slow.

`Louvain` returns the vertices of each community. The number of communities isn't given in advance. `WithResolution` moves it: a value above 1 favors smaller communities, and a value below 1 larger ones.

Directed graphs are read as undirected, and the weights of two edges in opposite directions are added up. In a weighted graph, edges with a weight of zero or less are ignored.

**Time Complexity:** O(V + E) per pass over the vertices. The number of passes is small in practice.
**Space Complexity:** O(V + E)

#### Example

```mermaid
flowchart LR
    A --- B
    B --- C
    C --- A
    C --- D
    D --- E
    E --- F
    F --- D
```

The communities are A, B, C and D, E, F. The edge between C and D is the only one that joins them.

#### How does it work?

The modularity of a split is the share of the edge weight inside communities, less the share expected if the edges were placed at random between vertices of the same degrees. Louvain raises it in rounds:

1. Every vertex starts in a community of its own.
2. Take the vertices in order, and move each one to the community of the neighbor that raises the modularity most, if any does. Look again at the neighbors of a vertex that moved, until none is left to look at.
3. A vertex that leaves can cut its old community in two. Split such communities into their connected parts, which raises the modularity too.
4. Turn each community into one vertex, add up the weights between them, and start again with that smaller graph. Stop when a round joins nothing.

The result is a good split, and not always the one with the highest modularity. There is no randomness, so a graph built the same way gives the same communities on every run.
