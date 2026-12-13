package workspace

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

func (w *Workspace) appearance() {
	c := ui.Current()
	w.saveThemeEdits()
	advanced := ui.NewSignal(false)
	w.settingsHeading(locales.SettingsVisualStyle(), nil)
	w.settingsRow(locales.SettingsColorMode(), locales.SettingsColorModeHint(), w.colorModes)

	dark := func() bool { return c.Theme().Dark }
	activeTheme := ui.NewMemo(func() d.Theme { return w.theme(dark()) })
	// Changing the preview updates the controls below without rebuilding the open list.
	w.settingsRow(locales.SettingsTheme(), locales.SettingsThemeHint(), func() {
		ui.DynamicOn(dark, func(dark bool) { w.themeMenu(dark, activeTheme) })
	})
	colors := ui.NewMemo(func() d.ThemeColors { return activeTheme.Get().ThemeColors })
	ui.DynamicOn(func() int { return activeTheme.Get().ID }, func(id int) {
		preset := d.Appearance.Theme(id)
		w.colorRow(preset, colors, locales.SettingsAccent(), locales.SettingsAccentHint(), func(v *d.ThemeColors) *string { return &v.Accent })
		w.colorRow(preset, colors, locales.SettingsBackground(), locales.SettingsBackgroundHint(), func(v *d.ThemeColors) *string { return &v.Canvas })
		w.colorRow(preset, colors, locales.SettingsForeground(), locales.SettingsForegroundHint(), func(v *d.ThemeColors) *string { return &v.Ink })
		w.settingsRow(locales.SettingsFontSize(), locales.SettingsFontHint(), func() {
			size := ui.NewSignal(float64(w.prefs.Peek().FontSize))
			ui.NumberInput(size, 12, 18, 1).Label(locales.SettingsFontSize()).Style(s.Width(120)).OnChange(func() {
				p := w.prefs.Peek()
				p.FontSize = int(size.Peek())
				if err := w.saveConfig(p); err != nil {
					c.Post(func() { size.Set(float64(w.prefs.Peek().FontSize)) })
					notify(err)
				}
			})
		})
		ui.Row().Style(s.Padding(12, 8), s.NoShrink(true)).Children(func() {
			ui.Button("").Label(locales.SettingsAdvanced()).Style(d.Ghost, s.FontSize(14), s.Gap(6)).
				Checked(advanced).OnClick(func() { advanced.Set(!advanced.Peek()) }).Children(func() {
				ui.Text(locales.SettingsAdvanced)
				ui.Icon(d.Icon("chevron-right")).Style(s.FontSize(15), s.When(advanced, s.Rotate(90)))
			})
			ui.Spacer()
			// Keep reset readable even if the user picks identical ink and background colors.
			ui.Themed(preset.Native(15)).Style(s.Radius(8)).Children(func() {
				ui.Button(locales.SettingsResetColors()).Style(d.Ghost, s.FontSize(14)).
					Disabled(func() bool { return colors.Get() == preset.ThemeColors }).
					OnClick(func() { w.setThemeColors(preset, preset.ThemeColors) })
			})
		})
		ui.Divider().Style(d.Line)
	})
	ui.Show(advanced.Get, func() {
		panel := ui.Column().Style(s.NoShrink(true)).Children(func() {
			w.advancedAppearance(activeTheme)
		})
		panel.ScrollIntoView(ui.ScrollIntoViewOptions{Animation: &ui.Smooth})
	})
}

func (w *Workspace) colorModes() {
	light := func() d.ThemeColors { return w.theme(false).ThemeColors }
	dark := func() d.ThemeColors { return w.theme(true).ThemeColors }
	ui.Row().Style(s.Gap(12), s.NoShrink(true)).Children(func() {
		for _, mode := range []struct{ key, label string }{
			{"system", locales.SettingsSystem()}, {"light", locales.SettingsLight()}, {"dark", locales.SettingsDark()},
		} {
			ui.Button("").Label(mode.label).Tooltip(mode.label).Style(d.Ghost, s.Padding(0), s.Radius(10),
				s.BorderWidth(2), s.BorderColor(d.Border), s.Hover(s.BorderColor(d.Muted)), s.Checked(s.BorderColor(d.Primary))).
				Checked(func() bool { return w.prefs.Get().ColorMode == mode.key }).
				OnClick(func() {
					p := w.prefs.Peek()
					p.ColorMode = mode.key
					notify(w.saveConfig(p))
				}).Children(func() { modePreview(mode.key, light, dark) })
		}
	})
}

func themeBadge(background, accent s.Color) {
	ui.Box().Style(s.Width(23), s.Height(23), s.Radius(12), s.NoShrink(true), s.Background(background),
		s.BorderWidth(1), s.BorderColor(d.Border), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text("Aa").Style(s.TextColor(accent), s.FontWeight(600), s.FontSize(12))
	})
}

func (w *Workspace) themeMenu(dark bool, active *ui.Memo[d.Theme]) {
	selected := ui.NewSignal(active.Peek().ID)
	picker := ui.SelectBase(selected)
	name := func() string { return active.Get().Name }
	picker.Trigger.Label(locales.SettingsTheme()).Value(name).Checked(picker.Open).
		Style(w.settingsPill(), s.Width(188), s.Padding(0, 12, 0, 5), s.Checked(s.Background(d.Raised))).
		OnChange(func() {
			p := w.prefs.Peek()
			id := &p.LightTheme
			if dark {
				id = &p.DarkTheme
			}
			previous := *id
			*id = selected.Peek()
			if err := w.saveConfig(p); err != nil {
				selected.Set(previous)
				notify(err)
			}
		}).Children(func() {
		themeBadge(d.Background, d.Primary)
		ui.Text(name).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true))
		ui.Icon(d.Icon("chevron-down")).Style(s.FontSize(16), s.TextColor(d.Secondary))
	})
	picker.Popup(func(panel ui.Element) {
		ui.OnCleanup(func() { w.themePreview.Set(-1) })
		panel.Style(d.Card, s.MinWidth(214), s.MaxWidth(280), s.MaxHeight(340), s.Overflow(s.Scroll),
			s.Radius(14), s.Padding(6), s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.Hex("#00000022")}))
		for _, t := range d.Appearance.Themes {
			if t.Dark != dark {
				continue
			}
			if colors, ok := w.themeColors.Peek()[t.ID]; ok {
				t.ThemeColors = colors
			}
			item := picker.Item(t.ID).Label(t.Name).FocusRing(false).Style(s.NoShrink(true), s.Height(36),
				s.Radius(9), s.Padding(5, 8), s.Gap(8), s.FontSize(14), s.TextColor(d.Text),
				s.Focused(s.Background(d.Primary), s.TextColor(s.Palette.AccentText)))
			// Keyboard scrolling moves rows under a stationary pointer. Only
			// hand focus back to the pointer when it actually moves.
			item.OnHover(nil).OnPointerMove(func(_, _ float32) {
				item.Focus(ui.FocusOptions{PreventScroll: true})
			})
			item.Children(func() {
				ui.Icon(d.Icon("check")).Style(s.FontSize(13), s.Opacity(0), s.When(func() bool { return selected.Get() == t.ID }, s.Opacity(1)))
				themeBadge(s.Hex(t.Canvas), s.Hex(t.Accent))
				ui.Text(t.Name).Style(s.SingleLine(true), s.MinWidth(0))
			})
			if t.ID == selected.Peek() {
				item.ScrollIntoView(ui.ScrollIntoViewOptions{Align: s.Center, NearestContainer: true})
			}
			ui.Watch(item.Focused, func(focused, _ bool) {
				if focused {
					w.themePreview.Set(t.ID)
				}
			})
		}
	}, ui.Placement{Align: s.End, Offset: 6})
}

func (w *Workspace) colorRow(preset d.Theme, colors *ui.Memo[d.ThemeColors], label, hint string, field func(*d.ThemeColors) *string) {
	w.settingsRow(label, hint, func() {
		hex := func() string {
			v := colors.Get()
			return *field(&v)
		}
		initial := *field(&preset.ThemeColors)
		set := func(value string) {
			next := colors.Peek()
			*field(&next) = value
			w.setThemeColors(preset, next)
		}
		ui.Show(func() bool { return hex() != initial }, func() {
			d.IconButton("restore", locales.EditorResetOption(label), func() { set(initial) })
		})
		open := ui.NewSignal(false)
		button := ui.Button("").Label(label).Value(hex).Style(w.settingsPill(), s.Width(120)).
			OnClick(func() { open.Set(!open.Peek()) }).Children(func() {
			ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(func() s.Color { return s.Hex(hex()) }), s.BorderWidth(1), s.BorderColor(d.Border))
			ui.Text(hex)
		})
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Style(s.Radius(14), s.Padding(0))
			ui.Themed(preset.Native(15)).Style(s.Radius(13), s.Padding(12)).Children(func() {
				v := colors.Peek()
				pick := ui.NewSignal(s.Hex(*field(&v)))
				base := s.Hex(initial)
				ui.Watch(hex, func(value, _ string) {
					// A failed preference write also restores the open picker.
					if col := s.Hex(value); pick.Peek().Over(base) != col {
						pick.Set(col)
					}
				})
				ui.ColorPicker(pick).Label(label).OnChange(func() {
					// Core colors are opaque. The alpha slider blends with the preset.
					col := pick.Peek().Over(base)
					set(fmt.Sprintf("#%02X%02X%02X", col.R, col.G, col.B))
				})
			})
		}, ui.Placement{Align: s.End})
	})
}
