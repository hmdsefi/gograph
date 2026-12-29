# gograph

## K-Core

The k-core of a graph is what remains after repeatedly deleting the vertices with fewer than `k` neighbors, recounting after each deletion. The core number of a vertex is the largest `k` whose k-core contains it.

`CoreNumbers` returns the core number of every vertex. `KCore` returns the vertices of one k-core.

Neighbors are distinct vertices, ignoring direction and self-loops, so directed and undirected graphs use the same definition.

**Time Complexity:** O(V + E)
**Space Complexity:** O(V + E)

#### Example

```mermaid
flowchart LR
    A --- B
    A --- C
    A --- D
    B --- C
    B --- D
    C --- D
    D --- E
    E --- F
```

- For `k = 2`, F has one neighbor, so it is deleted. That leaves E with one neighbor, so E is deleted too.
- A, B, C and D each keep three neighbors. They are the 2-core, and the 3-core as well.
- For `k = 4` every vertex is deleted, so the 4-core is empty.

The core numbers are 3 for A, B, C and D, and 1 for E and F.

#### How does it work?

`KCore` keeps a list of deleted vertices. It starts with the vertices that have fewer than `k` neighbors. Each deleted vertex lowers the count of its neighbors, and those that drop below `k` join the list.

`CoreNumbers` uses the algorithm of Batagelj and Zaversnik. It sorts the vertices by degree with a counting sort, then takes them in increasing order. The degree of a vertex when it is taken is its core number. Each neighbor with a higher degree loses one, and moves one place down in the order.
