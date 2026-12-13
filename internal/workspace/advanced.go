package workspace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/locales"
)

func (w *Workspace) advancedAppearance(activeTheme *ui.Memo[d.Theme]) {
	w.fontSettings()
	w.settingsRow(locales.SettingsContrast(), locales.SettingsContrastHint(), func() {
		value := ui.NewSignal(0.0)
		ui.Watch(func() int { return activeTheme.Get().Contrast }, func(n, _ int) { value.Set(float64(n)) })
		ui.StepSlider(value, 0, 100, 1).Label(locales.SettingsContrast()).Style(s.Width(158)).OnChange(func() {
			t := activeTheme.Peek()
			t.Contrast = int(value.Peek())
			w.setThemeColors(d.Appearance.Theme(t.ID), t.ThemeColors)
		})
		ui.Textf("%.0f", value).Style(s.Width(30), s.TextAlign(s.End), d.Caption)
	})
}

func (w *Workspace) fontSettings() {
	families := []string{locales.EditorDefaultFont()}
	for _, f := range ui.FontFamilies() {
		families = append(families, f.Name)
	}
	w.fontRow(locales.SettingsInterfaceFont(), locales.SettingsInterfaceFontHint(), families,
		func() string { return w.prefs.Get().UIFont }, func(font string) error {
			p := w.prefs.Peek()
			p.UIFont = font
			return w.saveConfig(p)
		})
	w.settingsRow(locales.SettingsInterfaceWeight(), locales.SettingsInterfaceWeightHint(), func() {
		weight := ui.NewSignal(w.prefs.Peek().UIWeight)
		ui.SelectNamed(weight, []string{"light", "regular", "medium", "semibold"}, func(v string) string {
			switch v {
			case "light":
				return locales.SettingsWeightLight()
			case "medium":
				return locales.SettingsWeightMedium()
			case "semibold":
				return locales.SettingsWeightSemibold()
			default:
				return locales.SettingsWeightRegular()
			}
		}).Label(locales.SettingsInterfaceWeight()).Style(w.settingsPill(), s.Width(140)).OnChange(func() {
			p := w.prefs.Peek()
			p.UIWeight = weight.Peek()
			if err := w.saveConfig(p); err != nil {
				weight.Set(w.prefs.Peek().UIWeight)
				notify(err)
			}
		})
	})

	w.fontRow(locales.EditorFont(), locales.SettingsBodyFontHint(), families, editor.BodyFont, editor.SetBodyFont)
}

func (w *Workspace) fontRow(label, hint string, options []string, current func() string, save func(string) error) {
	w.settingsRow(label, hint, func() {
		display := ui.NewMemo(func() string {
			if font := current(); font != "" {
				return font
			}
			return options[0]
		})
		choice := ui.NewSignal(display.Peek())
		ui.Watch(display.Get, func(font, _ string) { choice.Set(font) })
		ui.Show(func() bool { return current() != "" }, func() {
			d.IconButton("restore", locales.EditorResetOption(label), func() { notify(save("")) })
		})
		ui.Row().Style(s.Width(208), s.NoShrink(true)).Children(func() {
			ui.Combobox(choice, options).Label(label).Style(w.settingsPill(), s.Width(s.Fill), s.Padding(0, 34, 0, 12), s.Font(current)).OnChange(func() {
				font := choice.Peek()
				if font == options[0] {
					font = ""
				}
				if err := save(font); err != nil {
					// Combobox commits the chosen text after OnChange returns.
					ui.Current().Post(func() { choice.Set(display.Peek()) })
					notify(err)
				}
			})
			ui.Icon(d.Icon("chevron-down")).PassThrough(true).Style(s.Position(s.Absolute), s.Right(12), s.Top(9), s.FontSize(16), s.TextColor(d.Secondary))
		})
	})
}
