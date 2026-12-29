// Package hostsetup reports whether this machine is set up to serve arcanum
// on https://arcanum, and tells the user how to finish the setup if not.
//
// Nothing here mutates system state. Both remaining requirements — an
// /etc/hosts entry and permission to bind a privileged port — need root, and
// arcanum runs as an unprivileged user service, so the package probes the
// current state and surfaces exact one-time commands rather than shelling out
// to sudo (which fails outright on hosts where the user is not a sudoer).
//
// The probes and commands are Linux's, so a platform without bare-URL support
// gets an unsupported Result and nothing is probed.
//
// Entry point: Check.
package hostsetup

import (
	"fmt"
	"os"
	"strconv"
	"strings"

	"udit.ca/arcanum/internal/platform"
)

const (
	hostname         = "arcanum"
	localhostAddress = "127.0.0.1"

	// unprivilegedPortStartPath holds the lowest TCP port an unprivileged
	// process may bind. Lowering it is the only persistent, sudo-free-forever
	// way to let a user service answer on a bare URL's port.
	unprivilegedPortStartPath = "/proc/sys/net/ipv4/ip_unprivileged_port_start"

	// sysctlConfPath persists that setting across reboots.
	sysctlConfPath = "/etc/sysctl.d/99-arcanum-privileged-ports.conf"

	httpsPort = 443
	httpPort  = 80
)

// Dependency injection points for testing.
var (
	readFile     = os.ReadFile
	capabilities = platform.Current
)

// Result describes how much of the https://arcanum setup is in place.
type Result struct {
	// Unsupported reports that this platform cannot serve a bare URL. The
	// other fields are then zero: there is nothing to set up.
	Unsupported bool
	// HostsEntryPresent reports whether "arcanum" resolves to localhost.
	HostsEntryPresent bool
	// PrivilegedPort is the port a bare https://arcanum URL implies.
	PrivilegedPort int
	// CanBindPrivileged reports whether this user may bind PrivilegedPort.
	CanBindPrivileged bool
	// ManualSteps lists the one-time root commands still outstanding. Empty
	// when the machine is fully set up.
	ManualSteps []string
}

// Ready reports whether a bare http(s)://arcanum URL will work.
func (r Result) Ready() bool {
	return r.HostsEntryPresent && r.CanBindPrivileged
}

// Check inspects the machine and reports what, if anything, the user still
// needs to do. It never modifies the system and never requires privileges.
func Check(tlsEnabled bool) Result {
	if !capabilities().BareURL {
		return Result{Unsupported: true}
	}

	port := httpPort
	if tlsEnabled {
		port = httpsPort
	}

	result := Result{
		HostsEntryPresent: HostsEntryPresent(),
		PrivilegedPort:    port,
		CanBindPrivileged: CanBindPrivilegedPort(port),
	}
	result.ManualSteps = manualSteps(result)
	return result
}

func manualSteps(r Result) []string {
	var steps []string
	if !r.HostsEntryPresent {
		steps = append(steps, fmt.Sprintf("echo '%s %s' | sudo tee -a /etc/hosts",
			localhostAddress, hostname))
	}
	if !r.CanBindPrivileged {
		// Always suggest the lowest threshold rather than r.PrivilegedPort, so
		// one privileged action covers both :80 (TLS off) and :443 (TLS on).
		// Suggesting 443 here would undo the setup script for HTTP users.
		steps = append(steps,
			fmt.Sprintf("echo 'net.ipv4.ip_unprivileged_port_start=%d' | sudo tee %s",
				httpPort, sysctlConfPath),
			"sudo sysctl --system")
	}
	return steps
}

// HostsEntryPresent reports whether /etc/hosts maps arcanum to localhost.
func HostsEntryPresent() bool {
	data, err := readFile("/etc/hosts")
	if err != nil {
		return false
	}
	return hostsContainsEntry(string(data))
}

func hostsContainsEntry(content string) bool {
	for _, line := range strings.Split(content, "\n") {
		fields := strings.Fields(strings.SplitN(line, "#", 2)[0])
		if len(fields) < 2 || fields[0] != localhostAddress {
			continue
		}
		for _, f := range fields[1:] {
			if f == hostname {
				return true
			}
		}
	}
	return false
}

// CanBindPrivilegedPort reports whether an unprivileged process may bind the
// given port, based on the kernel's ip_unprivileged_port_start threshold.
//
// A missing or unparseable value is treated as "cannot bind": arcanum still
// serves on its configured high port, so a false negative costs nothing while
// a false positive would look like a startup failure.
func CanBindPrivilegedPort(port int) bool {
	data, err := readFile(unprivilegedPortStartPath)
	if err != nil {
		return false
	}
	start, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return false
	}
	return port >= start
}
