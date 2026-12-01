// Package engine implements the conversion pipeline.
//
// It is the Go port of AaxAudioConverterLib.AaxAudioConverter. The pipeline
// takes a flat list of input files, groups them into books, verifies the
// activation code, preprocesses the chapters, prepares the track list for the
// selected mode, transcodes every track through FFmpeg, writes the tags and
// emits the playlist and the companion files.
package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"unicode"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/naming"
	"github.com/ngbcoder/Unbind/internal/progress"
	"github.com/ngbcoder/Unbind/internal/settings"
	"github.com/ngbcoder/Unbind/internal/util"
)

// Interactor is how the engine asks the user questions from a worker thread.
type Interactor interface {
	// AskFolderConflict is called when the target folder is not empty.
	// It returns true to overwrite, false to create a new folder, nil to skip.
	AskFolderConflict(dir string) *bool
	// AskActivationCode is called when no activation code works. It returns
	// true when the user supplied a new code.
	AskActivationCode(part *domain.Part) bool
}

// Converter is the conversion orchestrator.
type Converter struct {
	Settings  *settings.Settings
	Resources *naming.Resources
	TempDir   string

	// FileErrors accumulates per-file errors.
	FileErrors []error
	mu         sync.Mutex

	// activation lock so parallel books do not each pop a dialog.
	activationMu sync.Mutex

	// apply-to-all state for the folder conflict.
	folderConflictAsked bool
	folderConflictAns   *bool
}

// New returns a new converter.
func New(s *settings.Settings, res *naming.Resources, tempDir string) *Converter {
	return &Converter{Settings: s, Resources: res, TempDir: tempDir}
}

// progressFunc is the progress callback signature.
type progressFunc func(progress.Message)

func (c *Converter) report(p progressFunc, m progress.Message) {
	if p != nil {
		p(m)
	}
}

// Convert runs the whole pipeline.
func (c *Converter) Convert(ctx context.Context, files []*domain.AaxFileItem, p progressFunc, interactor Interactor) error {
	if c.Settings == nil {
		return fmt.Errorf("no settings")
	}
	s := c.Settings

	// temp directory
	if c.TempDir == "" {
		c.TempDir = filepath.Join(os.TempDir(), "unbind_tmp")
	}
	_ = os.MkdirAll(c.TempDir, 0o755)

	// group files into books
	books := c.groupFiles(files, s)
	if len(books) == 0 {
		return nil
	}

	c.report(p, progress.Message{Reset: true})

	// parallel over books
	dop := c.bookDOP(s)
	errg := &errGroup{limit: dop}
	for _, b := range books {
		book := b
		errg.go_(func() error {
			return c.convertBook(ctx, book, s, p, interactor)
		})
	}
	err := errg.wait()
	// cleanup temp
	c.cleanTemp()
	return err
}

// errGroup is a tiny bounded errgroup to avoid import cycle issues.
type errGroup struct {
	limit int
	sem   chan struct{}
	mu    sync.Mutex
	errs  []error
	wg    sync.WaitGroup
}

func (g *errGroup) go_(fn func() error) {
	if g.limit <= 0 {
		g.limit = 1
	}
	g.sem = make(chan struct{}, g.limit)
	g.sem <- struct{}{}
	g.wg.Add(1)
	go func() {
		defer func() { <-g.sem; g.wg.Done() }()
		if err := fn(); err != nil {
			g.mu.Lock()
			g.errs = append(g.errs, err)
			g.mu.Unlock()
		}
	}()
}

func (g *errGroup) wait() error {
	g.wg.Wait()
	if len(g.errs) > 0 {
		return g.errs[0]
	}
	return nil
}

func (c *Converter) bookDOP(s *settings.Settings) int {
	if s.NonParallel {
		return 1
	}
	if s.ConvMode == settings.ConvModeSingle {
		return 4
	}
	return 2
}

// groupFiles groups input files into books by sorting title.
func (c *Converter) groupFiles(files []*domain.AaxFileItem, s *settings.Settings) []*domain.Book {
	partRe := c.partRegex(s)
	var books []*domain.Book
	var current *domain.Book

	flush := func() {
		if current != nil {
			books = append(books, current)
			current = nil
		}
	}

	for _, fi := range files {
		title := fi.BookTitle
		if m := partRe.FindStringSubmatch(title); m != nil {
			sortingTitle := c.cleanSortingTitle(m[1])
			partNo, _ := strconv.Atoi(m[4])
			partStub := m[3]
			if current == nil || current.SortingTitle != sortingTitle {
				flush()
				current = domain.NewBook(sortingTitle)
				current.PartNameStub = partStub
			}
			current.AddPart(fi, partNo)
		} else {
			flush()
			b := domain.NewBook(title)
			b.AddPart(fi, 0)
			books = append(books, b)
		}
	}
	flush()
	return books
}

func (c *Converter) cleanSortingTitle(t string) string {
	t = strings.ReplaceAll(t, "  ", " ")
	t = strings.ReplaceAll(t, " :", ":")
	return strings.TrimSpace(t)
}

func (c *Converter) partRegex(s *settings.Settings) *regexp.Regexp {
	names := []string{"Part"}
	if strings.TrimSpace(s.PartName) != "" {
		names = append(names, s.PartName)
	}
	for _, n := range util.SplitTrim(s.PartNames, ',', ';') {
		names = append(names, n)
	}
	// localized defaults
	if c.Resources != nil {
		// PartNamePrefixStandard already "Part" usually; keep
	}
	// de-dup and filter non-word
	seen := map[string]bool{}
	var parts []string
	for _, n := range names {
		n = strings.TrimSpace(n)
		if n == "" || seen[n] {
			continue
		}
		// skip names with non-word chars that would break regex
		if !isWordName(n) {
			continue
		}
		seen[n] = true
		parts = append(parts, regexp.QuoteMeta(n))
	}
	if len(parts) == 0 {
		parts = []string{"Part"}
	}
	pattern := `^(.*)\s+((` + strings.Join(parts, "|") + `)\s+(\d+))`
	re, err := regexp.Compile("(?i)" + pattern)
	if err != nil {
		re = regexp.MustCompile(`(?i)^(.*)\s+((Part)\s+(\d+))`)
	}
	return re
}

func isWordName(s string) bool {
	for _, r := range s {
		if !(r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')) {
			// allow unicode letters
			if !unicode.IsLetter(r) {
				return false
			}
		}
	}
	return true
}

// util.IsLetter helper? check
// We'll add locally.
func (c *Converter) cleanTemp() {
	entries, _ := os.ReadDir(c.TempDir)
	for _, e := range entries {
		_ = os.RemoveAll(filepath.Join(c.TempDir, e.Name()))
	}
}

// verifyAdjustChapterMarks flag for a mode.
func verifyAdjustForMode(s *settings.Settings, mode settings.ConvMode) bool {
	switch s.VerifyAdjustChapterMarks {
	case settings.VerifyAdjustChapterMarksNo:
		return false
	case settings.VerifyAdjustChapterMarksSplitChapterOrTimeMode:
		return mode == settings.ConvModeSplitChapters || mode == settings.ConvModeSplitTime
	case settings.VerifyAdjustChapterMarksAllModes:
		return true
	}
	return false
}

// useEmbeddedTimes
func useEmbeddedTimes(s *settings.Settings) bool {
	return s.UseEmbeddedChapterTimes()
}
