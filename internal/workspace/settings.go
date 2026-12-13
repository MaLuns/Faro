package workspace

import (
	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/locales"
)

type config struct {
	NewWindow, Tray       bool
	ColorMode             string
	LightTheme, DarkTheme int
	FontSize              int
	UIFont, UIWeight      string

	AppKeys [len(shortcuts)]ui.KeyShortcut
	// Bindings are positional. A different command order needs its own JSON key.
	EditorKeys editor.Shortcuts `json:"EditorShortcuts"`
}

func readConfig() config {
	p := config{NewWindow: true, Tray: true, ColorMode: "system", LightTheme: d.Appearance.DefaultLight, DarkTheme: d.Appearance.DefaultDark, FontSize: 15, AppKeys: defaults, EditorKeys: editor.DefaultShortcuts()}
	preferences.Get("workspace", &p)
	if p.ColorMode != "light" && p.ColorMode != "dark" {
		p.ColorMode = "system"
	}
	if t := d.Appearance.Theme(p.LightTheme); t.Name == "" || t.Dark {
		p.LightTheme = d.Appearance.DefaultLight
	}
	if t := d.Appearance.Theme(p.DarkTheme); t.Name == "" || !t.Dark {
		p.DarkTheme = d.Appearance.DefaultDark
	}
	p.FontSize = min(18, max(12, p.FontSize))
	if p.UIWeight != "light" && p.UIWeight != "medium" && p.UIWeight != "semibold" {
		p.UIWeight = "regular"
	}
	return p
}

func (w *Workspace) saveConfig(p config) error {
	if err := preferences.Set("workspace", p); err != nil {
		// MyGo updates its cache before writing. Restore it so a later
		// preference write cannot persist a change the UI rejected.
		_ = preferences.Set("workspace", w.prefs.Peek())
		return err
	}
	w.prefs.Set(p)
	return nil
}

func (w *Workspace) settings(tab int) {
	if w.Locked() || w.room.Peek() != nil {
		w.showMain()
		return
	}
	w.showMain()
	w.settingsTab.Set(tab)
	w.showSettings.Set(true)
}

func (w *Workspace) saveTray(enabled bool) error {
	if enabled {
		if err := w.showTray(); err != nil {
			return err
		}
	}
	p := w.prefs.Peek()
	p.Tray = enabled
	if err := w.saveConfig(p); err != nil {
		if enabled {
			w.hideTray()
		}
		return err
	}
	if !enabled {
		w.hideTray()
	}
	return nil
}

func (w *Workspace) settingsView() {
	ui.Dialog(w.showSettings, func(panel ui.Element) {
		d.Modal(panel)
		panel.Style(w.settingsWeight(s.Regular))
		size := ui.Current().Size()
		panel.Style(s.MaxWidth(s.Fill), s.MaxHeight(s.Fill), s.Direction(s.Horizontal), s.Gap(0), s.Padding(0), s.Align(s.Stretch), s.Radius(8), s.Overflow(s.Clip), s.BorderWidth(1), s.BorderColor(d.Border), s.Dynamic(func() s.Attr {
			dim := size.Get()
			return s.Of(s.Width(min(float32(1200), dim.Width*.85)), s.Height(max(float32(320), min(dim.Height*.9, dim.Height-96))))
		}))
		tabs := [...]struct {
			label func() string
			icon  string
			view  func()
		}{
			{locales.SettingsGeneral, "adjustments-horizontal", w.general},
			{locales.SettingsAppearance, "sun", w.appearance},
			{locales.Shortcuts, "keyboard", w.shortcutsView},
			{locales.About, "info-circle", w.about},
		}
		ui.Column().Style(s.Width(219), s.NoShrink(true), s.Gap(2), s.Padding(20, 12), d.SidebarBackground()).Children(func() {
			ui.Text(locales.Settings()).Style(d.Heading, w.settingsWeight(s.Semibold), s.FontSize(19.29), s.FixedLineHeight(30), s.Margin(0, 8, 10))
			for i, tab := range tabs {
				ui.Button("").Label(tab.label).Style(d.Ghost, s.Gap(12), s.Height(37), s.Padding(8, 12), s.Radius(8), s.Justify(s.Start), s.Checked(s.TextColor(d.Primary), s.Background(d.Primary.Alpha(.1)))).Checked(func() bool { return w.settingsTab.Get() == i }).OnClick(func() { w.settingsTab.Set(i) }).Children(func() {
					ui.Icon(d.Icon(tab.icon)).Style(s.FontSize(18))
					ui.Text(tab.label).Style(s.FontSize(15))
				})
			}
		})
		ui.Divider().Style(d.Line)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Background(d.Background)).Children(func() {
			close := func() { w.showSettings.Set(false) }
			ui.Row().Style(s.Height(62), s.Padding(20, 24, 12)).Children(func() {
				ui.Text(func() string { return tabs[w.settingsTab.Get()].label() }).Style(d.Heading, w.settingsWeight(s.Semibold), s.FontSize(19.29))
				ui.Spacer()
				d.IconButton("x", locales.SettingsClose(), close).Style(s.Width(28), s.Height(28))
			})
			ui.DynamicOn(w.settingsTab.Get, func(tab int) {
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Gap(0), s.Padding(0, 30, 40, 24)).Children(tabs[tab].view)
			})
		})
	})
}

// Keep row labels and section headings distinct as the user changes weight.
func (w *Workspace) settingsWeight(base s.Weight) s.Attr {
	return s.FontWeight(func() s.Weight {
		weight := w.interfaceWeight()
		if weight == defaultUIWeight {
			return base
		}
		return base + weight - s.Regular
	})
}

func (w *Workspace) settingsPill() s.Attr {
	return s.Of(d.Button, s.NoShrink(true), s.Background(d.Background), s.Radius(18), s.Height(34), s.Gap(8), s.FontSize(14), s.FontWeight(w.interfaceWeight), s.Padding(0, 12))
}

var settingsHint = s.Of(d.Caption, s.FontSize(12.86), s.FixedLineHeight(17.14))

func (w *Workspace) settingsHeading(title string, detail func()) {
	ui.Row().Style(s.NoShrink(true), s.Gap(10), s.Margin(16, 16, 14)).Children(func() {
		ui.Text(title).Style(d.Heading, w.settingsWeight(s.Semibold), s.FontSize(15), s.NoShrink(true))
		if detail != nil {
			detail()
		}
	})
	ui.Divider().Style(d.Line)
}

func (w *Workspace) settingsRow(label, hint string, control func()) {
	padding := float32(14)
	if hint == "" {
		padding = 8
	}
	ui.Row().Group().Style(s.Gap(16), s.Padding(padding, 16), s.MinHeight(52), s.NoShrink(true)).Children(func() {
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
			ui.Text(label).Style(s.FontSize(15), s.FixedLineHeight(21.43), w.settingsWeight(s.Medium), s.TextColor(d.Text))
			if hint != "" {
				ui.Text(hint).Style(settingsHint)
			}
		})
		if control != nil {
			control()
		}
	})
	ui.Divider().Style(d.Line)
}

func (w *Workspace) general() {
	w.settingsHeading(locales.SettingsBasics(), nil)
	w.settingsRow(locales.SettingsLanguage(), locales.SettingsLanguageHint(), func() {
		locale := ui.NewSignal("")
		ui.Watch(i18n.Locale, func(tag, _ string) { locale.Set(tag) })
		ui.SelectNamed(locale, mygo.App.Languages(), i18n.Autonym).Label(locales.SettingsLanguage()).Style(w.settingsPill(), s.Width(140)).OnChange(func() {
			mygo.App.SetLocale(locale.Peek())
		})
	})
	w.settingsRow(locales.SettingsLaunch(), locales.SettingsLaunchHint(AppName), func() {
		launch := ui.NewSignal(w.main != nil && mygo.App.OpenAtLogin())
		d.Switch(launch, locales.SettingsLaunch()).OnChange(func() {
			if w.main == nil {
				return
			}
			if err := mygo.App.SetOpenAtLogin(launch.Peek()); err != nil {
				launch.Set(mygo.App.OpenAtLogin())
				notify(err)
			}
		})
	})
	w.settingsRow(locales.SettingsTray(), locales.SettingsTrayHint(), func() {
		tray := ui.NewSignal(w.prefs.Peek().Tray)
		d.Switch(tray, locales.SettingsTray()).OnChange(func() {
			if err := w.saveTray(tray.Peek()); err != nil {
				tray.Set(w.prefs.Peek().Tray)
				notify(err)
			}
		})
	})

	w.settingsHeading(locales.Writing(), nil)
	w.settingsRow(locales.SettingsEditorMode(), locales.SettingsEditorHint(), func() {
		currentMode := func() string {
			if w.prefs.Peek().NewWindow {
				return "new"
			}
			return "current"
		}
		mode := ui.NewSignal(currentMode())
		ui.SelectNamed(mode, []string{"new", "current"}, func(value string) string {
			if value == "new" {
				return locales.SettingsNewWindow()
			}
			return locales.SettingsCurrentWindow()
		}).Label(locales.SettingsEditorMode()).Style(w.settingsPill(), s.Width(172)).OnChange(func() {
			p := w.prefs.Peek()
			p.NewWindow = mode.Peek() == "new"
			if err := w.saveConfig(p); err != nil {
				mode.Set(currentMode())
				notify(err)
			}
		})
	})

	w.settingsHeading(locales.SettingsSecurity(), nil)
	w.lockSetting()
	w.settingsRow(locales.SettingsLocalData(), locales.SettingsLocalDataHint(), func() {
		ui.Button(locales.SettingsOpenData()).Style(w.settingsPill()).OnClick(func() {
			dir, err := mygo.App.Path(mygo.PathUserData)
			if err == nil {
				err = mygo.Shell.OpenPath(dir)
			}
			notify(err)
		})
	})
}
