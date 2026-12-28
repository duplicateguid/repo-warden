package config

import (
	"os"

	"udit.ca/arcanum/internal/atomicfile"
)

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	return atomicfile.Update(path, data, perm)
}
