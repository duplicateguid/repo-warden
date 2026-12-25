package cantrip

import "testing"

func TestErrNotFoundError(t *testing.T) {
	err := (&ErrNotFound{Name: "deploy"}).Error()
	if err != `cantrip "deploy" not found` {
		t.Fatalf("Error() = %q", err)
	}
}
