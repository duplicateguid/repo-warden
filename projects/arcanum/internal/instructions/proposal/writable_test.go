package proposal

import (
	"errors"
	"testing"

	"udit.ca/arcanum/internal/instructions"
)

func TestWritable(t *testing.T) {
	f := newFixture(t)
	f.write("code/app/CLAUDE.md", "@"+f.path("code/app/.private/notes.txt")+"\n")
	f.write("code/app/.private/notes.txt", oldText)
	env := f.env()
	for name, tt := range map[string]struct {
		repo, rel string
		want      error
	}{
		"an instruction file":  {appID, "code/app/CLAUDE.md", nil},
		"an imported note":     {appID, "code/app/.private/notes.txt", ErrRefused},
		"another repository":   {dotsID, "code/app/CLAUDE.md", ErrRefused},
		"not a file of a list": {appID, "code/app/none.md", ErrRefused},
	} {
		t.Run(name, func(t *testing.T) {
			if err := Writable(env, tt.repo, instructions.FileIDOf(f.path(tt.rel))); !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	f.holds("code/app/.private/notes.txt", oldText)
}
