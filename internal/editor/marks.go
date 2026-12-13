package editor

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

type mark struct {
	id                 int64
	title, note, color string
}

var markColors = []string{defaultHighlightColor, "#60a5fa", "#34d399", "#f472b6", "#a78bfa"}
var markVersion = ui.NewSignal(0)

func (session *Session) marks() ([]mark, error) {
	rows, err := session.db.Query(context.Background(),
		"SELECT id,title,note,color FROM marks WHERE draft_id=? AND trashed=0 ORDER BY id DESC", session.id)
	if err != nil {
		return nil, err
	}
	out := make([]mark, 0, len(rows.Values))
	for _, r := range rows.Values {
		out = append(out, mark{r[0].(int64), r[1].(string), r[2].(string), r[3].(string)})
	}
	return out, nil
}

func (session *Session) saveMark(m mark) error {
	m.title = strings.TrimSpace(m.title)
	if m.title == "" {
		return errors.New(locales.EditorEnterBookmarkTitle())
	}
	ctx := context.Background()
	if m.id == 0 {
		result, err := session.db.Execute(ctx, "INSERT INTO marks(draft_id,title,note,color) VALUES (?,?,?,?)", session.id, m.title, m.note, m.color)
		if err != nil {
			return err
		}
		if a, b := session.doc.Selection(); a != b {
			m.id = result.LastInsertID
			tag := m.tag()
			session.doc.Format(func(attr *richtext.Attributes) {
				// Most recent first. Keep older marks where selections overlap.
				attr.Tag = strings.TrimSpace(tag + " " + attr.Tag)
			})
		}
	} else if _, err := session.db.Execute(ctx, "UPDATE marks SET title=?,note=?,color=? WHERE id=? AND draft_id=? AND trashed=0", m.title, m.note, m.color, m.id, session.id); err != nil {
		return err
	}
	markVersion.Set(markVersion.Peek() + 1)
	return nil
}

func Recycled(db *sqlite.DB) ([]library.Recycled, error) {
	rows, err := db.Query(context.Background(), `SELECT m.id,n.book_id,m.title,m.note,m.color
		FROM marks m JOIN nodes n ON n.draft_id=m.draft_id JOIN books b ON b.id=n.book_id
		WHERE m.trashed=1 AND n.trashed=0 AND b.trashed=0 ORDER BY m.id DESC`)
	if err != nil {
		return nil, err
	}
	var out []library.Recycled
	for _, r := range rows.Values {
		note := r[3].(string)
		if strings.TrimSpace(note) == "" {
			note = locales.EditorNoNote()
		}
		out = append(out, library.Recycled{ID: r[0].(int64), BookID: r[1].(int64), Kind: "mark", Title: r[2].(string), Meta: note, MarkerColor: r[4].(string), Icon: "bookmark"})
	}
	return out, nil
}

func RecycleAction(db *sqlite.DB, item library.Recycled, permanent bool) error {
	if item.Kind != "mark" {
		return errors.New(locales.EditorSelectBookmark())
	}
	op := "UPDATE marks SET trashed=0"
	if permanent {
		op = "DELETE FROM marks"
	}
	res, err := db.Execute(context.Background(), op+` WHERE id=? AND trashed=1 AND draft_id IN
		(SELECT n.draft_id FROM nodes n JOIN books b ON n.book_id=b.id WHERE n.book_id=? AND b.trashed=0 AND n.trashed=0)`, item.ID, item.BookID)
	if err != nil {
		return err
	}
	if res.Changes == 0 {
		return errors.New(locales.EditorMissingBookmark())
	}
	markVersion.Set(markVersion.Peek() + 1)
	return nil
}

func (session *Session) newMark() { session.markDraft.Set(&mark{color: markColors[0]}) }

func Marks(current func() *Session) {
	c := ui.Current()
	ui.DynamicOn(current, func(session *Session) {
		if session == nil {
			ui.Text(locales.EditorSelectDocument).Style(design.Caption, s.Padding(16))
			return
		}
		ui.DynamicOn(markVersion.Get, func(int) {
			marks, err := session.marks()
			if err != nil {
				ui.Text(err.Error()).Style(s.TextColor(design.Danger))
				return
			}
			ui.Row().Style(s.Height(36), s.Padding(0, 12), s.Gap(8), s.FontSize(11)).Children(func() {
				ui.Text(locales.Bookmarks).Style(design.Caption)
				ui.Spacer()
				ui.Text(strconv.Itoa(len(marks))).Style(design.Caption)
				design.IconButton("plus", locales.EditorNewBookmark(), session.newMark)
			})
			ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(4, 8)).Children(func() {
				if len(marks) == 0 {
					ui.Column().Style(s.Height(160), s.Gap(8), s.Align(s.Center), s.Justify(s.Center), s.TextColor(design.Muted)).Children(func() {
						ui.Icon(design.Icon("tag")).Style(s.FontSize(20))
						ui.Text(locales.EditorNoBookmarks).Style(s.FontSize(13))
					})
				}
				action := s.Of(s.Width(24), s.Height(24), s.Margin(5, 0, 0, 0), s.Opacity(0), s.GroupHover(s.Opacity(1)), s.FocusVisible(s.Opacity(1)))
				for _, m := range marks {
					ui.Row().Group().Style(design.Colors, s.Gap(3), s.Radius(8), s.Padding(0, 4, 0, 0), s.Align(s.Start), s.Hover(s.Background(design.Raised.Alpha(.7)))).Children(func() {
						ui.ButtonBase().Label(m.title).Style(design.Ghost, s.Grow(1), s.MinWidth(0), s.Gap(8), s.Padding(8), s.Align(s.Start), s.Hover(s.Background(s.Transparent))).OnClick(func() {
							if start, end := m.textRange(session.doc.Text()); start < end {
								session.Select(start, end)
							} else {
								session.markDraft.Set(&m)
							}
						}).Children(func() {
							ui.Box().Style(s.Width(12), s.Height(12), s.Margin(4, 0, 0, 0), s.Radius(3), s.Background(s.Hex(m.color)))
							ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(3)).Children(func() {
								ui.Text(m.title).Style(s.FontSize(13), s.FontWeight(500), s.TextColor(design.Text), s.SingleLine(true))
								if m.note != "" {
									ui.Text(m.note).Style(s.FontSize(11), s.TextColor(design.Muted), s.MaxLines(2))
								}
							})
						})
						design.IconButton("edit", locales.EditorEditBookmark(), func() { session.markDraft.Set(&m) }).Style(action)
						design.IconButton("trash", locales.EditorDeleteBookmark(), func() {
							if _, err := session.db.Execute(context.Background(), "UPDATE marks SET trashed=1 WHERE id=? AND draft_id=?", m.id, session.id); err != nil {
								design.Error(c, err.Error())
								return
							}
							markVersion.Set(markVersion.Peek() + 1)
						}).Style(action)
					})
				}
			})
		})
	})
}

func (session *Session) markDialog() {
	ui.DynamicOn(session.markDraft.Get, func(m *mark) {
		if m == nil {
			return
		}
		open := ui.NewSignal(true)
		ui.Watch(open.Get, func(ok, _ bool) {
			if !ok {
				session.markDraft.Set(nil)
			}
		})
		ui.Dialog(open, func(panel ui.Element) {
			design.Modal(panel)
			panel.Style(s.Width(400), s.Gap(12))
			heading := locales.EditorNewBookmark
			if m.id != 0 {
				heading = locales.EditorEditBookmark
			}
			ui.Text(heading).Style(design.Heading)
			title, note, color := ui.NewSignal(m.title), ui.NewSignal(m.note), ui.NewSignal(m.color)
			ui.Text(locales.EditorTitle).Style(design.Caption)
			ui.TextInput(title).Label(locales.EditorBookmarkTitle()).Focus()
			ui.Text(locales.EditorColor).Style(design.Caption)
			markColorPicker(color)
			ui.Text(locales.EditorComment).Style(design.Caption)
			ui.TextArea(note).Label(locales.EditorBookmarkComment()).Style(s.Height(96))
			status := ui.NewSignal("")
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(status).Style(s.TextColor(design.Danger), s.MinWidth(0), s.Grow(1))
				ui.Button(locales.Cancel).Style(design.Button).OnClick(func() { open.Set(false) })
				ui.Button(locales.Save).Style(design.PrimaryButton).OnClick(func() {
					if err := session.saveMark(mark{m.id, title.Peek(), note.Peek(), color.Peek()}); err != nil {
						status.Set(err.Error())
						return
					}
					open.Set(false)
				})
			})
		})
	})
}

var colorWheel = ui.BorderGradient(ui.ConicGradient{Stops: []ui.GradientStop{
	{Color: s.Hex("#fb6262")}, {Color: s.Hex("#fbbf24"), At: .16},
	{Color: s.Hex("#34d399"), At: .35}, {Color: s.Hex("#38bdf8"), At: .52},
	{Color: s.Hex("#8b5cf6"), At: .7}, {Color: s.Hex("#f472b6"), At: .86},
	{Color: s.Hex("#fb6262"), At: 1},
}})

func markColorPicker(selected *ui.Signal[string]) {
	swatch := s.Of(design.Motion, s.Width(34), s.Height(34), s.Radius(17), s.Justify(s.Center),
		s.Cursor(s.CursorPointer), s.BorderWidth(2), s.BorderColor(s.Transparent), s.Pressed(s.Scale(.94)))
	dot := s.Of(s.Width(26), s.Height(26), s.Radius(13), s.Align(s.Center), s.Justify(s.Center))
	ui.Row().Style(s.Gap(6)).Children(func() {
		ui.RadioGroup(func() {
			for _, hex := range markColors {
				ink := s.Hex(hex)
				ui.RadioBase(selected, hex).Label(func() string { return locales.EditorColorOption(hex) }).
					Style(swatch, s.TextColor(s.Transparent), s.Hover(s.BorderColor(ink.Alpha(.4))),
						s.Checked(s.BorderColor(ink), s.TextColor(s.RGBA(0, 0, 0, .8)))).Children(func() {
					ui.Box().Style(dot, s.Background(ink)).Children(func() {
						ui.Icon(design.Icon("check")).Style(s.FontSize(18))
					})
				})
			}
		}).Label(locales.EditorColor).Style(s.Direction(s.Horizontal), s.Gap(6))

		custom := func() bool { return !slices.Contains(markColors, selected.Get()) }
		open := ui.NewSignal(false)
		button := ui.ButtonBase().Label(locales.EditorCustomColor).Tooltip(locales.EditorCustomColor).
			Checked(custom).Style(swatch, s.Hover(s.BorderColor(design.Text.Alpha(.24))), s.Checked(s.BorderColor(design.Text))).
			OnClick(func() { open.Set(!open.Peek()) })
		button.Children(func() {
			ui.Box().Style(dot, s.BorderWidth(4), colorWheel).Children(func() {
				ui.Show(custom, func() {
					ui.Box().Style(s.Width(16), s.Height(16), s.Radius(8), s.Background(func() s.Color { return s.Hex(selected.Get()) }))
				}, func() {
					ui.Icon(design.Icon("plus")).Style(s.FontSize(14), s.TextColor(design.Text))
				})
			})
		})
		ui.Popover(button, open, func(panel ui.Element) {
			panel.Style(s.Padding(12), s.Gap(10), s.Radius(12))
			pick := ui.NewSignal(s.Hex(selected.Peek()))
			ui.ColorPicker(pick).Label(locales.EditorCustomColor)
			ui.Button(locales.EditorApply).Style(design.PrimaryButton, s.AlignSelf(s.End)).
				Disabled(func() bool { return pick.Get().Alpha(highlightOpacity).A == 0 }).OnClick(func() {
				selected.Set(markColorHex(pick.Peek()))
				open.Set(false)
			})
		}, ui.Placement{Side: ui.SideRight, Align: s.Center, Offset: 8})
	})
}

func markColorHex(c s.Color) string {
	if c.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", c.R, c.G, c.B)
	}
	return fmt.Sprintf("#%02x%02x%02x%02x", c.R, c.G, c.B, c.A)
}
