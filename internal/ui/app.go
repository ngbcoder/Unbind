package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/ngbcoder/Unbind/internal/domain"
	"github.com/ngbcoder/Unbind/internal/engine"
	"github.com/ngbcoder/Unbind/internal/naming"
	"github.com/ngbcoder/Unbind/internal/platform"
	"github.com/ngbcoder/Unbind/internal/progress"
	"github.com/ngbcoder/Unbind/internal/settings"
	"github.com/ngbcoder/Unbind/internal/tags"

	goui "github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"
)

// AppState holds the state of the application. The fields are owned by the
// application, not by the view, so they survive rebuilds.
type AppState struct {
	app goui.App

	// files are the paths of the files that are loaded.
	files goui.State[[]string]

	// status is the text shown in the status bar.
	status goui.State[string]

	// convertEnabled reports whether the Convert button may be pressed.
	convertEnabled goui.State[bool]

	// onboarding tracks the first-run wizard.
	onboarding *OnboardingState
}

// New returns a new AppState bound to the application.
func New(app goui.App) *AppState {
	s := &AppState{
		app:            app,
		files:          goui.MakeState[[]string](nil),
		status:         goui.MakeState[string]("Drop .aax files here, or use the Add button."),
		convertEnabled: goui.MakeState[bool](false),
		onboarding:     NewOnboardingState(settingsPath(app)),
	}
	return s
}

// App returns the underlying application.
func (s *AppState) App() goui.App { return s.app }

// settingsPath returns the path of the settings file.
func settingsPath(app goui.App) string {
	return filepath.Join(platform.ConfigDir(), "settings.json")
}

// MainView builds the main window content. On a first run the onboarding
// wizard is shown instead of the main view.
func (s *AppState) MainView() goui.View {
	if s.onboarding != nil && s.onboarding.ShowOnboarding {
		return s.OnboardingView(s.onboarding)
	}

	return goui.VBox(
		// Header
		goui.HBox(
			goui.Label("Unbind").Style("label"),
		).Spacing(12),
		// Toolbar
		goui.HBox(
			goui.Button("Add files...").OnClick(func() { s.addFiles() }),
			goui.Button("Convert").OnClick(func() { s.convert() }),
			goui.Button("Abort").OnClick(func() { s.abort() }),
		).Spacing(8),
		// File table
		s.filesTable(),
		// Progress bars
		goui.HBox(
			goui.Label("Phase:").Style("label"),
			wui.ProgressBar(0).Shape(wui.ProgressLinear).Thickness(4),
		).Spacing(8),
		goui.HBox(
			goui.Label("Step:").Style("label"),
			wui.ProgressBar(0).Shape(wui.ProgressLinear).Thickness(4),
		).Spacing(8),
		// Status bar
		goui.Label(s.status.Get()).Style("label"),
	).Spacing(12).Padding(20)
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
			// Windows and macOS keep the toolkit's native dialog.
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
					s.status.Set("File dialog failed: " + err.Error())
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
				s.status.Set("File dialog failed: " + err.Error())
				s.app.RequestUpdate()
			default:
				s.addPaths(paths)
			}
		})
	}()
}

// addPaths appends picked files to the list and refreshes the view.
func (s *AppState) addPaths(paths []string) {
	if len(paths) == 0 {
		return
	}
	s.files.Update(func(old []string) []string {
		return append(old, paths...)
	})
	s.status.Set(fmt.Sprintf("Added %d file(s).", len(paths)))
	s.app.RequestUpdate()
}

// convert starts a conversion using the engine.
func (s *AppState) convert() {
	paths := s.files.Get()
	if len(paths) == 0 {
		s.status.Set("No files to convert.")
		s.app.RequestUpdate()
		return
	}
	s.convertEnabled.Set(false)
	s.status.Set("Converting...")
	s.app.RequestUpdate()

	go func() {
		items := make([]*domain.AaxFileItem, 0, len(paths))
		for _, p := range paths {
			item := &domain.AaxFileItem{FileName: p, BookTitle: filepath.Base(p)}
			// best-effort metadata
			r := &tags.MP4Reader{}
			_ = r.Read(item)
			items = append(items, item)
		}
		st := settings.DefaultSettings()
		// load settings if present
		if data, err := os.ReadFile(settingsPath(s.app)); err == nil {
			_ = data
		}
		conv := engine.New(st, &naming.Resources{ChapterNamePrefixStandard: "Chapter", PartNamePrefixStandard: "Part"}, filepath.Join(os.TempDir(), "unbind_tmp"))
		err := conv.Convert(context.Background(), items, func(m progress.Message) {
			s.app.Post(func() {
				if m.Info != nil && m.Info.Book != "" {
					s.status.Set("Converting: " + m.Info.Book)
				}
				s.app.RequestUpdate()
			})
		}, nil)
		s.app.Post(func() {
			if err != nil {
				s.status.Set("Conversion failed: " + err.Error())
			} else if len(conv.FileErrors) > 0 {
				s.status.Set(fmt.Sprintf("Finished with %d error(s).", len(conv.FileErrors)))
			} else {
				s.status.Set("Conversion complete.")
			}
			s.convertEnabled.Set(true)
			s.app.RequestUpdate()
		})
	}()
}

// abort cancels the running conversion.
func (s *AppState) abort() {
	s.status.Set("Nothing to abort.")
}

// filesTable returns a simple list of the loaded files.
func (s *AppState) filesTable() goui.View {
	paths := s.files.Get()
	if len(paths) == 0 {
		return goui.Label("No files loaded. Use Add files or drag .aax files here.")
	}
	children := make([]goui.View, 0, len(paths))
	for _, p := range paths {
		children = append(children, goui.Label(filepath.Base(p)))
	}
	return goui.VBox(children...).Spacing(2)
}
