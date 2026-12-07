//go:build ignore

package main

import (
	"fmt"
	"os"
)

func main() {
	out := "starsync.ico"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := ensureIconFile(out); err != nil {
		fmt.Fprintf(os.Stderr, "failed to generate %s: %v\n", out, err)
		os.Exit(1)
	}
}
