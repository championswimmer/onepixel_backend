// Command onepixel (also invocable as 1px) provides the CLI for the onepixel URL shortener.
package main

import (
	"fmt"
	"os"

	"onepixel_backend/cli/cmd"
)

func main() {
	if err := cmd.Execute(os.Args[0], os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
