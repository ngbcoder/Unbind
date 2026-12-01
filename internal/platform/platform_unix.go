//go:build linux || darwin

package platform

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
)

func handoffEndpoint() string {
	if runtime.GOOS == "darwin" {
		return filepath.Join(os.TempDir(), "unbind.handoff.sock")
	}
	// XDG runtime dir
	if v := os.Getenv("XDG_RUNTIME_DIR"); v != "" {
		return filepath.Join(v, "unbind.handoff.sock")
	}
	return filepath.Join(os.TempDir(), "unbind.handoff.sock")
}

func configDir() string {
	if runtime.GOOS == "darwin" {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, "Library", "Application Support", "audiamus", "Unbind")
	}
	// XDG
	if v := os.Getenv("XDG_CONFIG_HOME"); v != "" {
		return filepath.Join(v, "audiamus", "Unbind")
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, ".config", "audiamus", "Unbind")
}

func longPath(p string) string {
	return p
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

func registerFileAssociations() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := `[Desktop Entry]
Type=Application
Name=Unbind
Exec=unbind %f
MimeType=audio/x-aax;audio/audible;
Categories=AudioVideo;Audio;
`
	path := filepath.Join(dir, "unbind.desktop")
	return os.WriteFile(path, []byte(content), 0o644)
}

func registerProtocolHandler() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(home, ".local", "share", "applications")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	content := `[Desktop Entry]
Type=Application
Name=Unbind
Exec=unbind %u
MimeType=x-scheme-handler/unbind;
Categories=AudioVideo;Audio;
`
	path := filepath.Join(dir, "unbind-protocol.desktop")
	return os.WriteFile(path, []byte(content), 0o644)
}

const handoffPort = "127.0.0.1:47832"

func handoffListen() (net.Listener, error) {
	return net.Listen("tcp", handoffPort)
}

func handoffDial() (net.Conn, error) {
	return net.Dial("tcp", handoffPort)
}
func processCPUUsage() float64 { return 0 }
