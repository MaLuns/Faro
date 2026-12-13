package workspace

import (
	"runtime"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/internal/naming"
	"github.com/MaLuns/faro/locales"
)

func (m *manuscript) immersive() bool { return m.zen.Get() || m.room() != nil }

func (m *manuscript) toggleZen() {
	if t := m.current.Peek(); t != nil {
		m.zen.Set(!m.zen.Peek())
		t.session.Focus()
	}
}

func (m *manuscript) writer(back func()) {
	setup := ui.NewSignal(false)
	search := ui.NewSignal(false)
	picker := ui.NewSignal(false)
	openSearch := func() { search.Set(true) }
	ui.Shortcut(ui.Cmd|ui.Alt, ui.KeyF, openSearch)
	ui.Shortcut(0, ui.KeyEscape, func() {
		if r := m.room(); r != nil {
			r.requestExit()
		} else if m.zen.Peek() {
			m.toggleZen()
		} else if back != nil {
			back()
		}
	})
	emptySettings := ui.NewSignal(false)
	ui.Shortcut(ui.Cmd, ui.KeyW, func() {
		if m.current.Peek() != nil {
			notify(m.closeTab(m.index.Peek()))
		} else if back != nil {
			back()
		}
	})
	bar := ui.Current().TitleBar()
	ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Background(d.Background),
		s.Columns(s.Tracks(s.FitContent(), s.Fixed(1), s.Fr(1))),
		s.When(m.immersive, s.Columns(s.Tracks(s.Fixed(0), s.Fixed(0), s.Fr(1)))),
		s.Rows(s.Tracks(s.FitContent(), s.Fr(1)))).Children(func() {
		// Both panes paint their base colors below the shared wallpaper.
		sidebar := s.Of(s.RowStart(2), s.ColumnStart(1))
		document := s.Of(s.RowStart(2), s.ColumnStart(3))
		ui.Box().IgnoreInput(true).AccessHidden(true).Style(sidebar, d.SidebarBackground())
		editor.PageBackground(document)
		ui.Show(func() bool { return !m.immersive() }, func() {
			ui.Column().Style(s.ColumnSpan(3)).Children(func() {
				m.writerTitle(back)
			})
			m.outline(sidebar)
			ui.Divider().Style(d.Line)
		})
		ui.Column().Style(document, s.MinWidth(0), s.MinHeight(0)).Children(func() {
			ui.Row().DragWindow().Style(s.Gap(2), s.Dynamic(func() s.Attr {
				if !m.immersive() {
					return s.Of(s.Height(43), s.Padding(0, 8))
				}
				b := bar.Get()
				return s.Of(s.Height(max(43, b.Height)), s.Padding(0, b.Right+8, 0, b.Left+8))
			})).PopoverMenu(func(menu *ui.Menu) {
				d.Menu(menu)
				menu.Item(locales.SearchBook()).Shortcut(ui.Cmd|ui.Alt, ui.KeyF).OnClick(openSearch)
			}).Children(func() {
				ui.DynamicOn(m.room, func(r *focusRoom) { m.tabBar(r == nil) })
				ui.DynamicOn(m.current.Get, func(t *tab) {
					var session *editor.Session
					if t != nil {
						session = t.session
					}
					editor.Toolbar(session, emptySettings, func() { picker.Set(true) })
				})
				ui.Box().Style(s.Width(1), s.Height(22), s.Margin(0, 5), d.Line, s.Opacity(.5))
				ui.DynamicOn(m.room, func(r *focusRoom) {
					if r != nil {
						r.controls()
						return
					}
					m.modeButtons(setup)
				})
			})
			ui.Divider().Style(d.Line, s.Opacity(.5))
			ui.DynamicOn(m.current.Get, func(t *tab) {
				if t == nil {
					editor.EmptyView(emptySettings)
					return
				}
				ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(t.session.View)
			})
		})
	})
	m.focusSetup(setup)
	m.searchDialog(search)
	naming.View(picker, nil)
}

func (m *manuscript) writerTitle(back func()) {
	title := func() string {
		name := m.title.Get()
		if active := m.current.Get(); active != nil {
			name += " - " + findNode(m.nodes.Get(), active.nodeID).Title
		}
		return name
	}
	if back != nil {
		ui.DynamicOn(title, func(name string) { pageTitle(name, back) })
	} else {
		bar := ui.Current().TitleBar()
		ui.Row().DragWindow().Label(locales.WorkspaceTitleBar()).Style(s.Gap(6), s.Dynamic(func() s.Attr {
			b := bar.Get()
			if runtime.GOOS == "darwin" {
				return s.Of(s.Height(d.BarHeight(b.Height)-1), s.Padding(0, max(float32(86), b.Left)))
			}
			return s.Of(s.Height(max(46, b.Height)-1), s.Padding(0, b.Right+8, 0, 12))
		})).Children(func() {
			if runtime.GOOS == "darwin" {
				ui.Text(title).Style(s.FontSize(12.86), s.FontWeight(500), s.SingleLine(true), s.MinWidth(0), s.Grow(1), s.TextAlign(s.Center))
			} else {
				appLogo()
				ui.Text(title).Style(s.FontSize(12.86), s.FontWeight(500), s.SingleLine(true), s.MinWidth(0), s.Grow(1))
				ui.Text(func() string {
					if a := m.current.Get(); a != nil {
						return locales.WordCount(a.session.WordCount())
					}
					return ""
				}).Style(d.Caption)
			}
		})
		ui.Divider().Style(d.Line, s.Opacity(.5))
	}
}

func (m *manuscript) tabBar(closable bool) {
	ui.Show(func() bool { return len(m.tabs.Get()) == 0 }, func() {
		ui.Text(locales.WorkspaceSelectChapter()).Style(s.FontSize(10.71), s.TextColor(d.Muted), s.Padding(0, 10))
	})
	tabs := ui.TabsBase(m.index)
	// TabsBase advances its index after invoking OnClose. Preserve selection
	// if an unsaved tab has vetoed closing.
	var veto bool
	if closable {
		tabs.OnClose(func(i int) {
			err := m.closeTab(i)
			veto = err != nil
			notify(err)
		})
	}
	tabs.List.Label(locales.WorkspaceOpenTabs()).OnChange(func() {
		if veto {
			m.focus(m.current.Peek())
			veto = false
			return
		}
		i, open := m.index.Peek(), m.tabs.Peek()
		if i >= 0 && i < len(open) {
			notify(m.activate(findNode(m.nodes.Peek(), open[i].nodeID)))
		}
	}).Style(s.Direction(s.Horizontal), s.Grow(1), s.MinWidth(0), s.Height(43), s.Align(s.Stretch), s.Overflow(s.ScrollX)).
		ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 3, ThumbWidth: 3}).Children(func() {
		ui.For(m.tabs, func(t *tab) int64 { return t.nodeID }, func(t *tab) {
			name := func() string { return findNode(m.nodes.Get(), t.nodeID).Title }
			active := func() bool { return m.current.Get() == t }
			item := tabs.Tab().Label(name).Group().Style(tabMotion, s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(7), s.Padding(0, 5, 0, 10), s.Width(168), s.MinWidth(88), s.MaxWidth(200), s.TextColor(d.Muted), s.FontSize(11.79), s.FontWeight(500),
				s.Hover(s.TextColor(d.Secondary)), s.Checked(s.TextColor(d.Text)))
			item.Children(func() {
				ui.Icon(d.Icon("file-text")).Style(tabMotion, s.FontSize(16), s.TextColor(func() s.Color {
					if active() {
						return d.Primary
					}
					return d.Muted
				}))
				ui.Text(name).Style(s.SingleLine(true), s.MinWidth(0), s.FontSize(11.79), s.FontWeight(500))
				ui.Show(t.session.Dirty, func() {
					t.session.SaveDot()
				})
				ui.Spacer()
				if closable {
					tabs.CloseButton().Label(func() string { return locales.WorkspaceCloseTab(name()) }).Style(tabMotion, s.NoShrink(true), s.Radius(6), s.Width(24), s.Height(24), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)), s.TextColor(d.Muted), s.Hover(s.Background(d.Raised), s.TextColor(d.Text))).Children(func() {
						ui.Icon(d.Icon("x")).Style(s.FontSize(14))
					})
				}
				ui.Box().Style(tabMotion, s.Position(s.Absolute), s.Left(10), s.Right(10), s.Bottom(0), s.Height(1), s.Background(d.Primary), s.Opacity(func() float32 {
					if active() {
						return 1
					}
					return 0
				}))
			})
			ui.Effect(func() {
				if m.current.Get() == t {
					item.ScrollIntoView(ui.ScrollIntoViewOptions{})
				}
			})
		})
	})
}
