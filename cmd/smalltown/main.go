// Command smalltown runs a small simulated town of LLM-driven characters.
package main

import (
	"fmt"
	"os"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "smalltown:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("usage: smalltown <command>")
	}
	return fmt.Errorf("unknown command %q", args[0])
}
