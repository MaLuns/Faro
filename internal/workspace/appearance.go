package workspace

import (
	"maps"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
)

func readThemeColors() *ui.Signal[map[int]d.ThemeColors] {
	var colors map[int]d.ThemeColors
	if !preferences.Get("themeColors", &colors) || colors == nil {
		colors = make(map[int]d.ThemeColors)
	}
	for id, v := range colors {
		if d.Appearance.Theme(id).Name == "" || !v.Valid() {
			delete(colors, id)
		}
	}
	return ui.NewSignalFunc(colors, maps.Equal)
}

// Preview a preset in its own color mode without changing saved preferences.
func (w *Workspace) theme(dark bool) d.Theme {
	p := w.prefs.Get()
	id := p.LightTheme
	if dark {
		id = p.DarkTheme
	}
	if preview := w.themePreview.Get(); preview >= 0 && d.Appearance.Theme(preview).Dark == dark {
		id = preview
	}
	t := d.Appearance.Theme(id)
	if v, ok := w.themeColors.Get()[id]; ok {
		t.ThemeColors = v
	}
	return t
}

const defaultUIWeight s.Weight = 430

func (w *Workspace) interfaceWeight() s.Weight {
	switch w.prefs.Get().UIWeight {
	case "light":
		return s.Light
	case "medium":
		return s.Medium
	case "semibold":
		return s.Semibold
	default:
		return defaultUIWeight
	}
}

func (w *Workspace) bindAppearance() {
	c := ui.Current()
	c.SetMenuPresentation(ui.PopoverMenus)
	c.Root().Style(s.FontWeight(w.interfaceWeight))
	d.Notifications()
	ui.Effect(func() {
		p := w.prefs.Get()
		native := func(dark bool) *ui.Theme {
			t := w.theme(dark).Native(15)
			if p.UIFont != "" {
				t.Font = p.UIFont
			}
			return t
		}
		c.SetZoom(float32(p.FontSize) / 15)
		switch p.ColorMode {
		case "light":
			c.SetTheme(native(false))
		case "dark":
			c.SetTheme(native(true))
		default:
			c.SetThemes(native(false), native(true))
		}
	})
}

// All windows preview changes immediately. Coalesce slider updates into a
// single preference write and flush pending changes when leaving Appearance.
func (w *Workspace) saveThemeEdits() {
	c := ui.Current()
	saved := w.themeColors.Peek()
	flush := func() {
		current := w.themeColors.Peek()
		if maps.Equal(saved, current) {
			return
		}
		if err := preferences.Set("themeColors", current); err != nil {
			_ = preferences.Set("themeColors", saved)
			w.themeColors.Set(saved)
			d.Error(c, err.Error())
			return
		}
		saved = current
	}
	ui.WatchFunc(w.themeColors.Get, func(colors, _ map[int]d.ThemeColors) {
		if !maps.Equal(saved, colors) {
			ui.OnCleanup(c.After(200*time.Millisecond, flush))
		}
	}, maps.Equal)
	ui.OnCleanup(flush)
}

func (w *Workspace) setThemeColors(preset d.Theme, colors d.ThemeColors) {
	updated := maps.Clone(w.themeColors.Peek())
	if colors == preset.ThemeColors {
		delete(updated, preset.ID)
	} else {
		updated[preset.ID] = colors
	}
	w.themeColors.Set(updated)
}
