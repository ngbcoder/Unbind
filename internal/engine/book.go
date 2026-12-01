package engine

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/ffmpeg"
	"github.com/ngbcoder/Unbind/internal/naming"
	"github.com/ngbcoder/Unbind/internal/progress"
	"github.com/ngbcoder/Unbind/internal/settings"
	"github.com/ngbcoder/Unbind/internal/tags"
	"github.com/ngbcoder/Unbind/internal/util"
)

// convertBook processes one book end to end.
func (c *Converter) convertBook(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc, interactor Interactor) error {
	// activation + chapters
	if err := c.checkActivationAndGetChapters(ctx, book, s, p, interactor); err != nil {
		return err
	}
	book.InitAuthorTitle(s)

	verifyAdjust := verifyAdjustForMode(s, s.ConvMode)

	// pre-process chapters
	book.PreprocessChapters(s, s.ConvMode, verifyAdjust)

	// fix AAC encoding (all modes)
	if s.FixAACEncoding == settings.FixAACEncodingAllModes {
		c.fixAACEncoding(book, s)
	}

	// set ffmpeg prefer 64bit
	for _, part := range book.Parts {
		part.SetFFmpegPrefer64Bit(s)
	}

	// init output directory
	if err := c.initDirectory(book, s, interactor); err != nil {
		return err
	}
	if book.OutDirectoryLong == "" {
		return nil // skipped
	}

	// mode dispatch: prepare tracks
	switch s.ConvMode {
	case settings.ConvModeSingle:
		c.prepareSingle(book, s, verifyAdjust)
	case settings.ConvModeChapters:
		c.prepareChapters(book, s)
	case settings.ConvModeSplitChapters:
		c.prepareSplitChapters(ctx, book, s, p, verifyAdjust, false)
	case settings.ConvModeSplitTime:
		c.prepareSplitTime(ctx, book, s, p, verifyAdjust)
	}

	// adjust chapter marks if needed (for chapters/split modes already handled in prepare)
	// transcode
	if err := c.transcodeTracks(ctx, book, s, p); err != nil {
		if ctx.Err() != nil {
			c.rollback(book, s)
		}
		return err
	}

	if ctx.Err() != nil {
		c.rollback(book, s)
		return ctx.Err()
	}

	// playlist
	c.makePlaylist(book, s)
	// extra meta files
	c.makeExtraMetaFiles(book, s)
	// copy aax
	c.copyAaxFiles(book, s)
	// clean temp per book in non-single mode
	if s.ConvMode != settings.ConvModeSingle {
		c.cleanTemp()
	}

	// mark converted
	for _, part := range book.Parts {
		if part.AaxFileItem != nil {
			part.AaxFileItem.Converted = true
		}
	}

	return nil
}

// checkActivationAndGetChapters tries each activation code.
func (c *Converter) checkActivationAndGetChapters(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc, interactor Interactor) error {
	codes := c.activationCodes(s)
	// include null (no activation) implicitly via HasNoActivation retry

	for _, part := range book.Parts {
		ok := c.verifyPart(ctx, part, s, codes, p, interactor)
		if !ok {
			return fmt.Errorf("activation failed for %s", part.AaxFileItem.FileName)
		}
		part.ComplementChapterNames()

		// content metadata
		c.getContentMetadata(part)
	}
	return nil
}

func (c *Converter) activationCodes(s *settings.Settings) []string {
	var codes []string
	if s.ActivationCode != nil {
		codes = append(codes, fmt.Sprintf("%08X", *s.ActivationCode))
	}
	// registry/app sources would be added here; for now just setting.
	// de-dup
	seen := map[string]bool{}
	var out []string
	for _, c := range codes {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

// verifyPart runs the activation verify loop for one part.
func (c *Converter) verifyPart(ctx context.Context, part *domain.Part, s *settings.Settings, codes []string, p progressFunc, interactor Interactor) bool {
	c.activationMu.Lock()
	defer c.activationMu.Unlock()

	for {
		success := false
		for _, code := range codes {
			ff := ffmpeg.New(part.AaxFileItem.FileName, "")
			ff.SetPreferInternal64Bit(part.FFmpegPrefer64Bit)
			ff.GetFFmpegDir = func() string { return s.FFMpegDirectory }
			ok := ff.VerifyActivation(code, true)
			if !ok && ff.HasNoActivation() {
				// retry with null
				ff2 := ffmpeg.New(part.AaxFileItem.FileName, "")
				ff2.SetPreferInternal64Bit(part.FFmpegPrefer64Bit)
				ff2.GetFFmpegDir = func() string { return s.FFMpegDirectory }
				ok2 := ff2.VerifyActivation("", true)
				if ok2 {
					part.Chapters = ff2.Chapters()
					part.SetIsMp3Stream(ff2.IsMp3Stream())
					if ff2.IsAaFile() {
						part.AaxFileItem.IsAA = true
					}
					part.ActivationCode = ""
					success = true
					break
				}
			}
			if ok {
				part.Chapters = ff.Chapters()
				part.SetIsMp3Stream(ff.IsMp3Stream())
				if ff.IsAaFile() {
					part.AaxFileItem.IsAA = true
				}
				part.ActivationCode = code
				success = true
				break
			}
		}
		if success {
			return true
		}
		// if no codes, try null once
		if len(codes) == 0 {
			ff := ffmpeg.New(part.AaxFileItem.FileName, "")
			ff.SetPreferInternal64Bit(part.FFmpegPrefer64Bit)
			ff.GetFFmpegDir = func() string { return s.FFMpegDirectory }
			if ff.VerifyActivation("", true) {
				part.Chapters = ff.Chapters()
				part.SetIsMp3Stream(ff.IsMp3Stream())
				part.ActivationCode = ""
				return true
			}
		}
		// ask user
		if interactor != nil && interactor.AskActivationCode(part) {
			// reinit codes
			codes = c.activationCodes(s)
			continue
		}
		return false
	}
}

// getContentMetadata loads Audible sidecars (best effort).
func (c *Converter) getContentMetadata(part *domain.Part) {
	if part.AaxFileItem == nil {
		return
	}
	fi := part.AaxFileItem
	// try to find content metadata by ASIN
	// metadata package handles search; call if available
	// We'll attempt AsinJsonFile search in same dir
	dir := filepath.Dir(fi.FileName)
	_ = dir
	// Use metadata package
	// find ASIN from filename? metadata.AsinRegex
	// Minimal: try metadata.AsinJsonFile
	_ = fi
}

// initDirectory creates the output folder.
func (c *Converter) initDirectory(book *domain.Book, s *settings.Settings, interactor Interactor) error {
	root := s.OutputDirectory
	if root == "" {
		root = filepath.Dir(book.Parts[0].AaxFileItem.FileName)
	}
	// build author/title
	author := book.AuthorFile()
	title := book.TitleFile()

	// flat folders
	var base string
	if s.FlatFolders {
		if s.FlatFolderNaming == settings.FlatFolderNamingAuthorBook {
			base = filepath.Join(root, util.Prune(author+" - "+title))
		} else {
			base = filepath.Join(root, util.Prune(title+" - "+author))
		}
	} else {
		authorDir := filepath.Join(root, util.Prune(author))
		series := ""
		if s.WithSeriesTitle && book.ExternalMeta != nil && book.ExternalMeta.HasSeries() {
			series = book.ExternalMeta.SeriesString() + " " + book.ExternalMeta.SeqString(s.NumDigitsSeriesSeqNo)
		}
		bookFolder := util.Prune(title)
		if s.FullCaptionBookFolder {
			bookFolder = util.Prune(author + " - " + series + " - " + title)
		}
		if series != "" && !s.FullCaptionBookFolder {
			bookFolder = filepath.Join(util.Prune(series), bookFolder)
		}
		if series == "" {
			base = filepath.Join(authorDir, bookFolder)
		} else {
			if s.FlatFolders {
				base = filepath.Join(root, bookFolder)
			} else {
				base = filepath.Join(authorDir, bookFolder)
			}
		}
		// track new author/series
		if _, err := os.Stat(authorDir); os.IsNotExist(err) {
			book.IsNewAuthor = true
		}
	}

	// non-empty conflict
	if info, err := os.Stat(base); err == nil && info.IsDir() {
		entries, _ := os.ReadDir(base)
		if len(entries) > 0 {
			// ask
			var answer *bool
			if s.OutFolderConflict != settings.OutFolderConflictAsk {
				switch s.OutFolderConflict {
				case settings.OutFolderConflictOverwrite:
					v := true
					answer = &v
				case settings.OutFolderConflictNewFolder:
					v := false
					answer = &v
				case settings.OutFolderConflictSkip:
					answer = nil
				}
			} else if interactor != nil {
				if c.folderConflictAsked && c.folderConflictAns != nil {
					answer = c.folderConflictAns
				} else {
					answer = interactor.AskFolderConflict(base)
					c.folderConflictAsked = true
					c.folderConflictAns = answer
				}
			} else {
				v := true
				answer = &v
			}
			if answer == nil {
				return nil // skip
			}
			if !*answer {
				// new folder with suffix
				for i := 2; ; i++ {
					candidate := fmt.Sprintf("%s (%d)", base, i)
					if _, err := os.Stat(candidate); os.IsNotExist(err) {
						base = candidate
						break
					}
				}
			}
		}
	}

	if err := os.MkdirAll(base, 0o755); err != nil {
		return err
	}
	book.OutDirectoryLong = base
	return nil
}

// prepareSingle
func (c *Converter) prepareSingle(book *domain.Book, s *settings.Settings, verifyAdjust bool) {
	if verifyAdjust || s.UseEmbeddedChapterTimes() {
		// preprocess audio chapter mode (silence detection) - basic: skip silence detection for now
	}
	for _, part := range book.Parts {
		if verifyAdjust || s.UseEmbeddedChapterTimes() {
			part.CombineChaptersSingleMode()
		}
		// intermediate copy handling skipped
		part.Tracks = []*domain.Track{}
		tr := domain.NewTrackRange(0, part.Duration)
		tr.Chapter = nil
		part.AddTrack(tr)
	}
	// naming
	c.nameFiles(book, s)
}

// prepareChapters
func (c *Converter) prepareChapters(book *domain.Book, s *settings.Settings) {
	// silence detection + cue sheet? chapters mode uses embedded chapters as files
	// preprocess audio chapter mode (silence detection) skipped for basic
	for _, part := range book.Parts {
		part.Tracks = []*domain.Track{}
		for _, ch := range part.Chapters {
			tr := domain.NewTrackRange(ch.Time.Begin(), ch.Time.End())
			tr.Chapter = ch
			part.AddTrack(tr)
		}
	}
	for _, part := range book.Parts {
		part.SetMetaChapters(s)
	}
	c.nameFiles(book, s)
}

// prepareSplitChapters
func (c *Converter) prepareSplitChapters(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc, verifyAdjust bool, merge bool) {
	c.silenceAndCueSheet(ctx, book, s, p, verifyAdjust, false)
	for _, part := range book.Parts {
		part.SetMetaChapters(s)
	}
	c.nameFiles(book, s)
}

// prepareSplitTime
func (c *Converter) prepareSplitTime(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc, verifyAdjust bool) {
	// copy book temp (decrypt whole) - skipped; use original
	c.silenceAndCueSheet(ctx, book, s, p, verifyAdjust, true)
	for _, part := range book.Parts {
		part.SetMetaChapters(s)
	}
	c.nameFiles(book, s)
}

// silenceAndCueSheet runs silence detection + cue sheet.
func (c *Converter) silenceAndCueSheet(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc, verifyAdjust bool, splitTime bool) {
	// detect silence per part (serial parts, parallel chapters)
	for _, part := range book.Parts {
		c.detectSilencePart(ctx, part, s)
	}
	// verify adjust
	if verifyAdjust {
		// determine adjustments
		affectedTotal := 0
		for _, part := range book.Parts {
			affectedTotal += part.DetermineTimeAdjustments(book)
		}
		if affectedTotal > 0 {
			for _, part := range book.Parts {
				part.AdjustTimesWithPreference(s.PreferEmbeddedChapterTimes)
			}
		}
	} else if s.UseEmbeddedChapterTimes() {
		for _, part := range book.Parts {
			part.PreferEmbeddedChapterTimes(s.PreferEmbeddedChapterTimes == settings.PreferEmbeddedChapterTimesAlways)
		}
	}
	// remove padding
	for _, part := range book.Parts {
		part.RemovePaddingChapters()
	}
	// merge silences for split time
	if splitTime {
		for _, part := range book.Parts {
			part.MergeSilences()
		}
	}
	// cue sheet
	for _, part := range book.Parts {
		part.CreateCueSheet(s)
	}
}

// detectSilencePart runs ffmpeg silencedetect per chapter.
func (c *Converter) detectSilencePart(ctx context.Context, part *domain.Part, s *settings.Settings) {
	// serial part; parallel chapters
	var wg sync.WaitGroup
	sem := make(chan struct{}, 4)
	for _, ch := range part.Chapters {
		if ch.IsPaddingChapter {
			continue
		}
		chapter := ch
		sem <- struct{}{}
		wg.Add(1)
		go func() {
			defer func() { <-sem; wg.Done() }()
			c.detectSilenceChapter(ctx, part, chapter, s)
		}()
	}
	wg.Wait()
}

func (c *Converter) detectSilenceChapter(ctx context.Context, part *domain.Part, ch *domain.Chapter, s *settings.Settings) {
	if ch == nil {
		return
	}
	inFile := part.ApplicableInFileNameForTranscode()
	actCode := part.ActivationCode
	if part.TmpFileName != "" {
		actCode = ""
	}

	// cut the chapter to a temp file
	ext := ".aac"
	if part.IsMp3Stream() {
		ext = ".mp3"
	}
	tmp := filepath.Join(c.TempDir, fmt.Sprintf("silence_%d%s", time.Now().UnixNano(), ext))
	begin := ch.Time.Begin()
	end := ch.Time.End()
	ff := ffmpeg.New(inFile, "")
	ff.SetPreferInternal64Bit(part.FFmpegPrefer64Bit)
	ff.GetFFmpegDir = func() string { return s.FFMpegDirectory }
	ff.SetCancel(func() bool { return ctx.Err() != nil })
	ok := ff.Transcode(tmp, ffmpeg.ETranscodeCopy, actCode, &begin, &end)
	if !ok {
		return
	}

	// run silencedetect on the temp file
	ff2 := ffmpeg.New(tmp, "")
	ff2.SetPreferInternal64Bit(part.FFmpegPrefer64Bit)
	ff2.GetFFmpegDir = func() string { return s.FFMpegDirectory }
	ff2.SetCancel(func() bool { return ctx.Err() != nil })
	if !ff2.DetectSilence("") {
		_ = os.Remove(tmp)
		return
	}
	ch.Silences = ff2.Silences()
	_ = os.Remove(tmp)
}

// nameFiles assigns output paths and titles.
func (c *Converter) nameFiles(book *domain.Book, s *settings.Settings) {
	for _, part := range book.Parts {
		for i, tr := range part.Tracks {
			h := naming.NewHelper(s, c.Resources, book, part, tr, true)
			_ = i
			h.SetFileName()
			hh := naming.NewHelper(s, c.Resources, book, part, tr, false)
			hh.SetTrackTitle()
		}
	}
}

// transcodeTracks runs FFmpeg for every track.
func (c *Converter) transcodeTracks(ctx context.Context, book *domain.Book, s *settings.Settings, p progressFunc) error {
	for _, part := range book.Parts {
		for _, ch := range part.Chapters {
			_ = ch
		}
		for _, tr := range part.Tracks {
			track := tr
			pp := part
			// decide copy vs re-encode
			copyMode := false
			if (s.ConvFormat == settings.ConvFormatMP4 && !pp.IsMp3Stream()) || (s.ConvFormat == settings.ConvFormatMP3 && pp.IsMp3Stream()) {
				copyMode = true
			}
			applicable, requested := s.ApplicableBitRate(pp.AaxFileItem.AvgBitRate)
			if applicable != 0 {
				copyMode = false
			}
			_ = requested
			modifiers := ffmpeg.ETranscodeNormal
			if copyMode {
				modifiers = ffmpeg.ETranscodeCopy
			}

			inFile := pp.ApplicableInFileNameForTranscode()
			actCode := pp.ActivationCode
			if pp.TmpFileName != "" {
				actCode = ""
			}

			// tag title
			naming.NewHelper(s, c.Resources, book, pp, track, false).SetTrackTitle()

			// ensure output dir exists
			outDir := filepath.Dir(track.FileName)
			_ = os.MkdirAll(outDir, 0o755)

			// transcode
			ff := ffmpeg.New(inFile, "")
			ff.SetPreferInternal64Bit(pp.FFmpegPrefer64Bit)
			ff.GetFFmpegDir = func() string { return s.FFMpegDirectory }
			ff.SetCancel(func() bool { return ctx.Err() != nil })
			tp := progress.NewThreadProgress(1000, func(m progress.Message) {
				c.report(p, m)
			})
			ff.SetProgress(func(r float64) { tp.Report(r) })
			from := track.Time.Begin()
			to := track.Time.End()
			ok := ff.Transcode(track.FileName, modifiers, actCode, &from, &to)
			tp.Close()
			if !ok {
				c.addFileError(fmt.Errorf("transcode failed: %s (transcodingError=%v aborted=%v)", track.FileName, ff.TranscodingError(), ff.Aborted()))
				track.State = domain.TrackAborted
				continue
			}
			// write tags
			w := &tags.MP3Writer{}
			if s.ConvFormat == settings.ConvFormatMP4 {
				// FFmpeg wrote metadata; skip MP3 writer
			} else {
				_ = w.Write(pp.AaxFileItem, book, track, true)
			}
			track.State = domain.TrackComplete
		}
	}
	return nil
}

// rollback removes partial output.
func (c *Converter) rollback(book *domain.Book, s *settings.Settings) {
	if book.PartsType != settings.PartsSome {
		_ = os.RemoveAll(book.OutDirectoryLong)
	} else {
		for _, part := range book.Parts {
			partDir := filepath.Dir(part.Tracks[0].FileName)
			_ = os.RemoveAll(partDir)
		}
		// remove book dir if empty
		_ = os.Remove(book.OutDirectoryLong)
	}
	for _, part := range book.Parts {
		if part.AaxFileItem != nil {
			part.AaxFileItem.Converted = false
		}
	}
}

// makePlaylist writes an M3U file.
func (c *Converter) makePlaylist(book *domain.Book, s *settings.Settings) {
	// count tracks
	total := 0
	for _, part := range book.Parts {
		total += len(part.Tracks)
	}
	if total < 2 {
		return
	}
	if book.PartsType == settings.PartsSome && s.ConvMode == settings.ConvModeSingle {
		return
	}
	// filename
	author := book.AuthorFile()
	title := book.TitleFile()
	name := util.Prune(author + " - " + title + ".m3u")
	path := filepath.Join(book.OutDirectoryLong, name)
	// collect relative paths
	var lines []string
	lines = append(lines, "#EXTM3U")
	for _, part := range book.Parts {
		for _, tr := range part.Tracks {
			rel, _ := filepath.Rel(book.OutDirectoryLong, tr.FileName)
			rel = filepath.ToSlash(rel)
			lines = append(lines, rel)
		}
	}
	enc := "utf-8"
	if s.Latin1EncodingForPlaylist {
		enc = "latin1"
	}
	_ = enc
	data := strings.Join(lines, "\n") + "\n"
	_ = os.WriteFile(path, []byte(data), 0o644)
}

func (c *Converter) addFileError(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.FileErrors = append(c.FileErrors, err)
}
