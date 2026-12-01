// Package app handles the command-line entry point, single-instance
// arbitration and the handoff of requests to a running instance.
package app

import (
	"fmt"
	"net"
	"os"
	"strings"

	"github.com/ngbcoder/Unbind/internal/handoff"
	"github.com/ngbcoder/Unbind/internal/platform"
)

// ParsedArgs is the result of parsing the command line.
type ParsedArgs struct {
	// Files are the positional file arguments.
	Files []string
	// HandoffURI is a handoff URI passed via --handoff or as a positional URI.
	HandoffURI string
	// Show requests that the running instance be brought to the front.
	Show bool
}

// ParseArgs parses the command line.
func ParseArgs(args []string) ParsedArgs {
	var res ParsedArgs
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--handoff" && i+1 < len(args) {
			res.HandoffURI = args[i+1]
			i++
			continue
		}
		if strings.HasPrefix(a, "--handoff=") {
			res.HandoffURI = strings.TrimPrefix(a, "--handoff=")
			continue
		}
		if a == "--show" {
			res.Show = true
			continue
		}
		if strings.HasPrefix(a, "-") {
			continue
		}
		if handoff.IsURI(a) {
			res.HandoffURI = a
			continue
		}
		res.Files = append(res.Files, a)
	}
	return res
}

// SingleInstanceResult describes the outcome of the single-instance check.
type SingleInstanceResult struct {
	IsPrimary bool
	Unlock    platform.UnlockFunc
}

// AcquireSingleInstance wraps platform.AcquireSingleInstance.
func AcquireSingleInstance(name string) (SingleInstanceResult, error) {
	unlock, err := platform.AcquireSingleInstance(name)
	if err != nil {
		return SingleInstanceResult{IsPrimary: false}, err
	}
	return SingleInstanceResult{IsPrimary: true, Unlock: unlock}, nil
}

// ForwardHandoff sends a handoff URI to the running instance.
func ForwardHandoff(uri string) error {
	return platform.SendHandoffMessage(uri)
}

// ListenAndServeHandoff listens for handoff connections and dispatches URIs
// to the handler. It blocks until the listener is closed.
func ListenAndServeHandoff(handler func(string)) error {
	ln, err := platform.HandoffListen()
	if err != nil {
		return err
	}
	defer ln.Close()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return err
		}
		go func(c net.Conn) {
			defer c.Close()
			msg, err := platform.ReceiveHandoffMessage(c)
			if err != nil {
				return
			}
			handler(msg)
		}(conn)
	}
}

var _ = fmt.Sprintf
var _ = os.Args
var _ = handoff.IsURI
