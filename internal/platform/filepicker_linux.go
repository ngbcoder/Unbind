//go:build linux

package platform

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// dialogHelper is a command-line file picker available on the desktop.
type dialogHelper int

const (
	dialogNone dialogHelper = iota
	dialogZenity
	dialogKdialog
	dialogYad
)

// detectDialogHelper mirrors the desktop's own preference order. GOUI uses the
// same order but builds invalid kdialog arguments, hence this implementation.
func detectDialogHelper() (dialogHelper, string) {
	desktop := os.Getenv("XDG_CURRENT_DESKTOP")
	session := os.Getenv("DESKTOP_SESSION")

	if strings.Contains(desktop, "KDE") || strings.Contains(session, "plasma") {
		if p, err := exec.LookPath("kdialog"); err == nil {
			return dialogKdialog, p
		}
	}
	if p, err := exec.LookPath("zenity"); err == nil {
		return dialogZenity, p
	}
	if p, err := exec.LookPath("yad"); err == nil {
		return dialogYad, p
	}
	if p, err := exec.LookPath("kdialog"); err == nil {
		return dialogKdialog, p
	}
	return dialogNone, ""
}

func fileFilterName(extensions []string) string {
	patterns := make([]string, 0, len(extensions))
	for _, ext := range extensions {
		patterns = append(patterns, "*"+ext)
	}
	return strings.Join(patterns, " ")
}

// fileDialogArgs builds correct arguments for each helper. In particular,
// kdialog takes its filter as a positional argument, not as "--filter".
func fileDialogArgs(helper dialogHelper, title string, extensions []string) []string {
	filter := fileFilterName(extensions)
	switch helper {
	case dialogKdialog:
		args := []string{"--getopenfilename"}
		if title != "" {
			args = append(args, "--title", title)
		}
		args = append(args, "--multiple", "--separate-output")
		args = append(args, "/")
		if filter != "" {
			args = append(args, filter)
		}
		return args
	case dialogZenity, dialogYad:
		args := []string{"--file-selection"}
		if title != "" {
			args = append(args, "--title="+title)
		}
		args = append(args, "--multiple", "--separator=\n")
		if filter != "" {
			args = append(args, "--file-filter=Audible files|"+filter)
		}
		return args
	}
	return nil
}

func parseDialogOutput(output string) []string {
	var paths []string
	for _, line := range strings.Split(output, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			paths = append(paths, line)
		}
	}
	return paths
}

func pickFiles(title string, extensions []string) ([]string, error) {
	helper, name := detectDialogHelper()
	if helper == dialogNone {
		return nil, errors.New("no file dialog helper found; install zenity, yad or kdialog")
	}

	output, err := exec.Command(name, fileDialogArgs(helper, title, extensions)...).Output()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) && exitErr.ExitCode() == 1 {
			return nil, ErrDialogCancelled
		}
		return nil, fmt.Errorf("file dialog failed: %w", err)
	}
	return parseDialogOutput(string(output)), nil
}
