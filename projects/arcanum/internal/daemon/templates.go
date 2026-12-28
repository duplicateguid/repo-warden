package daemon

type serviceData struct {
	BinaryPath string
	Home       string
	EnvFile    string
	// StopSeconds is how long systemd waits for the daemon to end.
	StopSeconds int
}

// serviceTemplate is a systemd *user* unit. It deliberately has no User=
// directive (a user manager already runs as the right user) and is wanted by
// default.target rather than multi-user.target, which does not exist in user
// scope.
//
// KillMode=mixed has systemd ask only the daemon to stop. With the default it
// asks every process of the service at once, and so kills the git of a sync that
// the daemon would let finish. Whatever is left once the daemon has ended, or
// after TimeoutStopSec, is killed.
//
// Logs are rotated in-process rather than by logrotate: /etc/logrotate.d is
// root-owned, and the system logrotate does not traverse home directories.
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
