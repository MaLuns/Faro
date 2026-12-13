package editor

import (
	"slices"

	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/locales"
)

const (
	saveDocument = iota
	searchDocument
	formatDocument
	undo
	redo
	bold
	italic
	underline
	strike
	highlight
	nextResult
	previousResult
)

var commands = [...]struct {
	label func() string
	icon  string
	hint  func() string
	mods  ui.Modifiers
	key   ui.Key
}{
	saveDocument:   {locales.EditorSaveDocument, "", locales.EditorSaveHint, ui.Cmd, ui.KeyS},
	searchDocument: {locales.FindReplace, "search", locales.EditorFindHint, ui.Cmd, ui.KeyF},
	formatDocument: {locales.FormatText, "text-wrap", locales.EditorFormatHint, ui.Cmd | ui.Shift, ui.KeyF},
	undo:           {locales.EditorUndo, "arrow-back-up", locales.EditorUndoHint, ui.Cmd, ui.KeyZ},
	redo:           {locales.EditorRedo, "arrow-forward-up", locales.EditorRedoHint, ui.Cmd | ui.Shift, ui.KeyZ},
	bold:           {locales.EditorBold, "bold", locales.EditorBoldHint, ui.Cmd, ui.KeyB},
	italic:         {locales.EditorItalic, "italic", locales.EditorItalicHint, ui.Cmd, ui.KeyI},
	underline:      {locales.EditorUnderline, "underline", locales.EditorUnderlineHint, ui.Cmd, ui.KeyU},
	strike:         {locales.EditorStrike, "strikethrough", locales.EditorStrikeHint, ui.Cmd | ui.Shift, ui.KeyS},
	highlight:      {locales.EditorHighlight, "highlight", locales.EditorHighlightHint, ui.Cmd | ui.Shift, ui.KeyH},
	nextResult:     {locales.EditorNextResult, "chevron-down", locales.EditorNextHint, 0, ui.KeyEnter},
	previousResult: {locales.EditorPreviousResult, "chevron-up", locales.EditorPreviousHint, ui.Shift, ui.KeyEnter},
}

type Shortcuts [len(commands)]ui.KeyShortcut

func DefaultShortcuts() Shortcuts {
	var keys Shortcuts
	for i, cmd := range commands {
		keys[i] = ui.KeyShortcut{Mods: cmd.mods, Key: cmd.key}
	}
	return keys
}

// Live bindings are shared by all open writing windows.
var activeShortcuts = ui.NewSignal(DefaultShortcuts())

func SetShortcuts(keys Shortcuts) { activeShortcuts.Set(keys) }

func ShortcutInfo(i int) (label, hint func() string, editing, history bool) {
	return commands[i].label, commands[i].hint, i >= undo, i == undo || i == redo
}

func shortcutTip(action int) func() string {
	return func() string {
		s := commands[action].label()
		if k := activeShortcuts.Get()[action]; !k.IsZero() {
			return locales.EditorShortcut(s, k.String())
		}
		return s
	}
}

// documentKey runs before the built-in rich-text shortcuts. Repeated
// events must not alternate a mark on and off while its key is held.
func (session *Session) documentKey(event ui.KeyEvent, keys Shortcuts) bool {
	key := ui.KeyShortcut{Key: event.Key, Mods: event.Mods}
	if key.IsZero() {
		return false
	}
	if i := slices.Index(keys[:nextResult], key); i >= 0 {
		if !event.Repeat && !slices.Contains(keys[i+1:], key) {
			session.run(i)
		}
		return true
	}
	if key.Mods&(ui.Super|ui.Ctrl) == 0 {
		return false
	}
	if session.OnAppShortcut != nil && session.OnAppShortcut(key) {
		return true
	}

	// Keep unbound chords out of MyGo's formatter. Leave text navigation,
	// clipboard operations and window shortcuts to their usual handlers.
	switch key.Mods {
	case ui.Cmd:
		switch key.Key {
		case ui.KeyA, ui.KeyC, ui.KeyV, ui.KeyX, ui.KeyH, ui.KeyM, ui.KeyN, ui.KeyO, ui.KeyQ, ui.KeyW:
			return false
		}
	case ui.Cmd | ui.Shift:
		if key.Key == ui.KeyV {
			return false
		}
	case ui.Cmd | ui.Alt:
		return key.Key >= ui.Key0 && key.Key <= ui.Key6 // Heading levels
	default:
		return false
	}
	return key.Key >= ui.Key0 && key.Key <= ui.KeyZ ||
		key.Key == ui.KeyBracketLeft || key.Key == ui.KeyBracketRight || key.Key == ui.KeyBackslash
}

// The native Edit menu can receive undo and redo before OnKey on macOS.
func (session *Session) documentCommand(name string) bool {
	switch name {
	case "cut", "copy", "paste", "pasteAndMatchStyle", "delete", "selectAll":
		return false
	case "undo", "redo":
		action := undo
		if name == "redo" {
			action = redo
		}
		cmd := commands[action]
		return session.documentKey(ui.KeyEvent{Mods: cmd.mods, Key: cmd.key}, activeShortcuts.Peek())
	default:
		return true
	}
}
