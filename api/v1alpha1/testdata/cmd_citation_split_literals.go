// Package main is a fixture of the citation test. It is parsed, never built.
package main

import "flag"

func main() {
	flag.Int("max-concurrent-renders", 1,
		"Maximum number of renders in flight at once; budget memory per render "+
			"against the pod's memory limit (enhancement "+
			"0019). The default of 1 renders one object at a time.")
	flag.Parse()
}
