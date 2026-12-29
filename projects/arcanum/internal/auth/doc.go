// Package auth guards the dashboard's HTTP and WebSocket requests: the API token
// and the checks on the Host and Origin headers, which stop other web pages and
// rebound DNS names from reaching the daemon.
// It must not know about routes or features, and it imports no internal package.
// Entry points: GenerateToken, AuthMiddleware, HostMiddleware, OriginChecker.
package auth
