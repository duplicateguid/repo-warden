// Package platform says what arc can do on an operating system.
//
// Ask For or Current rather than comparing runtime.GOOS. Code that depends on
// the answer takes a Capabilities as a parameter or field, so that a test on
// Linux covers every platform.
package platform

import "runtime"

// The operating systems arc is released for, as GOOS spells them.
const (
	Linux  = "linux"
	Darwin = "darwin"
)

// Capabilities says which platform-dependent features work. The JSON form is
// part of the GET /api/version response.
type Capabilities struct {
	// OS is the operating system, as GOOS spells it.
	OS string `json:"os"`
	// ServiceManagement is whether arc can run as a service that the `arc
	// daemon` service commands control.
	ServiceManagement bool `json:"service_management"`
	// InAppUpdate is whether the running server can replace its own binary and
	// restart into it.
	InAppUpdate bool `json:"in_app_update"`
	// BareURL is whether the dashboard can be served without a port in its URL.
	BareURL bool `json:"bare_url"`
	// ZellijReaper is whether orphaned zellij processes can be found and
	// stopped, which reads /proc.
	ZellijReaper bool `json:"zellij_reaper"`
}

// For returns the capabilities of the operating system goos. Linux has every
// one; any other system has none.
func For(goos string) Capabilities {
	linux := goos == Linux
	return Capabilities{
		OS:                goos,
		ServiceManagement: linux,
		InAppUpdate:       linux,
		BareURL:           linux,
		ZellijReaper:      linux,
	}
}

// LowPriority is whether a shell can give itself, and what it starts, the lowest
// CPU and I/O priority, with renice and ionice. It is a method and no field, as
// the dashboard has no use for it.
func (c Capabilities) LowPriority() bool {
	return c.OS == Linux
}

// Current returns the capabilities of the operating system arc was built for.
func Current() Capabilities {
	return For(runtime.GOOS)
}
