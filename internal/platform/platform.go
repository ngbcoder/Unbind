// Package platform collects the operating-system specific primitives that the
// rest of the application needs: the configuration directory, long-path
// prefixing, single-instance locking and the handoff endpoint.
package platform

import "net"

// HandoffEndpoint returns the address at which the single-instance handoff
// channel listens.
func HandoffEndpoint() string { return handoffEndpoint() }

// ConfigDir returns the directory that holds the application configuration.
func ConfigDir() string { return configDir() }

// LongPath prefixes a path so that it can exceed MAX_PATH on Windows. On
// Unix systems the path is returned unchanged.
func LongPath(p string) string { return longPath(p) }

// UnlockFunc releases a single-instance lock.
type UnlockFunc func()

// AcquireSingleInstance acquires the single-instance lock.
func AcquireSingleInstance(name string) (UnlockFunc, error) {
	return acquireSingleInstance(name)
}

// HandoffListen opens the handoff transport for listening.
func HandoffListen() (net.Listener, error) { return handoffListen() }

// HandoffDial connects to the handoff transport.
func HandoffDial() (net.Conn, error) { return handoffDial() }

// ProcessCPUUsage returns the current process CPU usage percentage. Stub.
func ProcessCPUUsage() float64 { return processCPUUsage() }

// RegisterFileAssociations registers .aax/.aa file associations. No-op on
// non-Windows platforms for now.
func RegisterFileAssociations() error { return registerFileAssociations() }

// RegisterProtocolHandler registers the unbind:// protocol handler. No-op on
// non-Windows platforms for now.
func RegisterProtocolHandler() error { return registerProtocolHandler() }
