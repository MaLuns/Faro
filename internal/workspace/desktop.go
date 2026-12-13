package workspace

import (
	_ "embed"
	"log"
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

//go:embed tray.png
var trayPNG []byte

type editorWindow struct {
	window *mygo.Window
	book   *manuscript
}

// Start creates the one workspace and installs desktop services. Each book
// can have at most one live writer across embedded and detached windows.
func (w *Workspace) Start() {
	w.main = mygo.NewWindow(mygo.WindowOptions{
		Title: AppName, Width: 1200, Height: 800, MinWidth: 1200, MinHeight: 800, StateKey: "main",
		TitleBarStyle: mygo.TitleBarHiddenInset,
		Content:       ui.View(w.View), Hidden: w.Locked(),
	})
	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if !e.SessionEnding && w.preventRoomClose() {
			e.PreventDefault()
			return
		}
		if err := w.Flush(); err != nil && !e.SessionEnding && w.Locked() {
			e.PreventDefault()
			w.showMain()
			mygo.Dialog.Error(locales.AppUnsaved(), locales.AppUnlockToSave())
			return
		}
		w.quitting, w.ending = true, e.SessionEnding
	})
	mygo.App.OnQuitCanceled(func() { w.quitting, w.ending = false, false })
	mygo.App.OnQuit(func() {
		w.globals.UnregisterAll()
		w.hideTray()
	})
	w.main.OnClose(func(e *mygo.CloseEvent) {
		if m := w.current.Peek(); m != nil && !w.allowClose(w.main, m) {
			e.PreventDefault()
			return
		}
		if !w.quitting && (w.tray != nil || len(w.editors) > 0) {
			e.PreventDefault()
			w.main.Hide()
		}
	})
	w.main.OnFocus(func() {
		if w.Locked() || w.quitting || len(w.editors) == 0 {
			return
		}
		if r := w.room.Peek(); r != nil && r.window() != w.main {
			w.showMain()
			return
		}
		for _, other := range w.editors {
			if err := other.book.flush(); err != nil {
				w.report(err)
				return
			}
		}
		w.refresh()
	})
	mygo.App.OnSecondInstance(func([]string, string) { w.showMain() })
	mygo.App.OnActivate(func(visible bool) {
		if !visible {
			w.showMain()
		}
	})
	p := w.prefs.Peek()
	if p.Tray {
		w.report(w.showTray())
	}
	w.syncGlobals(false)
	w.menus()
	mygo.App.OnLocaleChanged(func(string) {
		w.menus()
		w.trayMenu()
	})
	if w.Locked() {
		w.showLockWindow()
	}
}

// Native close and quit go through the same confirmation as the toolbar.
// Confirming an early exit returns to the editor with the draft still open.
func (w *Workspace) preventRoomClose() bool {
	r := w.room.Peek()
	if r == nil {
		return false
	}
	if r.progress.Peek().done {
		w.room.Set(nil)
		return false
	}
	w.showMain()
	r.requestExit()
	return true
}

func (w *Workspace) allowClose(window *mygo.Window, m *manuscript) bool {
	if !w.ending && m.room() != nil && w.preventRoomClose() {
		return false
	}
	// The timer can finish while the lock screen still owns the writer.
	// Closing that screen should follow the same quit path as a standalone lock.
	if !w.quitting && window != nil && window == w.lockedWriter {
		w.mainContext.Post(mygo.App.Quit)
		return false
	}
	err := m.flush()
	if err == nil || w.ending {
		return true
	}
	if w.Locked() {
		w.showMain()
		return false
	}
	result, dialogErr := mygo.Dialog.Message(mygo.MessageOptions{
		Parent: window, Type: mygo.MessageWarning, Message: locales.BookNotSaved(),
		Detail:  locales.BookUnsavedWarning() + "\n\n" + err.Error(),
		Buttons: []string{locales.BookBackToEditor(), locales.BookDiscard()}, DestructiveButtons: []int{1},
	})
	return dialogErr == nil && result.Button == 1
}

func (w *Workspace) report(err error) {
	if err == nil {
		return
	}
	log.Print(err)
	if w.mainContext != nil {
		w.mainContext.Post(func() {
			if !w.Locked() {
				notify(err)
			}
		})
	}
}

// A privacy lock replaces the writer view. Keep the timer and display
// protection mounted on the owning window until the room actually ends.
func (w *Workspace) windowContent(window func() *mygo.Window, content func()) {
	ui.Watch(w.room.Get, func(r, _ *focusRoom) {
		win := window()
		if r == nil || r.window() != win {
			return
		}
		if win != nil {
			w.menus()
			ui.OnCleanup(w.menus)
			ui.OnCleanup(enterFocusWindow(win, r.goals.coverAll))
		}
		r.track()
	})
	ui.DynamicOn(w.locked.Get, func(locked bool) {
		if !locked {
			content()
		} else if window() == w.lockedWriter {
			w.unlockView()
		}
	})
}

func (w *Workspace) openWindow(m *manuscript) {
	child := &editorWindow{book: m}
	child.window = mygo.NewWindow(mygo.WindowOptions{
		Title: m.title.Peek() + " - " + AppName, Width: 1200, Height: 800, MinWidth: 1200, MinHeight: 800,
		TitleBarStyle: mygo.TitleBarHiddenInset, Content: ui.View(func() {
			w.bindAppearance()
			w.keys()
			w.windowContent(func() *mygo.Window { return child.window }, func() { m.writer(nil) })
		}),
	})
	if runtime.GOOS == "darwin" {
		child.window.SetVisibleOnAllWorkspaces(true)
	}
	w.editors[m.book.ID] = child
	child.window.OnClose(func(e *mygo.CloseEvent) {
		if !w.allowClose(child.window, m) {
			e.PreventDefault()
		}
	})
	child.window.OnClosed(func() {
		delete(w.editors, m.book.ID)
		if !w.quitting && !w.Locked() {
			w.refresh()
			if !w.main.IsVisible() {
				w.showMain()
			}
		}
	})
	child.window.OnFocus(func() {
		if w.quitting || w.Locked() {
			return
		}
		if r := w.room.Peek(); r != nil && r.owner != m {
			w.showMain()
			return
		}
		b, err := library.BookByID(w.db, m.book.ID)
		if err != nil {
			w.report(err)
			child.window.Close()
			return
		}
		m.title.Set(b.Title)
		child.window.SetTitle(b.Title + " - " + AppName)
		w.report(m.syncOutline())
	})
}

func (w *Workspace) refresh() {
	w.reload.Set(w.reload.Peek() + 1)
}

func (w *Workspace) showMain() {
	win := w.main
	if w.lockedWriter != nil {
		win = w.lockedWriter
	} else if w.Locked() {
		win = w.lockWindow
	} else if r := w.room.Peek(); r != nil {
		win = r.window()
	}
	reveal(win)
}

func reveal(win *mygo.Window) {
	if win == nil {
		return
	}
	if win.IsMinimized() {
		win.Restore()
	}
	win.Show()
	win.Focus()
}

func (w *Workspace) showTray() error {
	if w.main == nil || w.tray != nil {
		return nil
	}
	t, err := mygo.NewTray(mygo.TrayOptions{Icon: trayPNG, IconIsTemplate: true, ToolTip: AppName})
	if err != nil {
		return err
	}
	w.tray = t
	t.OnClick(t.PopUpMenu)
	t.OnRightClick(t.PopUpMenu)
	w.trayMenu()
	return nil
}

func (w *Workspace) hideTray() {
	if w.tray != nil {
		w.tray.Destroy()
		w.tray = nil
	}
}

func menuItem(title string, fn func()) *mygo.MenuItem {
	return &mygo.MenuItem{Label: title, Click: func(*mygo.MenuItem, *mygo.Window) { fn() }}
}

func (w *Workspace) trayMenu() {
	if w.tray == nil {
		return
	}
	items := []*mygo.MenuItem{}
	if w.Locked() {
		items = append(items, menuItem(locales.AppUnlock(), w.showMain))
	} else {
		items = append(items, menuItem(locales.AppOpen(AppName), w.showMain), menuItem(locales.Settings(), func() { w.settings(0) }))
		if w.lockEnabled.Peek() {
			items = append(items, menuItem(locales.AppLock(), w.lock))
		}
	}
	items = append(items, mygo.Separator(), menuItem(locales.AppQuit(), func() { mygo.App.Quit() }))
	w.tray.SetMenu(mygo.NewMenu(items))
}

func (w *Workspace) menus() {
	if w.room.Peek() != nil {
		// Keep editing and guarded exit commands, omit Hide and Minimize.
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu, Submenu: []*mygo.MenuItem{{Role: mygo.RoleQuit}}},
			{Role: mygo.RoleFileMenu}, {Role: mygo.RoleEditMenu},
		}))
		return
	}
	var items []*mygo.MenuItem
	for i, cmd := range shortcuts {
		if i == lockShortcut && !w.lockEnabled.Peek() {
			continue
		}
		items = append(items, menuItem(cmd.label(), func() { w.dispatch(i) }))
	}
	mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
		{Role: mygo.RoleAppMenu}, {Role: mygo.RoleFileMenu}, {Role: mygo.RoleEditMenu}, {Label: locales.Writing(), Submenu: items}, {Role: mygo.RoleWindowMenu},
	}))
}
