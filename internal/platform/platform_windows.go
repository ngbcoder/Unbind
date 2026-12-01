//go:build windows

package platform

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
)

func handoffEndpoint() string {
	return `\\.\pipe\Unbind.handoff`
}

func configDir() string {
	if v := os.Getenv("LOCALAPPDATA"); v != "" {
		return filepath.Join(v, "audiamus", "Unbind")
	}
	return filepath.Join(os.TempDir(), "unbind")
}

func longPath(p string) string {
	if p == "" {
		return p
	}
	if len(p) < 240 {
		return p
	}
	// UNC long path prefix
	if len(p) >= 2 && p[1] == ':' {
		return `\\?\` + p
	}
	return `\\?\UNC\` + p[2:]
}

func acquireSingleInstance(name string) (UnlockFunc, error) {
	dir := os.TempDir()
	lockPath := filepath.Join(dir, name+".lock")
	f, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return nil, fmt.Errorf("another instance is running: %w", err)
	}
	return func() { f.Close(); os.Remove(lockPath) }, nil
}

func registerFileAssociations() error { return nil }
func registerProtocolHandler() error  { return nil }

const handoffPort = "127.0.0.1:47832"

func handoffListen() (net.Listener, error) {
	return net.Listen("tcp", handoffPort)
}

func handoffDial() (net.Conn, error) {
	return net.Dial("tcp", handoffPort)
}
func processCPUUsage() float64 { return 0 }
