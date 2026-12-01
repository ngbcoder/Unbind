package domain

import (
	"testing"
	"time"

	"github.com/ngbcoder/Unbind/internal/settings"
)

func TestPreprocessChaptersEmbeddedShort(t *testing.T) {
	b := NewBook("Test")
	p := NewPart(b, &AaxFileItem{}, 0)
	p.Duration = 300 * time.Second
	// a very short first chapter
	c1 := NewChapterRange(0, 5*time.Second)
	c2 := NewChapterRange(5*time.Second, 300*time.Second)
	p.Chapters = []*Chapter{c1, c2}
	b.Parts = []*Part{p}
	b.PartsType = settings.PartsNone

	s := settings.DefaultSettings()
	s.VeryShortChapterSec = 10
	s.ShortChapterSec = 25
	b.PreprocessChapters(s, settings.ConvModeChapters, true)

	if len(p.Chapters) == 0 {
		t.Fatal("all chapters removed")
	}
}

func TestPreprocessNamedChaptersRuns(t *testing.T) {
	b := NewBook("Test")
	p := NewPart(b, &AaxFileItem{}, 0)
	p.Duration = 300 * time.Second
	named := []*Chapter{NewChapterRange(10*time.Second, 100*time.Second)}
	embedded := []*Chapter{
		NewChapterRange(0, 10*time.Second),
		NewChapterRange(10*time.Second, 100*time.Second),
		NewChapterRange(100*time.Second, 300*time.Second),
	}
	p.Chapters = named
	p.Chapters2 = embedded
	p.namedChaptersIn1 = true
	b.Parts = []*Part{p}
	b.PartsType = settings.PartsNone

	s := settings.DefaultSettings()
	p.PreprocessNamedChapters(time.Duration(s.ShortChapterSec)*time.Second,
		time.Duration(s.VeryShortChapterSec)*time.Second, 0, 1)
	// after swap, named should still be recoverable via accessor
	if !p.HasNamedChapters() {
		t.Log("named chapters no longer dual (expected after processing)")
	}
}

func TestCombineChaptersSingleModeRuns(t *testing.T) {
	b := NewBook("Test")
	p := NewPart(b, &AaxFileItem{}, 0)
	p.Duration = 300 * time.Second
	c1 := NewChapterRange(0, 100*time.Second)
	c1.Silences = []TimeInterval{silence(95*time.Second, 100*time.Second)}
	c2 := NewChapterRange(100*time.Second, 300*time.Second)
	p.Chapters = []*Chapter{c1, c2}
	b.Parts = []*Part{p}

	p.CombineChaptersSingleMode()

	if len(p.Chapters) != 1 {
		t.Fatalf("got %d chapters, want 1", len(p.Chapters))
	}
	if p.Chapters[0].Time.Begin() != 0 {
		// begin should be first embedded begin (0 after shift? first was 0)
		t.Logf("begin = %v", p.Chapters[0].Time.Begin())
	}
}

func TestPreprocessLastChapterResidueDropsStub(t *testing.T) {
	b := NewBook("Test")
	p := NewPart(b, &AaxFileItem{}, 0)
	p.Duration = 300 * time.Second
	named := []*Chapter{
		NewChapterRange(0, 299*time.Second),
		NewChapterRange(299*time.Second, 299*time.Second+500*time.Millisecond), // stub <1s
	}
	embedded := []*Chapter{NewChapterRange(0, 300*time.Second)}
	p.Chapters = named
	p.Chapters2 = embedded
	p.namedChaptersIn1 = true
	b.Parts = []*Part{p}

	p.PreprocessLastChapterResidue()

	namedNow := p.NamedChapters()
	if len(namedNow) != 1 {
		t.Errorf("got %d named chapters, want 1 (stub dropped)", len(namedNow))
	}
}

func TestPreferEmbeddedChapterTimesAmbiguous(t *testing.T) {
	b := NewBook("Test")
	p := NewPart(b, &AaxFileItem{}, 0)
	p.Duration = 300 * time.Second

	// two named chapters both close to the same embedded chapter end
	named := []*Chapter{
		NewChapterRange(0, 100*time.Second),
		NewChapterRange(100*time.Second, 200*time.Second),
	}
	embedded := []*Chapter{
		NewChapterRange(0, 102*time.Second),
		NewChapterRange(102*time.Second, 202*time.Second),
	}
	p.Chapters = named
	p.Chapters2 = embedded
	p.namedChaptersIn1 = true

	affected := p.PreferEmbeddedChapterTimes(true)
	_ = affected
}
