package ui

import (
	"fmt"
	"os"

	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	goui "github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"

	"github.com/ngbcoder/Unbind/internal/ffmpeg"
)

// OnboardingState tracks which onboarding steps are complete.
type OnboardingState struct {
	// ShowOnboarding reports whether the onboarding should be shown.
	ShowOnboarding bool

	// FFmpegFound reports whether FFmpeg was located.
	FFmpegFound bool

	// OutputDirSet reports whether the output directory is configured.
	OutputDirSet bool

	// FileAssocDecided reports whether the user decided on file associations.
	FileAssocDecided bool

	// CurrentStep is the index of the current wizard step.
	CurrentStep int
}

// NewOnboardingState returns the onboarding state for a fresh install.
func NewOnboardingState(settingsPath string) *OnboardingState {
	s := &OnboardingState{
		ShowOnboarding: true,
		CurrentStep:    0,
	}

	// If the settings file already exists, this is not a first run.
	if _, err := os.Stat(settingsPath); err == nil {
		s.ShowOnboarding = false
	}

	if s.ShowOnboarding {
		s.DetectFFmpeg()
	}

	return s
}

// DetectFFmpeg checks the canonical FFmpeg lookup used by the engine and
// records the result for the FFmpeg step of the wizard.
func (s *OnboardingState) DetectFFmpeg() {
	s.FFmpegFound = ffmpeg.New("", "").VerifyFFmpegPath(true)
}

// StepCount returns the number of wizard steps.
func (s *OnboardingState) StepCount() int {
	return 4
}

// StepTitle returns the title of the given step.
func (s *OnboardingState) StepTitle(step int) string {
	titles := []string{
		"Welcome",
		"FFmpeg",
		"Output directory",
		"Getting started",
	}
	if step < 0 || step >= len(titles) {
		return ""
	}
	return titles[step]
}

// StepDescription returns the description of the given step.
func (s *OnboardingState) StepDescription(step int) string {
	ffmpegHint := "FFmpeg was not found on your PATH; install it or set its directory in Settings before converting."
	if s.FFmpegFound {
		ffmpegHint = "FFmpeg was found on your system and is ready to use."
	}
	descriptions := []string{
		"Unbind converts Audible audiobooks to ordinary audio files. This wizard helps you get started.",
		"Unbind uses FFmpeg to read and convert audio. " + ffmpegHint,
		"Converted files are saved next to the source files by default. You can change the output folder in Settings.",
		"You are ready to use Unbind. Drag .aax files into the window or use the Add files button.",
	}
	if step < 0 || step >= len(descriptions) {
		return ""
	}
	return descriptions[step]
}

// IsStepComplete reports whether the given step is complete.
func (s *OnboardingState) IsStepComplete(step int) bool {
	switch step {
	case 0:
		return true // welcome is always complete
	case 1:
		return s.FFmpegFound
	case 2:
		return s.OutputDirSet
	case 3:
		return true // getting started is always complete
	}
	return false
}

// NextStep advances to the next step. The completion flags are informational
// only: the wizard has no controls that would let a user satisfy them, so
// gating navigation on them made Next appear to do nothing. On the last step
// Next finishes the wizard.
func (s *OnboardingState) NextStep() bool {
	if s.CurrentStep < s.StepCount()-1 {
		s.CurrentStep++
		if s.CurrentStep == 2 {
			s.OutputDirSet = true // the default output directory is used
		}
		return true
	}
	s.ShowOnboarding = false
	return true
}

// PrevStep goes back to the previous step.
func (s *OnboardingState) PrevStep() {
	if s.CurrentStep > 0 {
		s.CurrentStep--
	}
}

// IsComplete reports whether all steps are done.
func (s *OnboardingState) IsComplete() bool {
	return s.CurrentStep == s.StepCount()-1 && s.IsStepComplete(s.CurrentStep)
}

// Skip marks the wizard as complete without finishing.
func (s *OnboardingState) Skip() {
	s.ShowOnboarding = false
}

// Finish marks the wizard as complete.
func (s *OnboardingState) Finish() {
	s.ShowOnboarding = false
}

// OnboardingView builds the onboarding wizard view.
func (s *AppState) OnboardingView(onb *OnboardingState) goui.View {
	stepNum := onb.CurrentStep + 1
	total := onb.StepCount()
	progressVal := float32(stepNum) / float32(total)

	nextLabel := "Next"
	if onb.CurrentStep == total-1 {
		nextLabel = "Get Started"
	}

	var extra goui.View
	if onb.CurrentStep == 1 {
		statusBadge := goui.Label("FFmpeg not found on PATH").Style(modern.Warning)
		if onb.FFmpegFound {
			statusBadge = goui.Label("FFmpeg detected and ready").Style(modern.Success)
		}
		extra = surface(
			goui.HBox(
				statusBadge,
				goui.HBox().MainWeight(1),
				goui.Button("Re-check").Style(modern.Flat).OnClick(func() {
					onb.DetectFFmpeg()
					s.ffmpegReady = onb.FFmpegFound
					s.app.RequestUpdate()
				}),
			).Spacing(10).Padding(12).CrossAlign(layout.CrossCenter),
		).Style("file-row")
	}

	card := surface(
		goui.VBox(
			goui.HBox(
				goui.Label(fmt.Sprintf("Step %d of %d", stepNum, total)).Style(modern.MutedText),
				goui.HBox().MainWeight(1),
				goui.Button("Skip").Style(modern.Flat).OnClick(func() {
					onb.Skip()
					s.app.RequestUpdate()
				}),
			).CrossAlign(layout.CrossCenter),
			wui.ProgressBar(progressVal).Shape(wui.ProgressLinear).Thickness(4),
			goui.VBox(
				goui.Label(onb.StepTitle(onb.CurrentStep)).Style("app-title"),
				goui.Label(onb.StepDescription(onb.CurrentStep)).
					WrapMode(gui.WrapWordChar).
					Style(modern.MutedText),
			).Spacing(8).CrossAlign(layout.CrossStretch),
			extra,
			goui.HBox(
				goui.Button("Back").Enabled(onb.CurrentStep > 0).OnClick(func() {
					onb.PrevStep()
					s.app.RequestUpdate()
				}),
				goui.HBox().MainWeight(1),
				goui.Button().
					Content(goui.Label(nextLabel).Style(modern.PrimaryContent)).
					Style(modern.Primary).
					OnClick(func() {
						if onb.NextStep() {
							s.app.RequestUpdate()
						}
					}),
			).Spacing(10).CrossAlign(layout.CrossCenter),
		).Spacing(16).Padding(24).CrossAlign(layout.CrossStretch),
	).Style(modern.Card).MaxWidth(560)

	return goui.VBox(
		goui.VBox().MainWeight(1),
		goui.HBox(
			goui.HBox().MainWeight(1),
			card,
			goui.HBox().MainWeight(1),
		).CrossAlign(layout.CrossCenter),
		goui.VBox().MainWeight(1),
	).Padding(24).CrossAlign(layout.CrossStretch)
}
