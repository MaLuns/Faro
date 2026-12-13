package workspace

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/locales"
)

const (
	recentShortcut = iota
	lockShortcut
	settingsShortcut
	helpShortcut
	globalCount = settingsShortcut
)

type shortcutAction struct {
	label, searchText func() string
	group             int
	history           bool
	defaultKey        ui.KeyShortcut
}

var shortcuts = [...]shortcutAction{
	recentShortcut:   {locales.OpenRecent, locales.ShortcutRecentHint, 0, false, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyE}},
	lockShortcut:     {locales.LockNow, func() string { return locales.ShortcutLockHint(AppName) }, 0, false, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: ui.KeyL}},
	settingsShortcut: {locales.ShortcutOpenSettings, locales.ShortcutSettingsHint, 1, false, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyComma}},
	helpShortcut:     {locales.ShortcutShow, locales.ShortcutShowHint, 1, false, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeySlash}},
}

var defaults = func() [len(shortcuts)]ui.KeyShortcut {
	var keys [len(shortcuts)]ui.KeyShortcut
	for i, cmd := range shortcuts {
		keys[i] = cmd.defaultKey
	}
	return keys
}()

func (w *Workspace) dispatch(action int) {
	if w.Locked() || w.room.Peek() != nil && action != lockShortcut {
		w.showMain()
		return
	}
	switch action {
	case recentShortcut:
		w.showMain()
		w.report(w.recent())
	case lockShortcut:
		w.lock()
	case settingsShortcut:
		w.settings(0)
	case helpShortcut:
		w.settings(2)
	}
}

// The focused editor hears keys before the window's ui.Shortcut handlers.
func (w *Workspace) appShortcut(key ui.KeyShortcut) bool {
	keys := w.prefs.Peek().AppKeys
	i := slices.Index(keys[globalCount:], key)
	if i < 0 {
		return false
	}
	w.dispatch(globalCount + i)
	return true
}

func (w *Workspace) keys() {
	ui.Watch(func() editor.Shortcuts { return w.prefs.Get().EditorKeys }, func(keys, _ editor.Shortcuts) { editor.SetShortcuts(keys) })
	ui.DynamicOn(func() [len(shortcuts)]ui.KeyShortcut { return w.prefs.Get().AppKeys }, func(keys [len(shortcuts)]ui.KeyShortcut) {
		for i, k := range keys {
			if i >= globalCount && !k.IsZero() {
				ui.Shortcut(k.Mods, k.Key, func() { w.dispatch(i) })
			}
		}
	})
}

type shortcutRegistry interface {
	Register(string, func()) error
	IsRegistered(string) bool
	Unregister(string)
	UnregisterAll()
}

func (w *Workspace) globalKeys(p config) []ui.KeyShortcut {
	if !w.lockEnabled.Peek() {
		p.AppKeys[lockShortcut] = ui.KeyShortcut{}
	}
	return p.AppKeys[:globalCount]
}

func (w *Workspace) bindGlobal(i int, k ui.KeyShortcut) error {
	// A reset may swap two actions without changing the registered keys.
	err := w.globals.Register(k.Accelerator(), func() {
		p := w.prefs.Peek()
		if j := slices.Index(w.globalKeys(p), k); j >= 0 {
			w.dispatch(j)
		}
	})
	if err != nil {
		return fmt.Errorf("%s: %w", locales.ShortcutRegisterError(shortcuts[i].label(), k.String()), err)
	}
	return nil
}

// Keep old hotkeys live until every requested binding and the settings write succeed.
func (w *Workspace) applyShortcuts(p config) error {
	old := w.prefs.Peek()
	if old.AppKeys == p.AppKeys {
		return w.saveConfig(p)
	}
	before, after := w.globalKeys(old), w.globalKeys(p)
	var added []string
	rollback := func() {
		for _, key := range added {
			w.globals.Unregister(key)
		}
	}
	for i, k := range after {
		if k.IsZero() || before[i] == k || (slices.Contains(before, k) && w.globals.IsRegistered(k.Accelerator())) {
			continue
		}
		if err := w.bindGlobal(i, k); err != nil {
			rollback()
			return err
		}
		added = append(added, k.Accelerator())
	}
	if err := w.saveConfig(p); err != nil {
		rollback()
		return err
	}
	for _, k := range before {
		if !k.IsZero() && !slices.Contains(after, k) {
			w.globals.Unregister(k.Accelerator())
		}
	}
	return nil
}

var shortcutActions = func() []shortcutAction {
	list := slices.Clone(shortcuts[:])
	for i, k := range editor.DefaultShortcuts() {
		label, searchText, editing, history := editor.ShortcutInfo(i)
		group := 2
		if editing {
			group = 3
		}
		list = append(list, shortcutAction{label, searchText, group, history, k})
	}
	return list
}()

func (p *config) binding(i int) *ui.KeyShortcut {
	if i < len(p.AppKeys) {
		return &p.AppKeys[i]
	}
	return &p.EditorKeys[i-len(p.AppKeys)]
}

func (p config) validateShortcut(i int, k ui.KeyShortcut) error {
	if k.IsZero() {
		return nil
	}
	action := shortcutActions[i]
	function := k.Key >= ui.KeyF1 && k.Key <= ui.KeyF12 || k.Key == ui.KeyEnter || k.Key == ui.KeyTab || k.Key == ui.KeyEscape
	if k.Mods&(ui.Ctrl|ui.Super) == 0 && !(i < globalCount && k.Mods&ui.Alt != 0) && !(action.group == 3 && function) {
		return errors.New(locales.ShortcutModifier())
	}
	if k.Mods&ui.Cmd != 0 && k.Mods&ui.Alt == 0 {
		switch k.Key {
		case ui.KeyX, ui.KeyC, ui.KeyV, ui.KeyA, ui.KeyW:
			return errors.New(locales.ShortcutReserved())
		case ui.KeyY, ui.KeyZ:
			if !action.history {
				return errors.New(locales.ShortcutHistory())
			}
		case ui.KeyQ:
			if runtime.GOOS == "darwin" {
				return errors.New(locales.ShortcutQuit())
			}
		}
	}
	if k == (ui.KeyShortcut{Mods: ui.Cmd | ui.Alt, Key: ui.KeyF}) || (k.Mods == ui.Cmd && (k.Key == ui.KeyO || k.Key == ui.KeyN)) {
		return errors.New(locales.ShortcutInUse())
	}
	for j, other := range shortcutActions {
		if i != j && *p.binding(j) == k {
			return errors.New(locales.ShortcutConflict(other.label()))
		}
	}
	return nil
}

var shortcutGroups = [...]func() string{
	locales.ShortcutGlobal, locales.ShortcutApp, locales.ShortcutEditor, locales.ShortcutEditing,
}

var keyNames = strings.NewReplacer("command", "super", "cmd", "super", "option", "alt", "control", "ctrl", " ", "")

const (
	scopeAll = iota
	scopeLocal
	scopeGlobal
)

func shortcutScopeFilter(scope *ui.Signal[int]) {
	tabs := ui.SegmentedBase(scope)
	tabs.Group.Label(locales.ShortcutScope()).Style(s.Direction(s.Horizontal), s.Padding(3), s.Gap(2), s.Height(34), s.Radius(10), s.NoShrink(true), s.Background(d.Raised)).Children(func() {
		for _, label := range []string{locales.ShortcutScopeAll(), locales.ShortcutScopeLocal(), locales.ShortcutScopeGlobal()} {
			tabs.Segment().Label(label).Style(d.Colors, s.Height(28), s.Padding(0, 12), s.Radius(7), s.FontSize(13), s.Align(s.Center), s.Justify(s.Center),
				s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Text)),
				s.Checked(s.Background(d.Background), s.TextColor(d.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: d.Text.Alpha(.10)}))).Children(func() {
				ui.Text(label).Style(s.SingleLine(true))
			})
		}
	})
}

func (w *Workspace) shortcutsView() {
	query := ui.NewSignal("")
	scope := ui.NewSignal(scopeAll)
	ui.Row().Style(s.Margin(16, 16, 8), s.Gap(12), s.NoShrink(true)).Children(func() {
		shortcutScopeFilter(scope)
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Padding(0, 12), s.Gap(8), s.Background(d.Surface), s.BorderColor(d.Border), s.BorderWidth(1), s.Radius(18), s.Height(34)).Children(func() {
			ui.Icon(d.Icon("search")).Style(s.FontSize(16), s.TextColor(d.Muted))
			ui.TextInput(query).Placeholder(locales.ShortcutPlaceholder()).Label(locales.ShortcutSearch()).Style(s.Grow(1), s.MinWidth(0), s.Padding(0), s.BorderWidth(0), s.Background(s.Transparent), s.FontSize(14))
		})
		ui.Button("").Label(locales.ResetAll()).Style(w.settingsPill()).OnClick(func() {
			p := w.prefs.Peek()
			p.AppKeys, p.EditorKeys = defaults, editor.DefaultShortcuts()
			notify(w.applyShortcuts(p))
		}).Children(func() {
			ui.Icon(d.Icon("restore")).Style(s.FontSize(16))
			ui.Text(locales.ResetAll())
		})
	})
	ui.Dynamic(func() {
		p := w.prefs.Get()
		queryText := keyNames.Replace(strings.ToLower(query.Get()))
		filter := scope.Get()
		last := -1
		for i, a := range shortcutActions {
			global := i < globalCount
			if filter == scopeGlobal && !global || filter == scopeLocal && global {
				continue
			}
			if i == lockShortcut && !w.lockEnabled.Get() {
				continue
			}
			k := *p.binding(i)
			if queryText != "" {
				text := a.label() + " " + a.searchText() + " " + k.String() + " " + k.Accelerator()
				if !strings.Contains(keyNames.Replace(strings.ToLower(text)), queryText) {
					continue
				}
			}
			if a.group != last {
				last = a.group
				w.settingsHeading(shortcutGroups[last](), func() {
					if global {
						ui.Icon(d.Icon("bolt")).Style(s.FontSize(16), s.TextColor(d.Primary))
					}
				})
			}
			w.shortcutRow(i, k)
		}
		if last == -1 {
			ui.Text(locales.ShortcutNoMatches()).Style(settingsHint, s.Margin(16))
		}
	})
}

// Release disabled commands and let the shortcut recorder receive global keys.
func (w *Workspace) syncGlobals(recording bool) {
	p := w.prefs.Peek()
	for i, key := range p.AppKeys[:globalCount] {
		if key.IsZero() {
			continue
		}
		if recording || i == lockShortcut && !w.lockEnabled.Peek() {
			w.globals.Unregister(key.Accelerator())
		} else if !w.globals.IsRegistered(key.Accelerator()) {
			w.report(w.bindGlobal(i, key))
		}
	}
}

func (w *Workspace) shortcutRow(i int, k ui.KeyShortcut) {
	a := shortcutActions[i]
	warning := ""
	if i < globalCount && !k.IsZero() && !w.globals.IsRegistered(k.Accelerator()) {
		warning = locales.ShortcutUnavailable()
	}
	w.settingsRow(a.label(), warning, func() {
		value := ui.NewSignal(k)
		bind := func(key ui.KeyShortcut) config {
			p := w.prefs.Peek()
			// A disabled lock keeps its binding until another command claims it.
			if !w.lockEnabled.Peek() && key == p.AppKeys[lockShortcut] {
				p.AppKeys[lockShortcut] = ui.KeyShortcut{}
			}
			*p.binding(i) = key
			return p
		}
		validate := func(key ui.KeyShortcut) error { return bind(key).validateShortcut(i, key) }
		editing := ui.NewSignal(false)
		ui.DynamicOn(editing.Get, func(active bool) {
			if active {
				r := ui.ShortcutRecorder(value).Label(locales.ShortcutRecord(a.label())).Validate(validate).OnRecording(func(on bool) {
					w.syncGlobals(on)
					if !on {
						editing.Set(false)
					}
				})
				r.Style(s.Width(240))
				ui.OnCleanup(ui.Current().After(0, r.Record))
				return
			}
			ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
				start := func() { editing.Set(true) }
				hidden := s.Of(d.Motion, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
				if k != a.defaultKey {
					d.IconButton("restore", locales.ShortcutReset(a.label()), func() {
						if err := validate(a.defaultKey); err != nil {
							notify(err)
							return
						}
						value.Set(a.defaultKey)
					}).Style(hidden)
				}
				name := k.String()
				if k.IsZero() {
					name = locales.ShortcutUnset()
				}
				ui.Button(name).Label(locales.ShortcutLabel(a.label())).Style(w.settingsPill(), s.MinWidth(88)).OnClick(start)
				d.IconButton("edit", locales.ShortcutChange(a.label()), start).Style(hidden, s.Width(28), s.Height(28))
				d.IconButton("trash", locales.ShortcutClear(a.label()), func() { value.Set(ui.KeyShortcut{}) }).Style(s.Width(24), s.Height(24), s.TextColor(d.Muted)).Disabled(k.IsZero())
			})
		})
		ui.Watch(value.Get, func(v, _ ui.KeyShortcut) {
			if v == k {
				return
			}
			if err := w.applyShortcuts(bind(v)); err != nil {
				notify(err)
				value.Set(k)
			}
		})
	})
}
