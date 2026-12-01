//go:build linux

package platform

import (
	"reflect"
	"strings"
	"testing"
)

func TestKdialogArgsUsePositionalFilter(t *testing.T) {
	args := fileDialogArgs(dialogKdialog, "Select Audible files", []string{".aax", ".aa"})
	want := []string{
		"--getopenfilename",
		"--title", "Select Audible files",
		"--multiple", "--separate-output",
		"/", "*.aax *.aa",
	}
	if !reflect.DeepEqual(args, want) {
		t.Fatalf("args = %q, want %q", args, want)
	}
	for _, arg := range args {
		if arg == "--filter" || strings.HasPrefix(arg, "--filter=") {
			t.Fatalf("kdialog does not support %q", arg)
		}
	}
}

func TestZenityArgsCarryFilterAndSeparator(t *testing.T) {
	args := fileDialogArgs(dialogZenity, "Select Audible files", []string{".aax", ".aa"})
	joined := strings.Join(args, "\x00")
	for _, want := range []string{
		"--file-selection",
		"--title=Select Audible files",
		"--multiple",
		"--separator=\n",
		"--file-filter=Audible files|*.aax *.aa",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("args %q do not contain %q", args, want)
		}
	}
}

func TestParseDialogOutput(t *testing.T) {
	got := parseDialogOutput("/tmp/a.aax\n/tmp/b.aa\n\n")
	want := []string{"/tmp/a.aax", "/tmp/b.aa"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseDialogOutput = %q, want %q", got, want)
	}
	if got := parseDialogOutput(""); got != nil {
		t.Fatalf("parseDialogOutput(\"\") = %q, want nil", got)
	}
}
