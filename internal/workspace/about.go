package workspace

import (
	"runtime"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
	"github.com/MaLuns/faro/resources"
)

func (w *Workspace) about() {
	platform := map[string]string{"darwin": "macOS", "windows": "Windows", "linux": "Linux"}[runtime.GOOS]
	w.settingsHeading(locales.SettingsAppInfo(), nil)
	ui.Column().Selectable().Children(func() {
		w.settingsRow(AppName, locales.AppVersion(mygo.App.Version(), platform), func() {
			ui.Box().Style(s.Width(52), s.Height(52), s.Radius(12), s.Background(s.Hex("#212226")), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				ui.Image(resources.AppIcon()).Style(s.Width(46), s.Height(46))
			})
		})
		w.settingsRow(locales.AppDescription(), locales.AppFeatures(), nil)
	})
}
