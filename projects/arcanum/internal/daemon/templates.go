package daemon

type serviceData struct {
	BinaryPath string
	Home       string
	EnvFile    string
	// StopSeconds is how long systemd waits for the daemon to end.
	StopSeconds int
}

// serviceTemplate is a systemd *user* unit, so it has no User= directive and is
// wanted by default.target: multi-user.target does not exist in user scope.
//
// KillMode=mixed has systemd ask only the daemon to stop. The default asks every
// process of the service, and so kills the git of a sync that the daemon would
// let finish. Whatever is left when the daemon has ended, or after
// TimeoutStopSec, is killed.
const serviceTemplate = `[Unit]
Description=Arcanum Git Repository Manager
After=network.target

[Service]
Type=simple
ExecStart={{.BinaryPath}} daemon foreground
Restart=on-failure
RestartSec=5
KillMode=mixed
TimeoutStopSec={{.StopSeconds}}
Environment=HOME={{.Home}}
EnvironmentFile=-{{.EnvFile}}

[Install]
WantedBy=default.target
`
