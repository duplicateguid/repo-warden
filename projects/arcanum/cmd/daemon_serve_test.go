package cmd

import (
	"testing"

	"udit.ca/arcanum/internal/platform"
	"udit.ca/arcanum/internal/server"
)

// The zero capabilities mean "cannot update", so a daemon built without them
// would stop updating itself without any other test noticing.
func TestNewLifecycleHasThePlatformCapabilities(t *testing.T) {
	t.Parallel()

	srv := &server.Server{}
	life := newLifecycle(foregroundServeConfig{runningAsService: true}, srv, t.Context(), nil)

	if life.capabilities != platform.Current() {
		t.Errorf("capabilities = %+v, want %+v", life.capabilities, platform.Current())
	}
	if life.srv != srv || !life.isService {
		t.Errorf("lifecycle = {srv: %p, isService: %t}, want {%p, true}", life.srv, life.isService, srv)
	}
}
