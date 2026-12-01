package ui

import (
	"testing"
	"time"

	"github.com/ngbcoder/Unbind/internal/progress"
	"github.com/ngbcoder/Unbind/internal/settings"
)

func TestFilterSupportedFiles(t *testing.T) {
	in := []string{
		"/books/one.aax",
		"/books/two.AA",
		"/books/three.m4b",
		"/books/notes.txt",
		"/books/cover.jpg",
	}
	got := filterSupportedFiles(in)
	want := []string{"/books/one.aax", "/books/two.AA", "/books/three.m4b"}
	if len(got) != len(want) {
		t.Fatalf("len = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("got[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestFormatDuration(t *testing.T) {
	if got := formatDuration(45 * time.Second); got != "0m 45s" {
		t.Errorf("45s = %q, want 0m 45s", got)
	}
	if got := formatDuration(2*time.Hour + 5*time.Minute); got != "2h 05m" {
		t.Errorf("2h5m = %q, want 2h 05m", got)
	}
}

func TestThemeModeCycle(t *testing.T) {
	m := ThemeSystem
	if m.String() != "System" {
		t.Errorf("ThemeSystem = %q", m.String())
	}
	m = m.Next()
	if m != ThemeLight || m.String() != "Light" {
		t.Errorf("after 1st Next = %v (%q)", m, m.String())
	}
	m = m.Next()
	if m != ThemeDark || m.String() != "Dark" {
		t.Errorf("after 2nd Next = %v (%q)", m, m.String())
	}
	m = m.Next()
	if m != ThemeSystem {
		t.Errorf("after 3rd Next = %v, want ThemeSystem", m)
	}
}

func TestApplyProgressUpdatesBarsAndLabels(t *testing.T) {
	s := &AppState{
		phaseAcc: progress.NewAccumulator(1),
		stepAcc:  progress.NewAccumulator(1000),
		cfg:      settings.DefaultSettings(),
	}

	s.applyProgress(progress.Message{
		AddTotalWeightedPhases: progress.Uint(4),
		AddTotalSteps:          progress.Int(2),
	})
	s.applyProgress(progress.Message{
		IncWeightedPhases: progress.Uint(2),
		IncSteps:          progress.Uint(1),
		Info: &progress.Info{
			Book:     "Mistborn",
			Phase:    progress.PhaseTranscoding,
			Chapter:  progress.Uint(3),
			Chapters: progress.Uint(10),
		},
	})

	if s.phaseFrac != 0.5 {
		t.Errorf("phaseFrac = %v, want 0.5", s.phaseFrac)
	}
	if s.stepFrac != 0.5 {
		t.Errorf("stepFrac = %v, want 0.5", s.stepFrac)
	}
	if s.phaseLabel != "Transcoding" {
		t.Errorf("phaseLabel = %q, want Transcoding", s.phaseLabel)
	}
	if s.stepLabel != "Chapter 3 / 10" {
		t.Errorf("stepLabel = %q, want Chapter 3 / 10", s.stepLabel)
	}
	if s.status != "Converting: Mistborn" {
		t.Errorf("status = %q, want Converting: Mistborn", s.status)
	}
}

func TestFormatSummary(t *testing.T) {
	cfg := settings.DefaultSettings()
	cfg.ConvFormat = settings.ConvFormatMP4
	cfg.M4B = true
	cfg.ConvMode = settings.ConvModeChapters
	s := &AppState{cfg: cfg}
	if got := s.formatSummary(); got != "M4B · One file per chapter" && got != "M4B · Chapters" {
		t.Errorf("formatSummary = %q", got)
	}
}
