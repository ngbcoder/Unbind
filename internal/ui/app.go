package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	goui "github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/engine"
	"github.com/ngbcoder/Unbind/internal/ffmpeg"
	"github.com/ngbcoder/Unbind/internal/naming"
	"github.com/ngbcoder/Unbind/internal/platform"
	"github.com/ngbcoder/Unbind/internal/progress"
	"github.com/ngbcoder/Unbind/internal/settings"
	"github.com/ngbcoder/Unbind/internal/tags"
)

type statusKind int

const (
	statusInfo statusKind = iota
	statusSuccess
	statusWarning
	statusError
)

type fileStatus int

const (
	fileReady fileStatus = iota
	fileConverting
	fileDone
	fileError
)

type fileEntry struct {
	path     string
	title    string
	author   string
	duration time.Duration
	bitrate  uint
	status   fileStatus
	errMsg   string
}

// AppState holds the state of the application. The fields are owned by the
// application, not by the view, so they survive rebuilds.
type AppState struct {
	app goui.App

	files          []*fileEntry
	status         string
	statusKind     statusKind
	converting     bool
	cancelConv     context.CancelFunc
	dragOver       bool
	themeMode      ThemeMode
	showSettings   bool
	ffmpegReady    bool
	onboarding     *OnboardingState
	store          *settings.Store
	cfg            *settings.Settings
	draft          *settings.Settings
	draftFFmpegOK  bool
	formatModel    *gui.SliceListModel[wui.DropDownItem]
	modeModel      *gui.SliceListModel[wui.DropDownItem]

	// Progress tracking
	phaseAcc   *progress.Accumulator
	stepAcc    *progress.Accumulator
	phaseTotal uint
	stepTotal  int
	phaseFrac  float32
	stepFrac   float32
	phaseLabel string
	stepLabel  string
}

// New returns a new AppState bound to the application.
func New(app goui.App) *AppState {
	cfgPath := settingsPath(app)
	store := settings.NewStore(cfgPath)
	cfg, _ := store.Load()
	if cfg == nil {
		cfg = settings.DefaultSettings()
	}

	s := &AppState{
		app:         app,
		status:      "Drop .aax, .aa, or .m4b files here, or click Add files...",
		statusKind:  statusInfo,
		onboarding:  NewOnboardingState(cfgPath),
		store:       store,
		cfg:         cfg,
		draft:       cfg.Snapshot(),
		ffmpegReady: ffmpeg.New(cfg.FFMpegDirectory, "").VerifyFFmpegPath(true),
		phaseAcc:    progress.NewAccumulator(1),
		stepAcc:     progress.NewAccumulator(1000),
		phaseLabel:  "Idle",
		stepLabel:   "Waiting for files",
		formatModel: gui.NewSliceListModel([]wui.DropDownItem{
			{Text: "MP3 (.mp3)"},
			{Text: "MP4 / AAC (.m4a / .m4b)"},
		}),
		modeModel: gui.NewSliceListModel([]wui.DropDownItem{
			{Text: "Single file per book"},
			{Text: "One file per chapter"},
			{Text: "Split long chapters"},
			{Text: "Split by fixed duration"},
		}),
	}
	s.draftFFmpegOK = s.ffmpegReady
	return s
}

// App returns the underlying application.
func (s *AppState) App() goui.App { return s.app }

// settingsPath returns the path of the settings file.
func settingsPath(app goui.App) string {
	return filepath.Join(platform.ConfigDir(), "settings.json")
}

// statusText keeps an error on one line for the status bar. The full error,
// including every line of an aggregated failure, is written to stderr.
func statusText(err error) string {
	return strings.ReplaceAll(err.Error(), "\n", " | ")
}

// MainView builds the main window content. On a first run the onboarding
// wizard is shown instead of the main view.
func (s *AppState) MainView() goui.View {
	if s.onboarding != nil && s.onboarding.ShowOnboarding {
		return s.OnboardingView(s.onboarding)
	}

	body := s.converterView()
	if s.showSettings {
		body = s.settingsView()
	}

	return goui.VBox(
		s.headerView(),
		body,
	).Spacing(16).Padding(20).CrossAlign(layout.CrossStretch)
}

func (s *AppState) headerView() goui.View {
	ffmpegText := "FFmpeg missing"
	ffmpegStyle := modern.Warning
	if s.ffmpegReady {
		ffmpegText = "FFmpeg ready"
		ffmpegStyle = modern.Success
	}

	settingsLabel := "Settings"
	if s.showSettings {
		settingsLabel = "Back to Queue"
	}

	return goui.HBox(
		goui.VBox(
			goui.Label("Unbind").Style("app-title"),
			goui.Label("Audible audiobook converter").Style(modern.MutedText),
		).Spacing(2),
		goui.HBox().MainWeight(1),
		surface(
			goui.HBox(
				goui.Label(ffmpegText).Style(ffmpegStyle),
			).Padding(6),
		).Style("pill"),
		goui.Button("Theme: "+s.themeMode.String()).Style(modern.Flat).OnClick(func() {
			s.themeMode = s.themeMode.Next()
			s.app.RequestUpdate()
		}),
		goui.Button(settingsLabel).Enabled(!s.converting).OnClick(func() {
			if !s.showSettings {
				s.draft = s.cfg.Snapshot()
				s.draftFFmpegOK = s.ffmpegReady
			}
			s.showSettings = !s.showSettings
			s.app.RequestUpdate()
		}),
	).Spacing(10).CrossAlign(layout.CrossCenter)
}

func (s *AppState) converterView() goui.View {
	canConvert := len(s.files) > 0 && !s.converting

	toolbar := goui.HBox(
		goui.Button("Add files...").Enabled(!s.converting).OnClick(func() { s.addFiles() }),
		goui.Button("Clear").Style(modern.Flat).Enabled(len(s.files) > 0 && !s.converting).OnClick(func() {
			s.files = nil
			s.resetProgress()
			s.setStatus("Queue cleared.", statusInfo)
			s.app.RequestUpdate()
		}),
		goui.HBox().MainWeight(1),
		goui.Button("Abort").Style(modern.Flat).Enabled(s.converting).OnClick(func() { s.abort() }),
		goui.Button().
			Content(goui.Label("Convert").Style(modern.PrimaryContent)).
			Style(modern.Primary).
			Enabled(canConvert).
			OnClick(func() { s.convert() }),
	).Spacing(10).CrossAlign(layout.CrossCenter)

	return goui.VBox(
		toolbar,
		s.queueCard(),
		s.progressCard(),
	).Spacing(14).MainWeight(1).CrossAlign(layout.CrossStretch)
}

func (s *AppState) queueCard() goui.View {
	dropTarget := goui.DropTarget(goui.DragFormatFiles).
		OnEnter(func(*goui.DragMotion) {
			if !s.dragOver {
				s.dragOver = true
				s.app.RequestUpdate()
			}
		}).
		OnLeave(func() {
			if s.dragOver {
				s.dragOver = false
				s.app.RequestUpdate()
			}
		}).
		OnDrop(func(req *goui.DropRequest) {
			s.dragOver = false
			if req != nil && req.Data != nil {
				if dropped, ok := req.Data.Files(); ok {
					if paths := filterSupportedFiles(dropped); len(paths) > 0 {
						s.addPaths(paths)
						return
					}
				}
				s.setStatus("No supported .aax, .aa, or .m4b files in drop.", statusWarning)
			}
			s.app.RequestUpdate()
		})

	if len(s.files) == 0 {
		zoneStyle := "drop-zone"
		if s.dragOver {
			zoneStyle = "drop-zone-active"
		}
		return surface(
			goui.VBox(
				goui.VBox().MainWeight(1),
				goui.Label("Drop .aax, .aa, or .m4b files here").Style("section-title"),
				goui.Label("Metadata (title, author, duration, bitrate) is read automatically.").Style(modern.MutedText),
				goui.HBox(
					goui.Button("Add files...").OnClick(func() { s.addFiles() }),
				).Padding(6),
				goui.VBox().MainWeight(1),
			).Spacing(8).Padding(24).CrossAlign(layout.CrossCenter),
		).Style(zoneStyle).MainWeight(1).DropTarget(dropTarget)
	}

	rows := make([]goui.View, 0, len(s.files))
	for i, f := range s.files {
		idx := i
		rows = append(rows, s.fileRow(idx, f))
	}

	formatSummary := s.formatSummary()
	header := goui.HBox(
		goui.Label(fmt.Sprintf("Queue (%d)", len(s.files))).Style("section-title"),
		goui.HBox().MainWeight(1),
		surface(
			goui.HBox(
				goui.Label(formatSummary).Style(modern.MutedText),
			).Padding(4),
		).Style("pill"),
	).CrossAlign(layout.CrossCenter)

	list := goui.ScrollView(
		goui.VBox(rows...).Spacing(8).Padding(2).CrossAlign(layout.CrossStretch),
	).Direction(goui.ScrollVertical).MainWeight(1)

	cardStyle := modern.Card
	if s.dragOver {
		cardStyle = "drop-zone-active"
	}

	return surface(
		goui.VBox(
			header,
			list,
		).Spacing(12).Padding(16).CrossAlign(layout.CrossStretch),
	).Style(cardStyle).MainWeight(1).DropTarget(dropTarget)
}

func (s *AppState) fileRow(idx int, f *fileEntry) goui.View {
	metaParts := make([]string, 0, 3)
	if f.author != "" {
		metaParts = append(metaParts, f.author)
	}
	if f.duration > 0 {
		metaParts = append(metaParts, formatDuration(f.duration))
	}
	if f.bitrate > 0 {
		metaParts = append(metaParts, fmt.Sprintf("%d kbps", f.bitrate))
	}
	if len(metaParts) == 0 {
		metaParts = append(metaParts, filepath.Base(f.path))
	}

	badgeText := "Ready"
	badgeStyle := modern.MutedText
	switch f.status {
	case fileConverting:
		badgeText = "Converting"
		badgeStyle = modern.AccentIcon
	case fileDone:
		badgeText = "Done"
		badgeStyle = modern.Success
	case fileError:
		badgeText = "Error"
		badgeStyle = modern.Error
	}

	return surface(
		goui.HBox(
			goui.VBox(
				goui.Label(f.title).Style("item-title"),
				goui.Label(strings.Join(metaParts, " · ")).Style(modern.MutedText),
			).Spacing(2).MainWeight(1),
			goui.Label(badgeText).Style(badgeStyle),
			goui.Button("×").Style(modern.Flat).Enabled(!s.converting).OnClick(func() {
				s.removeFile(idx)
			}),
		).Spacing(12).Padding(10).CrossAlign(layout.CrossCenter),
	).Style("file-row")
}

func (s *AppState) progressCard() goui.View {
	statusStyle := modern.MutedText
	switch s.statusKind {
	case statusSuccess:
		statusStyle = modern.Success
	case statusWarning:
		statusStyle = modern.Warning
	case statusError:
		statusStyle = modern.Error
	}

	phasePct := fmt.Sprintf("%3.0f%%", s.phaseFrac*100)
	stepPct := fmt.Sprintf("%3.0f%%", s.stepFrac*100)

	return surface(
		goui.VBox(
			goui.HBox(
				goui.Label("Phase").Style("item-title").MinWidth(56),
				wui.ProgressBar(s.phaseFrac).Shape(wui.ProgressLinear).Thickness(6).MainWeight(1),
				goui.Label(phasePct).Style(modern.MutedText).MinWidth(42),
				goui.Label(s.phaseLabel).Style(modern.MutedText).MinWidth(130),
			).Spacing(10).CrossAlign(layout.CrossCenter),
			goui.HBox(
				goui.Label("Step").Style("item-title").MinWidth(56),
				wui.ProgressBar(s.stepFrac).Shape(wui.ProgressLinear).Thickness(6).MainWeight(1),
				goui.Label(stepPct).Style(modern.MutedText).MinWidth(42),
				goui.Label(s.stepLabel).Style(modern.MutedText).MinWidth(130),
			).Spacing(10).CrossAlign(layout.CrossCenter),
			goui.Label(s.status).WrapMode(gui.WrapWordChar).Style(statusStyle),
		).Spacing(10).Padding(16).CrossAlign(layout.CrossStretch),
	).Style(modern.Card)
}

func (s *AppState) formatSummary() string {
	ext := "MP4"
	if s.cfg.ConvFormat == settings.ConvFormatMP3 {
		ext = "MP3"
	} else if s.cfg.M4B {
		ext = "M4B"
	}
	mode := "Chapters"
	switch s.cfg.ConvMode {
	case settings.ConvModeSingle:
		mode = "Single file"
	case settings.ConvModeSplitChapters:
		mode = "Split chapters"
	case settings.ConvModeSplitTime:
		mode = "Split by time"
	}
	return ext + " · " + mode
}

func (s *AppState) saveSettings() {
	if s.draft == nil {
		return
	}
	s.cfg = s.draft.Snapshot()
	s.ffmpegReady = ffmpeg.New(s.cfg.FFMpegDirectory, "").VerifyFFmpegPath(true)
	s.draftFFmpegOK = s.ffmpegReady
	if err := s.store.Save(s.cfg); err != nil {
		s.setStatus("Failed to save settings: "+statusText(err), statusError)
	} else {
		s.setStatus("Settings saved.", statusSuccess)
	}
	s.showSettings = false
	s.app.RequestUpdate()
}

func (s *AppState) setStatus(msg string, kind statusKind) {
	s.status = msg
	s.statusKind = kind
}

func (s *AppState) removeFile(idx int) {
	if idx < 0 || idx >= len(s.files) {
		return
	}
	s.files = append(s.files[:idx], s.files[idx+1:]...)
	if len(s.files) == 0 {
		s.resetProgress()
		s.setStatus("Drop .aax, .aa, or .m4b files here, or click Add files...", statusInfo)
	}
	s.app.RequestUpdate()
}

func (s *AppState) resetProgress() {
	s.phaseAcc.ResetAll()
	s.stepAcc.ResetAll()
	s.phaseTotal = 0
	s.stepTotal = 0
	s.phaseFrac = 0
	s.stepFrac = 0
	s.phaseLabel = "Idle"
	s.stepLabel = "Waiting"
}

// addFiles opens the native file dialog and adds the selected files. On Linux
// the picker runs in a helper process with the correct kdialog/zenity arguments;
// GOUI's kdialog path passes an unsupported --filter option and never opens.
// The picker blocks, so it is called off the UI thread.
func (s *AppState) addFiles() {
	const title = "Select Audible files"
	extensions := []string{".aax", ".aa", ".m4b"}

	go func() {
		paths, err := platform.PickFiles(title, extensions)
		if errors.Is(err, platform.ErrDialogUnsupported) {
			opts := goui.DialogOptions{
				Title: title,
				Filters: []goui.FileFilter{
					{Name: "Audible files", Patterns: []string{"*.aax", "*.aa", "*.m4b"}},
					{Name: "All files", Patterns: []string{"*"}},
				},
				AllowMultiple: true,
			}
			s.app.FileDialog().OpenFile(opts, func(access []goui.FileAccess, err error) {
				if err != nil {
					s.setStatus("File dialog failed: "+err.Error(), statusError)
					s.app.RequestUpdate()
					return
				}
				selected := make([]string, 0, len(access))
				for _, a := range access {
					p, err := a.LocalPath()
					if err != nil {
						continue
					}
					selected = append(selected, p)
					a.Close()
				}
				s.addPaths(selected)
			})
			return
		}

		s.app.Post(func() {
			switch {
			case errors.Is(err, platform.ErrDialogCancelled):
				return
			case err != nil:
				s.setStatus("File dialog failed: "+err.Error(), statusError)
				s.app.RequestUpdate()
			default:
				s.addPaths(paths)
			}
		})
	}()
}

// addPaths appends picked files to the list, reads best-effort metadata, and refreshes the view.
func (s *AppState) addPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	existing := make(map[string]bool, len(s.files))
	for _, f := range s.files {
		existing[f.path] = true
	}

	added := 0
	for _, p := range paths {
		if existing[p] {
			continue
		}
		existing[p] = true
		entry := readFileEntry(p)
		s.files = append(s.files, entry)
		added++
	}
	if added > 0 {
		s.setStatus(fmt.Sprintf("Added %d file(s).", added), statusInfo)
	}
	s.app.RequestUpdate()
}

func readFileEntry(p string) *fileEntry {
	name := filepath.Base(p)
	fallbackTitle := strings.TrimSuffix(name, filepath.Ext(name))
	item := &domain.AaxFileItem{FileName: p, BookTitle: fallbackTitle}
	r := &tags.MP4Reader{}
	if err := r.Read(item); err != nil {
		fmt.Fprintf(os.Stderr, "metadata read failed for %s: %v\n", p, err)
	}
	title := item.BookTitle
	if title == "" {
		title = fallbackTitle
	}
	return &fileEntry{
		path:     p,
		title:    title,
		author:   item.Author(),
		duration: item.Duration,
		bitrate:  item.AvgBitRate,
		status:   fileReady,
	}
}

func filterSupportedFiles(paths []string) []string {
	var out []string
	for _, p := range paths {
		switch strings.ToLower(filepath.Ext(p)) {
		case ".aax", ".aa", ".m4b":
			out = append(out, p)
		}
	}
	return out
}

func formatDuration(d time.Duration) string {
	totalSec := int(d.Seconds())
	h := totalSec / 3600
	m := (totalSec % 3600) / 60
	if h > 0 {
		return fmt.Sprintf("%dh %02dm", h, m)
	}
	return fmt.Sprintf("%dm %02ds", m, totalSec%60)
}

// convert starts a conversion using the engine.
func (s *AppState) convert() {
	if len(s.files) == 0 || s.converting {
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	s.cancelConv = cancel
	s.converting = true
	s.resetProgress()
	s.phaseLabel = "Starting"
	s.stepLabel = "Preparing"
	for _, f := range s.files {
		f.status = fileConverting
		f.errMsg = ""
	}
	s.setStatus("Converting...", statusInfo)
	s.app.RequestUpdate()

	entries := make([]*fileEntry, len(s.files))
	copy(entries, s.files)
	st := s.cfg.Snapshot()

	go func() {
		items := make([]*domain.AaxFileItem, 0, len(entries))
		for _, f := range entries {
			name := filepath.Base(f.path)
			item := &domain.AaxFileItem{
				FileName:  f.path,
				BookTitle: strings.TrimSuffix(name, filepath.Ext(name)),
			}
			r := &tags.MP4Reader{}
			if err := r.Read(item); err != nil {
				fmt.Fprintf(os.Stderr, "metadata read failed for %s: %v\n", f.path, err)
			}
			items = append(items, item)
		}

		conv := engine.New(
			st,
			&naming.Resources{ChapterNamePrefixStandard: "Chapter", PartNamePrefixStandard: "Part"},
			filepath.Join(os.TempDir(), "unbind_tmp"),
		)
		err := conv.Convert(ctx, items, func(m progress.Message) {
			s.app.Post(func() {
				s.applyProgress(m)
				s.app.RequestUpdate()
			})
		}, nil)

		s.app.Post(func() {
			s.converting = false
			s.cancelConv = nil

			switch {
			case errors.Is(err, context.Canceled):
				for _, f := range entries {
					if f.status == fileConverting {
						f.status = fileReady
					}
				}
				s.phaseLabel = "Aborted"
				s.setStatus("Conversion aborted.", statusWarning)
			case err != nil:
				for _, f := range entries {
					f.status = fileError
				}
				s.phaseLabel = "Failed"
				fmt.Fprintln(os.Stderr, "Conversion failed:", err)
				s.setStatus("Conversion failed: "+statusText(err), statusError)
			case len(conv.FileErrors) > 0:
				for _, f := range entries {
					f.status = fileError
				}
				s.phaseLabel = "Finished with errors"
				for _, fileErr := range conv.FileErrors {
					fmt.Fprintln(os.Stderr, "Conversion error:", fileErr)
				}
				s.setStatus(fmt.Sprintf("Finished with %d error(s): %s", len(conv.FileErrors), statusText(conv.FileErrors[0])), statusError)
			default:
				for _, f := range entries {
					f.status = fileDone
				}
				s.phaseFrac = 1
				s.stepFrac = 1
				s.phaseLabel = "Complete"
				s.stepLabel = "Done"
				s.setStatus("Conversion complete.", statusSuccess)
			}
			s.app.RequestUpdate()
		})
	}()
}

func (s *AppState) applyProgress(m progress.Message) {
	if m.Reset {
		s.resetProgress()
	}
	if m.ResetSteps {
		s.stepAcc.Reset()
	}
	if m.AddTotalWeightedPhases != nil {
		s.phaseTotal += *m.AddTotalWeightedPhases
	}
	if m.IncWeightedPhases != nil {
		s.phaseAcc.Inc(*m.IncWeightedPhases)
	}
	if m.AddTotalSteps != nil {
		s.stepTotal += *m.AddTotalSteps
	}
	if m.IncSteps != nil {
		s.stepAcc.Inc(*m.IncSteps * 1000)
	}
	if m.IncStepsPerMille != nil {
		s.stepAcc.Inc(*m.IncStepsPerMille)
	}

	if s.phaseTotal > 0 {
		frac := float32(s.phaseAcc.AccuValue()) / float32(s.phaseTotal)
		if frac > 1 {
			frac = 1
		}
		s.phaseFrac = frac
	}
	if s.stepTotal > 0 {
		frac := float32(s.stepAcc.AccuValue()) / float32(s.stepTotal)
		if frac > 1 {
			frac = 1
		}
		s.stepFrac = frac
	}

	if m.Info != nil {
		if m.Info.Phase != progress.PhaseNone {
			s.phaseLabel = formatPhase(m.Info.Phase)
		}
		if m.Info.Book != "" {
			s.setStatus("Converting: "+m.Info.Book, statusInfo)
		}
		if m.Info.Chapter != nil && m.Info.Chapters != nil && *m.Info.Chapters > 0 {
			s.stepLabel = fmt.Sprintf("Chapter %d / %d", *m.Info.Chapter, *m.Info.Chapters)
		} else if m.Info.Track != nil && m.Info.Tracks != nil && *m.Info.Tracks > 0 {
			s.stepLabel = fmt.Sprintf("Track %d / %d", *m.Info.Track, *m.Info.Tracks)
		} else if m.Info.Book != "" {
			s.stepLabel = m.Info.Book
		}
	}
}

func formatPhase(p progress.Phase) string {
	switch p {
	case progress.PhaseSilence:
		return "Silence detection"
	case progress.PhaseAdjust:
		return "Adjusting chapters"
	case progress.PhaseTranscoding:
		return "Transcoding"
	case progress.PhaseCopying:
		return "Copying"
	default:
		return "Idle"
	}
}

// abort cancels the running conversion.
func (s *AppState) abort() {
	if s.cancelConv != nil {
		s.cancelConv()
		s.setStatus("Aborting conversion...", statusWarning)
		s.app.RequestUpdate()
		return
	}
	s.setStatus("Nothing to abort.", statusInfo)
	s.app.RequestUpdate()
}
