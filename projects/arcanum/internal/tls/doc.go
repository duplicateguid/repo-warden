// Package tls makes the local certificate authority and the server certificate,
// and installs the authority in the trust stores, with mkcert where it can.
// Bootstrap may prompt for sudo, so the daemon must never call it.
// Entry points: Bootstrap, EnsureCerts, InstallCATrust, IsWSL.
package tls
