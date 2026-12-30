// Package centrality scores the vertices of a graph by how central they are.
//
// PageRank scores a vertex by the share of time a random walk spends there.
// PersonalizedPageRank does the same for a walk that keeps going back to a
// few vertices of your choice, so it ranks vertices by how closely they
// relate to those.
package centrality
