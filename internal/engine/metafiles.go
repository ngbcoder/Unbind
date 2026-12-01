package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/settings"
)

// makeExtraMetaFiles writes the companion text sheet and cover image when
// ExtraMetaFiles is enabled.
func (c *Converter) makeExtraMetaFiles(book *domain.Book, s *settings.Settings) {
	if !s.ExtraMetaFiles || book.OutDirectoryLong == "" {
		return
	}
	// text sheet
	var sb strings.Builder
	sb.WriteString("Title: " + book.TitleTag() + "\n")
	sb.WriteString("Author: " + book.AuthorTag() + "\n")
	if book.ExternalMeta != nil && book.ExternalMeta.HasSeries() {
		sb.WriteString("Series: " + book.ExternalMeta.SeriesString() + "\n")
	}
	sb.WriteString("Genre: " + func() string {
		if len(book.Parts) > 0 && book.Parts[0].AaxFileItem != nil {
			return book.Parts[0].AaxFileItem.Genre
		}
		return ""
	}() + "\n")
	path := filepath.Join(book.OutDirectoryLong, "metadata.txt")
	_ = os.WriteFile(path, []byte(sb.String()), 0o644)

	// cover image
	if len(book.Parts) > 0 && book.Parts[0].AaxFileItem != nil {
		fi := book.Parts[0].AaxFileItem
		if len(fi.Cover) > 0 {
			ext := fi.CoverExt
			if ext == "" {
				ext = ".jpg"
			}
			coverPath := filepath.Join(book.OutDirectoryLong, "cover"+ext)
			_ = os.WriteFile(coverPath, fi.Cover, 0o644)
		}
	}
	_ = fmt.Sprintf
}

// copyAaxFiles archives the original .aax per EAaxCopyMode (basic).
func (c *Converter) copyAaxFiles(book *domain.Book, s *settings.Settings) {
	if s.AaxCopyMode == settings.AaxCopyModeNone || s.AaxCopyDirectory == "" {
		return
	}
	dir := s.AaxCopyDirectory
	for _, part := range book.Parts {
		if part.AaxFileItem == nil {
			continue
		}
		fi := part.AaxFileItem
		// build target path
		base := dir
		if int(s.AaxCopyMode)&4 != 0 {
			// per-author folders
			base = filepath.Join(base, fi.Author())
		}
		_ = os.MkdirAll(base, 0o755)
		name := filepath.Base(fi.FileName)
		if int(s.AaxCopyMode)&1 != 0 {
			// book first in file name
			name = book.TitleFile() + " - " + name
		}
		if int(s.AaxCopyMode)&2 != 0 {
			name = book.AuthorFile() + " - " + name
		}
		dst := filepath.Join(base, name)
		// copy
		data, err := os.ReadFile(fi.FileName)
		if err != nil {
			continue
		}
		_ = os.WriteFile(dst, data, 0o644)
	}
}
