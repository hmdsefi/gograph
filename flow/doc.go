// Package flow moves an amount through a graph whose edges have capacities,
// such as traffic over roads, payments over channels or liquid through pipes.
//
// MaxFlow finds the largest amount that can move from a source to a sink,
// and a minimum cut: the edges that limit that amount. By the max-flow
// min-cut theorem the two are equal, so one search returns both.
package flow
