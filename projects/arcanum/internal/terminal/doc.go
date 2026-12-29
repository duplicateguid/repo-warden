// Package terminal runs the shells behind the dashboard's browser terminal, one
// pseudo-terminal per session, and closes idle ones.
// It must not handle HTTP or WebSockets; internal/server connects them.
// Entry points: NewManager, Manager.Create, Manager.Get, Manager.CloseAll.
package terminal
