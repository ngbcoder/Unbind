package ui

import (
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/theme/modern"
	goui "github.com/golang-gui/goui/ui"
	wui "github.com/golang-gui/goui/widgets/ui"

	"github.com/ngbcoder/Unbind/internal/ffmpeg"
	"github.com/ngbcoder/Unbind/internal/settings"
)

// settingsView renders the card-based Settings page.
func (s *AppState) settingsView() goui.View {
	formatIdx := 1 // MP4
	if s.draft.ConvFormat == settings.ConvFormatMP3 {
		formatIdx = 0
	}
	modeIdx := int(s.draft.ConvMode)
	if modeIdx < 0 || modeIdx > 3 {
		modeIdx = int(settings.ConvModeChapters)
	}

	ffmpegBadge := goui.Label("FFmpeg not found on PATH or in the configured folder").Style(modern.Warning)
	if s.draftFFmpegOK {
		ffmpegBadge = goui.Label("FFmpeg verified and ready").Style(modern.Success)
	}

	outputCard := surface(
		goui.VBox(
			goui.Label("Output & Format").Style("section-title"),
			goui.Label("Choose the output audio container, chapter splitting mode, and destination folder.").
				WrapMode(gui.WrapWordChar).Style(modern.MutedText),
			goui.HBox(
				goui.VBox(
					goui.Label("Audio format").Style("item-title"),
					wui.DropDown(s.formatModel).
						Selected(formatIdx).
						OnSelected(func(idx int) {
							if idx == 0 {
								s.draft.ConvFormat = settings.ConvFormatMP3
							} else {
								s.draft.ConvFormat = settings.ConvFormatMP4
							}
							s.app.RequestUpdate()
						}),
				).Spacing(6).MainWeight(1).CrossAlign(layout.CrossStretch),
				goui.VBox(
					goui.Label("Chapter mode").Style("item-title"),
					wui.DropDown(s.modeModel).
						Selected(modeIdx).
						OnSelected(func(idx int) {
							if idx >= 0 && idx <= 3 {
								s.draft.ConvMode = settings.ConvMode(idx)
							}
							s.app.RequestUpdate()
						}),
				).Spacing(6).MainWeight(1).CrossAlign(layout.CrossStretch),
			).Spacing(16).CrossAlign(layout.CrossStart),
			goui.HBox(
				wui.Switch("Use .m4b audiobook extension (MP4 only)").
					Checked(s.draft.M4B).
					Enabled(s.draft.ConvFormat == settings.ConvFormatMP4).
					OnChange(func(checked bool) {
						s.draft.M4B = checked
						s.app.RequestUpdate()
					}),
			),
			goui.VBox(
				goui.Label("Output directory (leave blank to save beside source files)").Style("item-title"),
				goui.HBox(
					goui.TextInput().
						Text(s.draft.OutputDirectory).
						Placeholder("Same folder as source .aax file").
						OnText(func(val string) {
							s.draft.OutputDirectory = val
						}).MainWeight(1),
					goui.Button("Clear").Style(modern.Flat).OnClick(func() {
						s.draft.OutputDirectory = ""
						s.app.RequestUpdate()
					}),
				).Spacing(8),
			).Spacing(6).CrossAlign(layout.CrossStretch),
		).Spacing(14).Padding(18).CrossAlign(layout.CrossStretch),
	).Style(modern.Card)

	ffmpegCard := surface(
		goui.VBox(
			goui.Label("FFmpeg").Style("section-title"),
			goui.Label("Unbind uses FFmpeg to decrypt and transcode audio. Leave blank to auto-detect from your system PATH.").
				WrapMode(gui.WrapWordChar).Style(modern.MutedText),
			goui.HBox(
				goui.TextInput().
					Text(s.draft.FFMpegDirectory).
					Placeholder("Auto-detect from PATH").
					OnText(func(val string) {
						s.draft.FFMpegDirectory = val
					}).MainWeight(1),
				goui.Button("Verify").OnClick(func() {
					s.draftFFmpegOK = ffmpeg.New(s.draft.FFMpegDirectory, "").VerifyFFmpegPath(true)
					s.app.RequestUpdate()
				}),
			).Spacing(8),
			ffmpegBadge,
		).Spacing(12).Padding(18).CrossAlign(layout.CrossStretch),
	).Style(modern.Card)

	scroll := goui.ScrollView(
		goui.VBox(
			outputCard,
			ffmpegCard,
		).Spacing(16).Padding(4).CrossAlign(layout.CrossStretch),
	).Direction(goui.ScrollVertical).MainWeight(1)

	actions := goui.HBox(
		goui.Button("Reset Defaults").Style(modern.Flat).OnClick(func() {
			s.draft = settings.DefaultSettings()
			s.draftFFmpegOK = ffmpeg.New(s.draft.FFMpegDirectory, "").VerifyFFmpegPath(true)
			s.app.RequestUpdate()
		}),
		goui.HBox().MainWeight(1),
		goui.Button("Cancel").OnClick(func() {
			s.showSettings = false
			s.app.RequestUpdate()
		}),
		goui.Button().
			Content(goui.Label("Save Settings").Style(modern.PrimaryContent)).
			Style(modern.Primary).
			OnClick(func() {
				s.saveSettings()
			}),
	).Spacing(10)

	return goui.VBox(
		scroll,
		actions,
	).Spacing(14).MainWeight(1).CrossAlign(layout.CrossStretch)
}
