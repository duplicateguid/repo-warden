// Package terminal runs the shells behind the dashboard's browser terminal, or a
// program in place of one, on one pseudo-terminal per session, and closes idle
// ones.
// It must not handle HTTP or WebSockets; internal/server connects them.
// Entry points: NewManager, Manager.Create, Manager.CreateCommand, Manager.Get, Manager.CloseAll.
package terminal
