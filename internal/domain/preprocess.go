package domain

import (
	"strings"
	"time"

	"github.com/ngbcoder/Unbind/internal/settings"
)

// chapterNameStub extracts the leading non-numeric prefix of a chapter name,
// e.g. "Chapter 5" -> "Chapter". It is used to label the chapter prefix.
func chapterNameStub(name string) string {
	name = strings.TrimSpace(name)
	var sb strings.Builder
	for _, r := range name {
		if r >= '0' && r <= '9' {
			break
		}
		sb.WriteRune(r)
	}
	return strings.TrimSpace(sb.String())
}

// PreprocessChapters runs the fixed chapter pre-processing sequence over every
// part of the book (design §8.5).
//
// verifyAdjust reports whether chapter-mark verification is active for the
// current mode; it decides whether single mode collapses the chapters.
func (b *Book) PreprocessChapters(s *settings.Settings, convMode settings.ConvMode, verifyAdjust bool) {
	if b == nil || s == nil {
		return
	}

	shortChapter := time.Duration(s.ShortChapterSec) * time.Second
	veryShortChapter := time.Duration(s.VeryShortChapterSec) * time.Second
	totalParts := len(b.Parts)

	for i, p := range b.Parts {
		if p == nil {
			continue
		}

		// 1. ensure a chapter list exists
		if p.Chapters == nil {
			p.Chapters = []*Chapter{}
		}
		if len(p.Chapters) == 0 {
			p.Chapters = []*Chapter{NewChapterDuration(p.Duration)}
		}

		// 2. derive the chapter-name stub from the first chapter's name
		if len(p.Chapters) > 0 {
			if stub := chapterNameStub(p.Chapters[0].Name); stub != "" {
				b.ChapterNameStub = stub
			}
		}

		// 3. drop implausibly short embedded chapters
		p.PreprocessEmbeddedChapters(shortChapter, veryShortChapter, i, totalParts)

		// 4. reconcile named chapters with embedded chapters
		if p.HasNamedChapters() {
			p.PreprocessNamedChapters(shortChapter, veryShortChapter, i, totalParts)
		}

		// 5. drop a 1 ms stub at the end of the named list
		p.PreprocessLastChapterResidue()

		// 6. either collapse to a single chapter (single mode) or pad
		if convMode == settings.ConvModeSingle && !verifyAdjust {
			p.CombineChaptersSingleMode()
		} else {
			p.InsertPaddingChapters()
		}
	}
}

// PreprocessEmbeddedChapters removes chapters that are too short to be real
// content (design §8.5.2).
func (p *Part) PreprocessEmbeddedChapters(shortChapter, veryShortChapter time.Duration, partIndex, totalParts int) {
	if p == nil || len(p.Chapters) == 0 {
		return
	}

	hasNamed := p.HasNamedChapters()

	isMiddlePart := false
	if p.Book != nil && p.Book.PartsType == settings.PartsAll {
		if partIndex > 0 && partIndex < totalParts-1 {
			isMiddlePart = true
		}
	}

	n := len(p.Chapters)
	removedLast := false
	var kept []*Chapter
	for i, ch := range p.Chapters {
		remove := false
		dur := ch.Time.Duration()

		// very short, first or last chapter
		if (i == 0 || i == n-1) && veryShortChapter > 0 && dur <= veryShortChapter {
			if !hasNamed || isMiddlePart {
				remove = true
			}
		}

		// short chapter at the seam of a non-final part
		if !remove && shortChapter > 0 && p.Book != nil && p.Book.PartsType == settings.PartsAll && dur <= shortChapter {
			if partIndex < totalParts-1 && i == n-1 {
				remove = true
			}
		}

		if remove {
			if i == n-1 {
				removedLast = true
			}
			continue
		}
		kept = append(kept, ch)
	}

	if len(kept) == 0 {
		kept = p.Chapters
		removedLast = false
	}
	p.Chapters = kept
	if removedLast {
		p.ChaptersCurtailed = true
	}
}

// PreprocessNamedChapters reconciles the named chapter list with the embedded
// one (design §8.5.3).
func (p *Part) PreprocessNamedChapters(shortChapter, veryShortChapter time.Duration, partIndex, totalParts int) {
	if p == nil || !p.HasNamedChapters() {
		return
	}

	// which slice holds the embedded chapters
	var embedded *[]*Chapter
	if p.namedChaptersIn1 {
		embedded = &p.Chapters2
	} else {
		embedded = &p.Chapters
	}

	hasShort := shortChapter > 0
	hasVeryShort := veryShortChapter > 0

	isFinalPart := true
	if p.Book != nil && len(p.Book.Parts) > 0 {
		isFinalPart = (p.Book.Parts[len(p.Book.Parts)-1] == p)
	}

	if hasShort {
		named := p.NamedChapters()
		tBeg := time.Duration(0)
		tEnd := time.Duration(0)
		if len(named) > 0 {
			tBeg = named[0].Time.Begin()
			tEnd = named[len(named)-1].Time.End()
		}
		adjustNamedChaptersSlice(embedded, tBeg, tEnd, false, p)
	}

	if hasVeryShort {
		tBeg := p.BrandIntro
		tEnd := p.Duration - p.BrandOutro
		adjustNamedChaptersSlice(embedded, tBeg, tEnd, false, p)
	} else {
		adjustNamedChaptersSlice(embedded, 0, p.Duration, isFinalPart, p)
	}

	p.SwapChapters()
}

// adjustNamedChaptersSlice trims the embedded chapter list to the window
// [tBeg, tEnd] (design §8.5.3).
func adjustNamedChaptersSlice(embedded *[]*Chapter, tBeg, tEnd time.Duration, extendFinal bool, p *Part) {
	if embedded == nil {
		return
	}
	list := *embedded
	var kept []*Chapter
	for _, ch := range list {
		if ch.Time.Begin() >= tEnd {
			continue
		}
		if ch.Time.End() <= tBeg {
			continue
		}
		c := NewChapterCopy(ch, true)
		if c.Time.Begin() < tBeg {
			c.Time.SetBegin(tBeg)
		}
		if c.Time.End() > tEnd {
			c.Time.SetEnd(tEnd)
		}
		kept = append(kept, c)
	}

	if extendFinal && len(kept) > 0 && p != nil && p.Book != nil {
		parts := p.Book.Parts
		isFinal := len(parts) == 0 || parts[len(parts)-1] == p
		if isFinal {
			kept[len(kept)-1].Time.SetEnd(p.Duration)
		}
	}

	*embedded = kept
}

// PreprocessLastChapterResidue drops the trailing 1 ms stub chapter when the
// embedded data is more trustworthy (design §8.5.4).
func (p *Part) PreprocessLastChapterResidue() {
	if p == nil || !p.HasNamedChapters() {
		return
	}

	named := p.NamedChapters()
	if len(named) == 0 {
		return
	}
	lastNamed := named[len(named)-1]
	if lastNamed.Time.Duration() >= time.Second {
		return
	}

	embedded := p.EmbeddedChapters()
	if len(embedded) == 0 {
		return
	}
	lastEmbedded := embedded[len(embedded)-1]
	if lastEmbedded.Time.Duration() <= lastNamed.Time.Duration() {
		return
	}

	// drop the last named chapter from its underlying slice
	if p.namedChaptersIn1 {
		// named in Chapters
		if len(p.Chapters) > 0 {
			p.Chapters = p.Chapters[:len(p.Chapters)-1]
		}
	} else {
		// named in Chapters2
		if len(p.Chapters2) > 0 {
			p.Chapters2 = p.Chapters2[:len(p.Chapters2)-1]
		}
	}
}

// CombineChaptersSingleMode collapses the part to a single chapter spanning the
// whole (possibly trimmed) content (design §8.5.5).
func (p *Part) CombineChaptersSingleMode() {
	if p == nil {
		return
	}

	newChapter := NewChapterDuration(p.Duration)

	// embedded list is expected to be in Chapters before the swap
	p.SwapChapters()
	p.Chapters = []*Chapter{newChapter}

	if len(p.Chapters2) == 0 {
		return
	}

	newChapter.Time.SetBegin(p.Chapters2[0].Time.Begin())
	newChapter.Time.SetEnd(p.Chapters2[len(p.Chapters2)-1].Time.End())

	begin := newChapter.Time.Begin()
	for _, c := range p.Chapters2 {
		c.Time.SetBegin(c.Time.Begin() - begin)
		c.Time.SetEnd(c.Time.End() - begin)
		for i := range c.Silences {
			c.Silences[i].SetBegin(c.Silences[i].Begin() - begin)
			c.Silences[i].SetEnd(c.Silences[i].End() - begin)
		}
	}
}
