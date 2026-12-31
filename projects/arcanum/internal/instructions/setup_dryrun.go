package instructions

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"hash"
	"slices"

	"udit.ca/arcanum/internal/boundedexec"
)

// maxDryRunBytes is how much a dry run may print. One that prints more is
// refused, since only a part of it would be compared.
const maxDryRunBytes = 1 << 20

var errDryRunTooLong = errors.New("the dry run printed more than 1 MiB, too much to compare with what an install would do")

// dryRunOutput takes what a dry run prints. It keeps the end to be shown, and a
// digest of all of it, as it came, to be compared.
type dryRunOutput struct {
	lines *boundedexec.LineWriter
	end   []string
	// count is of all lines, those that are not in end included. A very long
	// line may come in several pieces, each shown and counted as a line.
	count int
	sum   hash.Hash
	size  int
}

func newDryRunOutput() *dryRunOutput {
	o := &dryRunOutput{end: []string{}, sum: sha256.New()}
	o.lines = boundedexec.NewLineWriter(maxInstallLine, func(line string) {
		o.count++
		o.end = appendLine(o.end, line)
	})
	return o
}

// Write takes all of p and never fails, since an error would end the command.
func (o *dryRunOutput) Write(p []byte) (int, error) {
	o.size += len(p)
	if o.size <= maxDryRunBytes {
		_, _ = o.sum.Write(p) // a hash never fails
	}
	return o.lines.Write(p)
}

// digest is that of all that was printed. It fails when that was too much.
func (o *dryRunOutput) digest() (sum [sha256.Size]byte, err error) {
	if o.size > maxDryRunBytes {
		return sum, errDryRunTooLong
	}
	return [sha256.Size]byte(o.sum.Sum(nil)), nil
}

// shown is the end of what was printed, after a line that says how much is left
// out, if anything is.
func (o *dryRunOutput) shown() []string {
	o.lines.Flush()
	left := o.count - len(o.end)
	if left == 0 {
		return o.end
	}
	return slices.Insert(o.end, 0, fmt.Sprintf("[lines left out before these: %d]", left))
}
