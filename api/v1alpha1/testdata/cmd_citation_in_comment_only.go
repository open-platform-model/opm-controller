// Package main is a fixture of the citation test. It is parsed, never built.
package main

import "flag"

// maxRenders bounds the renders in flight, because each render holds its
// whole module in memory (enhancement 0019).
var maxRenders = flag.Int("max-concurrent-renders", 1, "Maximum number of renders in flight at once.")

func main() {
	flag.Parse()
	_ = maxRenders
}
