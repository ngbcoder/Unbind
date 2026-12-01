package app

import "testing"

func TestParseArgs(t *testing.T) {
	r := ParseArgs([]string{"file1.aax", "file2.aax", "--handoff", "unbind://add?p=foo", "--show"})
	if len(r.Files) != 2 {
		t.Fatalf("files: %v", r.Files)
	}
	if r.HandoffURI == "" {
		t.Fatal("no handoff uri")
	}
	if !r.Show {
		t.Fatal("show not set")
	}
}

func TestParseArgsURI(t *testing.T) {
	r := ParseArgs([]string{"unbind://show"})
	if r.HandoffURI == "" {
		t.Fatal("no handoff uri")
	}
}
