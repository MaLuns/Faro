package workspace

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func (m *manuscript) searchDialog(open *ui.Signal[bool]) {
	ui.Dialog(open, func(panel ui.Element) {
		d.Modal(panel)
		panel.Style(s.Width(530), s.Gap(14))
		ui.Text(locales.SearchBook()).Style(s.FontSize(18), s.FontWeight(600))
		query := ui.NewSignal("")
		results := ui.NewSignalFunc[[]library.Hit](nil, nil)
		status := ui.NewSignalFunc(locales.SearchScope, nil)
		find := func() {
			results.Set(nil)
			q := strings.TrimSpace(query.Peek())
			if q == "" {
				status.Set(locales.SearchEnterQuery)
				return
			}
			if err := m.flush(); err != nil {
				status.Set(err.Error)
				return
			}
			hits, err := library.Search(m.db, m.book.ID, q)
			if err != nil {
				status.Set(err.Error)
				return
			}
			results.Set(hits)
			if len(hits) == 0 {
				status.Set(locales.SearchNoResults)
			} else {
				status.Set(locales.SearchJump)
			}
		}
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.SearchField(query).OnSubmit(find).Label(locales.SearchQuery()).Style(s.Grow(1)).Focus()
			ui.Button(locales.Search()).Style(d.PrimaryButton).OnClick(find)
		})
		ui.Text(func() string { return status.Get()() }).Style(d.Caption)
		ui.List(results, func(h library.Hit) [2]int64 { return [2]int64{h.Node.ID, int64(h.Start)} }, func(h library.Hit, r ui.ListRow) {
			ui.Button("").Label(h.Node.Title+" "+h.Snippet).Style(d.Ghost, s.Grow(1), s.Justify(s.Start)).OnClick(func() {
				if err := m.activate(h.Node); err != nil {
					status.Set(err.Error)
					return
				}
				open.Set(false)
				m.current.Peek().session.Select(h.Start, h.End)
			}).Children(func() {
				ui.Text(h.Node.Title).Style(s.FontWeight(600), s.MaxWidth(145), s.SingleLine(true))
				ui.Text(h.Snippet).Style(s.SingleLine(true), s.Grow(1))
			})
		}).Style(s.Height(246)).Label(locales.SearchResults())
		ui.Button(locales.Close()).OnClick(func() { open.Set(false) })
	})
}
