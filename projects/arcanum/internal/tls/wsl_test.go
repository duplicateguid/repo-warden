package tls

import "testing"

func TestIsWSLDelegatesToPlatformDetection(t *testing.T) {
	if got, want := IsWSL(), isWSL(); got != want {
		t.Fatalf("IsWSL() = %v, want %v", got, want)
	}
}
