package workspace

import (
	"runtime"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/books"
	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

const AppName = "Faro"

func notify(err error) {
	if err != nil {
		d.Error(ui.Current(), err.Error())
	}
}

func (w *Workspace) View() {
	w.mainContext = ui.Current()
	w.bindAppearance()
	w.keys()
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), d.SidebarBackground(), s.TextColor(d.Text), s.Overflow(s.Clip)).Children(func() {
		w.windowContent(func() *mygo.Window { return w.main }, func() {
			// Drop the entire stack when locking, even while a page is leaving.
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
				ui.DynamicOn(w.current.Get, func(m *manuscript) {
					if m != nil {
						d.FullscreenPage(func() { m.writer(func() { notify(w.home()) }) })
						return
					}
					d.SheetFor(w.detail, w.navigation, w.bookDetail)
				})
			})
			w.settingsView()
		})
	})
}

func (w *Workspace) bookDetail(id int64, close func()) {
	books.Detail(w.db, w.reload, id, func(title string) { pageTitle(title, close) },
		func(book library.Book, nodeID int64) { notify(w.open(book, nodeID)) })
}

func (w *Workspace) navigation() {
	width := float32(244)
	preferences.Get("sidebar.width", &width)
	size := ui.NewSignal(min(max(width, 220), 420))
	ui.Watch(size.Get, func(v, _ float32) {
		if width != v {
			width = v
			notify(preferences.Set("sidebar.width", v))
		}
	})
	collapsed := d.SidebarCollapsed.Peek()
	ui.Watch(d.SidebarCollapsed.Get, func(v, _ bool) {
		if v != collapsed {
			collapsed = v
			notify(preferences.Set("sidebar.collapsed", v))
		}
	})
	body := func() {
		ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0), s.Width(s.Fill), s.Height(s.Fill), s.Background(d.Background), s.Radius(12), s.When(d.SidebarCollapsed, s.Radius(0, 12, 12, 0)), s.Overflow(s.Clip)).Children(func() {
			ui.DynamicOn(w.page.Get, func(index int) {
				switch index {
				case 0:
					studio.Dashboard(w.db)
				case 1:
					books.Shelf(w.db, w.reload, func(b library.Book) { notify(w.open(b, 0)) }, func(b library.Book) { w.detail.Set(b.ID) })
				case 2:
					books.Trash(w.db, w.reload)
				}
			})
		})
	}
	// Keep the page mounted while the sidebar slides out.
	hidden := ui.AnimateTo(func() float32 {
		if d.SidebarCollapsed.Get() {
			return 1
		}
		return 0
	}, sidebarSlide)
	offset := func() float32 { return hidden.Get() * size.Get() }
	ui.Split(size, func() {
		ui.Show(func() bool { return !d.SidebarCollapsed.Get() }, func() {
			// The rail reveals a stationary sidebar while the workspace reflows.
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.X(offset), s.Opacity(func() float32 { return 1 - hidden.Get() })).Children(w.sidebar)
		})
	}, body).Gap(0).Limits(ui.SplitLimits{FirstMin: 220, FirstMax: 420, SecondMin: 600}).Reset(244).Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0),
		s.Dynamic(func() s.Attr { return s.Margin(0, 0, 0, -offset()) }))

}

func navItem(icon, label string, active func() bool, click func()) {
	ui.Button("").Label(label).Style(d.Ghost, s.TextColor(d.Text), s.Height(32), s.Gap(12), s.Padding(6, 12), s.Radius(8), s.Justify(s.Start), s.Hover(s.Background(d.Appearance.NavHover.Color)), s.Checked(s.Background(d.Appearance.NavSelected.Color))).
		Checked(active).OnClick(click).Children(func() {
		ui.Icon(d.Icon(icon)).Style(s.FontSize(18))
		ui.Text(label).Style(s.FontSize(12.86))
	})
}

func appLogo() {
	if bmp, err := ui.DecodeBitmapScaled(trayPNG, 40); err == nil {
		ui.Image(bmp).Style(s.Width(20), s.Height(20), s.Radius(5))
	}
}

func (w *Workspace) sidebar() {
	ui.Column().Style(s.Grow(1), s.Height(s.Fill), s.Width(s.Fill), s.Padding(0, 12, 8), s.Gap(2)).Children(func() {
		bar := ui.Current().TitleBar()
		ui.Row().DragWindow().Style(s.Dynamic(func() s.Attr { return s.Height(d.BarHeight(bar.Get().Height)) }), s.Padding(0, 8), s.Margin(0, 0, 3, 0)).Children(func() {
			if runtime.GOOS != "darwin" {
				appLogo()
				ui.Text(AppName).Style(s.FontSize(13))
			}
			ui.Spacer()
			d.IconButton("layout-sidebar-left-collapse", locales.CollapseSidebar(), func() { d.SidebarCollapsed.Set(true) }).Style(s.Width(28), s.Height(28), s.FontSize(14))
		})
		for i, label := range []string{locales.Statistics(), locales.Books(), locales.RecycleBin()} {
			navItem([]string{"chart-bar", "book", "trash"}[i], label, func() bool { return w.page.Get() == i }, func() { w.page.Set(i) })
		}
		ui.Spacer()
		navItem("settings", locales.Settings(), w.showSettings.Get, func() { w.settings(0) })
	})
}

func pageTitle(title string, back func()) {
	bar := ui.Current().TitleBar()
	ui.Row().DragWindow().Style(s.Gap(12), s.Dynamic(func() s.Attr {
		b := bar.Get()
		h, left := float32(42), float32(12)
		if runtime.GOOS == "darwin" {
			h, left = 40, 84
		}
		return s.Of(s.Height(max(b.Height, h)-1), s.Padding(0, b.Right+12, 0, max(b.Left+8, left)))
	})).Children(func() {
		ui.Text(title).Style(s.Grow(1), s.MinWidth(0), s.SingleLine(true), s.TextColor(d.Secondary), s.FontWeight(500), s.FontSize(12.86))
		d.IconButton("chevron-down", locales.Back(), back).Style(s.Width(28), s.Height(28), s.Radius(5), backMotion, s.Hover(s.Background(d.Raised)))
	})
	ui.Divider().Style(d.Line, s.Opacity(.5))
}

func (w *Workspace) recent() error {
	if err := w.Flush(); err != nil {
		return err
	}
	list, err := library.Books(w.db, false)
	if err != nil {
		return err
	}
	if len(list) == 0 {
		if err := w.home(); err != nil {
			return err
		}
		w.detail.Set(0)
		w.page.Set(1)
		return nil
	}
	return w.open(list[0], 0)
}
