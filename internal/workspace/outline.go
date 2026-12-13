package workspace

import (
	"slices"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/books"
	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

func (m *manuscript) outline(cell s.Attr) {
	scroll := [2]*ui.ScrollState{ui.NewScrollState(), ui.NewScrollState()}
	c := ui.Current()
	size := c.Size()
	ui.Column().Style(cell, s.Dynamic(func() s.Attr {
		if i18n.Locale() == "en" {
			return s.Width(316)
		}
		if size.Get().Width <= 1280 {
			return s.Width(207)
		}
		return s.Width(227)
	}), s.Padding(0, 8, 12)).Children(func() {
		glass := func() bool { return !c.Preferences().ReduceTransparency }
		tabs := ui.SegmentedBase(m.sidebar)
		tabs.Group.Label(locales.WorkspaceSidebar()).Style(s.Direction(s.Horizontal), s.Margin(8, 4, 12), s.Padding(2), s.Height(32), s.Gap(0), s.NoShrink(true), s.Radius(8),
			s.Background(d.Raised), s.When(glass, s.Background(d.Raised.Alpha(.6)))).Children(func() {
			for _, name := range []string{locales.BooksChapters(), locales.WorkspaceNotes(), locales.BooksCharacters(), locales.WorkspaceBookmarks()} {
				tabs.Segment().Label(name).Style(d.Colors, s.MinWidth(0), s.Grow(1), s.Height(28), s.Align(s.Center), s.Justify(s.Center), s.Padding(0), s.Radius(6),
					s.FontSize(11.79), s.FontWeight(445), s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Text)),
					s.Checked(s.Background(d.Surface), s.TextColor(d.Text), s.FontWeight(500), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: d.Text.Alpha(.08)})),
					s.When(glass, s.Checked(s.Background(d.Background.Alpha(.9))))).Children(func() {
					ui.Text(name).Style(s.SingleLine(true))
				})
			}
		})

		ui.DynamicOn(m.sidebar.Get, func(section int) {
			switch section {
			case 2:
				studio.CharacterSidebar(m.db, m.book.ID)
			case 3:
				editor.Marks(func() *editor.Session {
					if t := m.current.Get(); t != nil {
						return t.session
					}
					return nil
				})
			default:
				ui.Dynamic(func() {
					books.Outline(m.nodes.Get(), section == 1, m.selected, m.expanded, func(n library.Node) { notify(m.activate(n)) },
						func(kind string, volume int64) { notify(m.create(kind, volume)) },
						func(n library.Node, title string) {
							if err := library.Rename(m.db, m.book.ID, n.ID, title); err != nil {
								notify(err)
								return
							}
							notify(m.reload())
						},
						func(n library.Node) { notify(m.trashNode(n)) },
						func(n library.Node, v, before int64) {
							if err := library.Move(m.db, m.book.ID, n.ID, v, before); err != nil {
								notify(err)
								return
							}
							if v != 0 {
								m.expanded.Add(v)
							}
							notify(m.reload())
						}).TrackScroll(scroll[section])
				})
			}
		})
	})
}

func (m *manuscript) create(kind string, volume int64) error {
	if err := m.flush(); err != nil {
		return err
	}
	n, err := library.AddNode(m.db, library.Node{BookID: m.book.ID, Kind: kind, VolumeID: volume, Title: library.DefaultNodeTitle(kind, m.nodes.Peek(), volume)})
	if err != nil {
		return err
	}
	if err = m.reload(); err != nil {
		return err
	}
	if kind == "volume" {
		m.expanded.Add(n.ID)
		return nil
	}
	return m.activate(n)
}

func (m *manuscript) trashNode(n library.Node) error {
	if err := m.flush(); err != nil {
		return err
	}
	if err := library.TrashNode(m.db, m.book.ID, n.ID, true); err != nil {
		return err
	}
	return m.syncOutline()
}

// The detail page may have changed the book while its editor was in the
// background. Only detach saved sessions whose nodes are no longer active.
func (m *manuscript) syncOutline() error {
	nodes, err := library.Nodes(m.db, m.book.ID)
	if err != nil {
		return err
	}
	open := m.tabs.Peek()
	remaining := slices.Clone(open)
	remaining = slices.DeleteFunc(remaining, func(t *tab) bool { return findNode(nodes, t.nodeID).ID == 0 })
	if len(remaining) != len(open) {
		if err := m.flush(); err != nil {
			return err
		}
		m.tabs.Set(remaining)
	}
	m.nodes.Set(nodes)
	current := m.current.Peek()
	if current == nil {
		return nil
	}
	if i := slices.Index(remaining, current); i >= 0 {
		m.index.Set(i)
		return nil
	}
	if len(remaining) == 0 {
		m.focus(nil)
		return nil
	}
	target := remaining[min(m.index.Peek(), len(remaining)-1)]
	m.focus(target)
	return nil
}
