package main

import (
	"os"

	"udit.ca/arcanum/cmd"
)

func main() {
	if cmd.Execute() != nil {
		os.Exit(1)
	}
}
