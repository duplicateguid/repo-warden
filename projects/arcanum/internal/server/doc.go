// Package server is the daemon's HTTP and WebSocket API and serves the built
// dashboard; routes.go lists the routes.
// Background work starts with Server.startBG, never a bare go, and a change made
// for a request runs under changeContext.
// Entry points: New, Server.Handler, Server.Drain, Server.Close.
package server
