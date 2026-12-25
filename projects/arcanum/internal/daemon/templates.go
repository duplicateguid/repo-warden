package daemon

type serviceData struct {
	BinaryPath string
	Home       string
	EnvFile    string
}

// serviceTemplate is a systemd *user* unit. It deliberately has no User=
// directive (a user manager already runs as the right user) and is wanted by
// default.target rather than multi-user.target, which does not exist in user
// scope.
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
Environment=HOME={{.Home}}
EnvironmentFile=-{{.EnvFile}}

[Install]
WantedBy=default.target
`
