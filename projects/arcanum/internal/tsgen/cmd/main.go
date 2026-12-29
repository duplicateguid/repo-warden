// Command cmd writes the generated API types of the dashboard. `task
// generate-types` runs it in projects/arcanum.
package main

import (
	"fmt"
	"os"

	"udit.ca/arcanum/internal/tsgen"
)

func main() {
	if err := tsgen.Write(".", tsgen.OutputDir); err != nil {
		_, _ = fmt.Fprintf(os.Stderr, "generating the API types: %v\n", err)
		os.Exit(1)
	}
}
