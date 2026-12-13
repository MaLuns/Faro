// Package workspace connects the native bookshelf, book outline and editor tabs.
package workspace

import (
	"errors"
	"fmt"
	"slices"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/plugins/sqlite"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

type Workspace struct {
	db                        *sqlite.DB
	globals                   shortcutRegistry
	hash                      []byte
	passwordRunes             int
	locked, lockEnabled       *ui.Signal[bool]
	page, reload, settingsTab *ui.Signal[int]
	detail                    *ui.Signal[int64]
	current                   *ui.Signal[*manuscript]
	room                      *ui.Signal[*focusRoom]
	showSettings              *ui.Signal[bool]
	prefs                     *ui.Signal[config]
	themeColors               *ui.Signal[map[int]d.ThemeColors]
	themePreview              *ui.Signal[int]
	mainContext               *ui.Context
	visibleBeforeLock         []*mygo.Window
	main, lockWindow          *mygo.Window
	lockedWriter              *mygo.Window
	editors                   map[int64]*editorWindow
	tray                      *mygo.Tray
	quitting, ending          bool
}

func New(db *sqlite.DB) (*Workspace, error) {
	if err := studio.Init(db); err != nil {
		return nil, err
	}
	var collapsed bool
	preferences.Get("sidebar.collapsed", &collapsed)
	d.SidebarCollapsed.Set(collapsed)
	ws := &Workspace{
		db: db, globals: mygo.GlobalShortcut, page: ui.NewSignal(0), reload: ui.NewSignal(0),
		current: ui.NewSignal[*manuscript](nil), detail: ui.NewSignal[int64](0), room: ui.NewSignal[*focusRoom](nil),
		settingsTab: ui.NewSignal(0), showSettings: ui.NewSignal(false),
		prefs: ui.NewSignal(readConfig()), themeColors: readThemeColors(), themePreview: ui.NewSignal(-1),
		editors: map[int64]*editorWindow{},
	}
	return ws, ws.loadLock()
}

func (w *Workspace) open(book library.Book, nodeID int64) error {
	if w.Locked() {
		return errors.New(locales.WorkspaceUnlockFirst())
	}
	if w.room.Peek() != nil {
		w.showMain()
		return nil
	}
	if other := w.editors[book.ID]; other != nil {
		if nodeID != 0 {
			// Focus can arrive after the click, especially from a minimized editor.
			if err := other.book.syncOutline(); err != nil {
				return err
			}
			if err := other.book.activate(findNode(other.book.nodes.Peek(), nodeID)); err != nil {
				return err
			}
		}
		reveal(other.window)
		return nil
	}
	if current := w.current.Peek(); current != nil {
		if current.book.ID == book.ID {
			if nodeID != 0 {
				return current.activate(findNode(current.nodes.Peek(), nodeID))
			}
			return nil
		}
		if err := w.home(); err != nil {
			return err
		}
	}
	nodes, err := library.Nodes(w.db, book.ID)
	if err != nil {
		return err
	}
	m := &manuscript{
		workspace: w, zen: ui.NewSignal(false),
		db: w.db, book: book, title: ui.NewSignal(book.Title), sidebar: ui.NewSignal(0), nodes: ui.NewSignalFunc(nodes, slices.Equal),
		tabs: ui.NewSignalFunc([]*tab{}, slices.Equal), current: ui.NewSignal[*tab](nil),
		selected: ui.NewSignal[int64](0), expanded: ui.NewSet[int64](), index: ui.NewSignal(0),
	}
	var first library.Node
	for _, n := range nodes {
		if n.Kind == "volume" {
			m.expanded.Add(n.ID)
			continue
		}
		if (nodeID == 0 && first.ID == 0) || n.ID == nodeID {
			first = n
		}
	}
	if nodeID != 0 && first.ID == 0 {
		return errors.New(locales.WorkspaceMissingNode())
	}
	if first.ID != 0 {
		if err := m.activate(first); err != nil {
			return err
		}
	}
	if w.prefs.Peek().NewWindow {
		w.openWindow(m)
	} else {
		w.current.Set(m)
	}
	return nil
}

func (w *Workspace) home() error {
	if r := w.room.Peek(); r != nil {
		r.requestExit()
		return nil
	}
	if m := w.current.Peek(); m != nil {
		if err := m.flush(); err != nil {
			return err
		}
	}
	w.current.Set(nil)
	return nil
}

func (w *Workspace) Flush() error {
	var first error
	if m := w.current.Peek(); m != nil {
		first = m.flush()
	}
	for _, other := range w.editors {
		if err := other.book.flush(); err != nil && first == nil {
			first = err
		}
	}
	return first
}

type tab struct {
	nodeID  int64
	session *editor.Session
}

type manuscript struct {
	workspace *Workspace
	zen       *ui.Signal[bool]
	title     *ui.Signal[string]
	sidebar   *ui.Signal[int]
	db        *sqlite.DB
	book      library.Book
	nodes     *ui.Signal[[]library.Node]
	expanded  *ui.Set[int64]
	selected  *ui.Signal[int64]
	tabs      *ui.Signal[[]*tab]
	current   *ui.Signal[*tab]
	index     *ui.Signal[int]
}

func (m *manuscript) reload() error {
	nodes, err := library.Nodes(m.db, m.book.ID)
	if err == nil {
		m.nodes.Set(nodes)
	}
	return err
}

func findNode(nodes []library.Node, id int64) library.Node {
	for _, n := range nodes {
		if n.ID == id {
			return n
		}
	}
	return library.Node{}
}

func (m *manuscript) focus(t *tab) {
	m.current.Set(t)
	if t == nil {
		m.zen.Set(false)
		m.selected.Set(0)
		m.index.Set(0)
		return
	}
	n := findNode(m.nodes.Peek(), t.nodeID)
	if n.Kind == "note" {
		m.sidebar.Set(1)
	} else {
		m.sidebar.Set(0)
	}
	if n.VolumeID != 0 {
		m.expanded.Add(n.VolumeID)
	}
	m.selected.Set(n.ID)
	m.index.Set(slices.Index(m.tabs.Peek(), t))
}

func (m *manuscript) flush() error {
	var firstErr error
	for _, t := range m.tabs.Peek() {
		if err := t.session.Flush(); err != nil && firstErr == nil {
			n := findNode(m.nodes.Peek(), t.nodeID)
			m.focus(t)
			firstErr = fmt.Errorf("%s: %w", locales.WorkspaceNotSaved(n.Title), err)
		}
	}
	return firstErr
}

// Both tree and tab selection come here. Change the active session only
// after the previous write and the new document load have succeeded.
func (m *manuscript) activate(n library.Node) error {
	if n.BookID != m.book.ID || n.DraftID == 0 {
		return errors.New(locales.WorkspaceChooseNode())
	}
	current := m.current.Peek()
	if current != nil && current.nodeID != n.ID {
		if err := current.session.Flush(); err != nil {
			m.focus(current)
			return fmt.Errorf("%s: %w", locales.WorkspaceSaveError(), err)
		}
	}
	var target *tab
	for _, t := range m.tabs.Peek() {
		if t.nodeID == n.ID {
			target = t
			break
		}
	}
	if target == nil {
		session, err := editor.Open(m.db, n.BookID, n.DraftID)
		if err != nil {
			m.focus(current)
			return err
		}
		session.HideStatus = m.immersive
		session.OnAppShortcut = m.workspace.appShortcut
		if n.Kind == "chapter" {
			session.OnNextChapter = func() {
				// An open chapter may have moved to a different volume.
				volume := findNode(m.nodes.Peek(), n.ID).VolumeID
				notify(m.create("chapter", volume))
			}
		}
		target = &tab{nodeID: n.ID, session: session}
		m.tabs.Set(append(slices.Clone(m.tabs.Peek()), target))
	}
	m.focus(target)
	return nil
}

func (m *manuscript) closeTab(i int) error {
	if r := m.room(); r != nil {
		r.requestExit()
		return nil
	}
	tabs := m.tabs.Peek()
	if i < 0 || i >= len(tabs) {
		return nil
	}
	t := tabs[i]
	if err := t.session.Flush(); err != nil {
		m.focus(t)
		return err
	}
	next := slices.Delete(slices.Clone(tabs), i, i+1)
	m.tabs.Set(next)
	if len(next) == 0 {
		m.focus(nil)
		return nil
	}
	if t != m.current.Peek() {
		m.index.Set(slices.Index(next, m.current.Peek()))
		return nil
	}
	target := next[min(i, len(next)-1)]
	m.focus(target)
	return nil
}
