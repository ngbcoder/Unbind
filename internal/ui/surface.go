package ui

import (
	"image/color"
	"math"

	"github.com/golang-gui/goui/core/geometry"
	"github.com/golang-gui/goui/gui"
	"github.com/golang-gui/goui/layout"
	"github.com/golang-gui/goui/platform/graphics"
	"github.com/golang-gui/goui/style"
	"github.com/golang-gui/goui/theme/modern"
	goui "github.com/golang-gui/goui/ui"
)

// ThemeMode selects how the application resolves light/dark appearance.
type ThemeMode int

const (
	ThemeSystem ThemeMode = iota
	ThemeLight
	ThemeDark
)

// String returns a human-readable label for the theme mode.
func (m ThemeMode) String() string {
	switch m {
	case ThemeLight:
		return "Light"
	case ThemeDark:
		return "Dark"
	default:
		return "System"
	}
}

// Next cycles through System -> Light -> Dark -> System.
func (m ThemeMode) Next() ThemeMode {
	return (m + 1) % 3
}

// surfaceWidget is a single-child Bin that paints its own rounded background
// and border from its resolved style, enabling modern.Card and custom surfaces.
type surfaceWidget struct {
	gui.WidgetBase
	child gui.Widget
}

func (w *surfaceWidget) Child() gui.Widget { return w.child }

func (w *surfaceWidget) SetChild(child gui.Widget) {
	if child == w.child {
		return
	}
	if w.child != nil {
		w.RemoveChild(w.child)
	}
	w.child = child
	if child != nil {
		w.WidgetBase.AddChild(w, child)
	}
}

func (w *surfaceWidget) Snapshot() gui.WidgetInfo {
	info := w.WidgetBase.Snapshot()
	info.Role = gui.RoleBox
	return info
}

func (w *surfaceWidget) Paint(p gui.Painter) {
	s := gui.ResolveStyle(w.StyleName(), style.PartDefault, style.Normal)
	r := geometry.Rectangle{Size: w.Rect().Size}
	radius, _ := s.Radius()
	if c, ok := s.BackgroundColor(); ok && c != nil {
		p.FillRoundRect(r, radius, graphics.ColorOf(c))
	}
	width, _ := s.BorderWidth()
	if c, ok := s.BorderColor(); ok && c != nil && width > 0 {
		p.DrawRoundRect(r.Inset(width/2), max(0, radius-width/2), width, graphics.ColorOf(c))
	}
}

type surfaceView struct {
	goui.ViewBase[surfaceView]
	child goui.View
}

func surface(child goui.View) *surfaceView {
	v := &surfaceView{child: child}
	v.Self = v
	return v
}

func (v *surfaceView) Mount(goui.BuildContext) gui.Widget {
	w := new(surfaceWidget)
	w.SetLayoutManager(layout.NewFillLayout())
	return w
}

func (v *surfaceView) Update(ctx goui.BuildContext, widget gui.Widget) {
	ctx.UpdateChild(widget.(*surfaceWidget), v.child)
}

func (v *surfaceView) Unmount(goui.BuildContext, gui.Widget) {}

// StyleSheet builds the Modern stylesheet plus Unbind's custom typography and
// surface rules, following system settings or the user's theme override.
func (s *AppState) StyleSheet(sys modern.Settings) style.StyleSheet {
	dark := false
	var accent color.Color
	var fontFamily string
	var fontSize float32 = 14

	if sys != nil {
		dark = sys.ColorScheme() == gui.ColorSchemeDark
		accent = sys.AccentColor()
		fontFamily = sys.FontFamily()
		if fs := sys.FontSize(); fs > 0 && !math.IsNaN(float64(fs)) && !math.IsInf(float64(fs), 0) {
			fontSize = fs
		}
	}

	switch s.themeMode {
	case ThemeLight:
		dark = false
	case ThemeDark:
		dark = true
	}

	rules := modern.Rules(modern.Options{
		Dark:        dark,
		AccentColor: accent,
		FontFamily:  fontFamily,
		FontSize:    fontSize,
	})

	// Semantic surface & typography overrides tuned for light and dark modes.
	textColor := color.NRGBA{R: 28, G: 30, B: 34, A: 255}
	rowBg := color.NRGBA{R: 247, G: 248, B: 250, A: 255}
	rowBorder := color.NRGBA{R: 226, G: 230, B: 236, A: 255}
	dropBg := color.NRGBA{R: 244, G: 247, B: 252, A: 255}
	dropBorder := color.NRGBA{R: 186, G: 204, B: 232, A: 255}
	dropActiveBg := color.NRGBA{R: 232, G: 241, B: 255, A: 255}
	dropActiveBorder := color.NRGBA{R: 70, G: 130, B: 220, A: 255}
	pillBg := color.NRGBA{R: 235, G: 238, B: 243, A: 255}
	if dark {
		textColor = color.NRGBA{R: 238, G: 240, B: 244, A: 255}
		rowBg = color.NRGBA{R: 42, G: 45, B: 52, A: 255}
		rowBorder = color.NRGBA{R: 60, G: 64, B: 74, A: 255}
		dropBg = color.NRGBA{R: 34, G: 38, B: 46, A: 255}
		dropBorder = color.NRGBA{R: 68, G: 84, B: 112, A: 255}
		dropActiveBg = color.NRGBA{R: 40, G: 54, B: 78, A: 255}
		dropActiveBorder = color.NRGBA{R: 96, G: 156, B: 245, A: 255}
		pillBg = color.NRGBA{R: 52, G: 56, B: 64, A: 255}
	}

	rules = append(rules,
		style.Name("app-title").ForegroundColor(textColor).FontFamily(fontFamily).FontSize(fontSize+7),
		style.Name("section-title").ForegroundColor(textColor).FontFamily(fontFamily).FontSize(fontSize+2),
		style.Name("item-title").ForegroundColor(textColor).FontFamily(fontFamily).FontSize(fontSize),
		style.Name("caption").ForegroundColor(textColor).FontFamily(fontFamily).FontSize(max(11, fontSize-2)),
		style.Name("file-row").BackgroundColor(rowBg).BorderColor(rowBorder).BorderWidth(1).Radius(8),
		style.Name("drop-zone").BackgroundColor(dropBg).BorderColor(dropBorder).BorderWidth(1.5).Radius(10),
		style.Name("drop-zone-active").BackgroundColor(dropActiveBg).BorderColor(dropActiveBorder).BorderWidth(2).Radius(10),
		style.Name("pill").BackgroundColor(pillBg).BorderColor(rowBorder).BorderWidth(1).Radius(12),
	)

	return style.Sheet(rules...)
}
