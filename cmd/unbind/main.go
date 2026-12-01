package main

import (
	"log"
	"runtime"

	"github.com/golang-gui/goui/theme/modern"
	goui "github.com/golang-gui/goui/ui"

	"github.com/ngbcoder/Unbind/internal/ui"
)

func main() {
	// The build closure is called again on every declarative rebuild. Holding
	// the state outside it is essential: recreating AppState there would reset
	// the onboarding wizard and the file list on every button press.
	var state *ui.AppState

	err := goui.Run("com.ngbcoder.unbind", func(app goui.App) goui.RootView {
		if state == nil {
			state = ui.New(app)
		}
		return goui.Root().
			StyleSheet(modern.Sheet(modern.Options{Dark: false, FontSize: 14})).
			Windows(
				goui.Window("main").
					Title("Unbind").
					Size(960, 640).
					Center(runtime.GOOS == "windows").
					Content(state.MainView()),
			)
	})
	if err != nil {
		log.Fatal(err)
	}
}
