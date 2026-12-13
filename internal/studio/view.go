package studio

import (
	"slices"
	"strings"

	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

var (
	heading     = s.Of(s.FontSize(15), s.FixedLineHeight(21.4), s.FontWeight(600), s.TextColor(d.Text))
	small       = s.Of(s.FontSize(12.86), s.FixedLineHeight(17.14))
	compact     = s.Of(s.FontSize(10.71), s.FixedLineHeight(15))
	micro       = s.Of(s.FontSize(9.64), s.FixedLineHeight(12.53))
	caption     = s.Of(small, s.TextColor(d.Secondary))
	meta        = s.Of(compact, s.TextColor(d.Muted))
	reveal      = s.Of(d.Motion, s.Opacity(0), s.GroupHover(s.Opacity(1)), s.GroupFocusWithin(s.Opacity(1)))
	choiceStyle = s.Of(d.Button, small, s.MinWidth(0), s.Height(28), s.Padding(4, 8), s.Gap(8), s.FontWeight(445), s.Hover(s.Background(d.Surface), s.BorderColor(d.Primary.Alpha(.4))), s.FocusWithin(s.BorderColor(d.Primary)))
)

func iconButton(icon, label string, size float32, action func()) ui.Element {
	radius, glyph := float32(4), float32(14)
	if size >= 28 {
		radius, glyph = size/2-8, size/2+2
	}
	return ui.Button("").Label(label).Tooltip(label).OnClick(action).Style(d.Ghost, s.Width(size), s.Height(size), s.Radius(radius), s.Padding(0), s.Hover(s.Background(d.Raised), s.TextColor(d.Text))).Children(func() {
		ui.Icon(d.Icon(icon)).Style(s.FontSize(glyph))
	})
}

func showError(err error) {
	ui.Text(err.Error()).Style(s.TextColor(d.Danger), s.Padding(12)).Role(ui.RoleAlert)
}

func empty(icon, title, detail string, action func()) {
	ui.Column().Style(s.Grow(1), s.MinHeight(256), s.Align(s.Center), s.Justify(s.Center), s.Padding(0, 32)).Children(func() {
		ui.Box().Style(s.Align(s.Center), s.Justify(s.Center), s.Width(44), s.Height(44), s.Radius(12), s.Background(d.Raised), s.Margin(0, 0, 16)).Children(func() {
			ui.Icon(d.Icon(icon)).Style(s.FontSize(20), s.TextColor(d.Secondary))
		})
		ui.Text(title).Style(heading)
		ui.Text(detail).Style(s.FontSize(15), s.FixedLineHeight(24), s.TextColor(d.Secondary), s.Margin(4, 0, 0), s.TextAlign(s.Center), s.MaxWidth(384))
		if action != nil {
			ui.Row().Style(s.Margin(16, 0, 0)).Children(action)
		}
	})
}

func Characters(db *sqlite.DB, bookID int64, reload *ui.Signal[int]) {
	book{db, bookID}.characters(false, reload)
}
func CharacterSidebar(db *sqlite.DB, bookID int64) {
	book{db, bookID}.characters(true, ui.NewSignal(0))
}

func characterInitial(name string) string {
	for _, r := range strings.TrimSpace(name) {
		return string(r)
	}
	return ""
}

func avatar(p person, size float32, round bool) {
	radius := float32(8)
	if round {
		radius = size / 2
	}
	style := s.Of(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(radius))
	if p.avatar != "" {
		if bitmap, err := ui.DecodeBitmapScaled([]byte(p.avatar), 128); err == nil {
			ui.Image(bitmap).Fit(ui.Cover).Style(style)
			return
		}
	}
	label := characterInitial(p.name)
	if label == "" {
		label = locales.StudioCharacterInitial()
	}
	ui.Box().Style(style, s.Background(d.Primary.Alpha(.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
		ui.Text(label).Style(s.TextColor(d.Primary), s.FontWeight(600), s.FontSize(min(17.14, max(12.86, size*.3125))))
	})
}

func (b book) characters(sidebar bool, reload *ui.Signal[int]) {
	edit := ui.NewSignal[*person](nil)
	trash := ui.NewSignal[*person](nil)
	var selected int64
	view := ui.NewSignal(graphCamera{})
	// The open list promotes edited characters while a fresh visit uses
	// creation order.
	edited := map[int64]int{}
	sequence := 0
	remove := func(p *person) error {
		return change(b.db, "UPDATE characters SET trashed=1 WHERE id=? AND book_id=?", p.id, b.id)
	}
	refresh := func() { reload.Update(func(i int) int { return i + 1 }) }
	create := func() { edit.Set(&person{}) }
	ui.Watch(ui.Current().WindowActive().Get, func(active, before bool) {
		if active && !before {
			refresh()
		}
	})
	body := ui.Box().Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Align(s.Stretch))
	if !sidebar {
		body.Style(s.Columns(s.Tracks(s.Fr(.55).Min(220), s.Fr(1.65))), s.Gap(20), s.Padding(0, 0, 16, 0))
	}
	body.Children(func() {
		ui.DynamicOn(reload.Get, func(int) {
			people, err := b.people()
			if err != nil {
				showError(err)
				return
			}
			slices.SortStableFunc(people, func(a, b person) int { return edited[b.id] - edited[a.id] })
			if sidebar {
				sidebarPeople(people, create, edit.Set, func(p *person) {
					if err := remove(p); err != nil {
						d.Error(ui.Current(), err.Error())
						return
					}
					refresh()
				})
				return
			}
			current := 0
			for i, p := range people {
				if p.id == selected {
					current = i
				}
			}
			if selected == 0 && len(people) > 0 {
				selected = people[current].id
			}
			chosen := ui.NewSignal(current)
			ui.Column().Style(s.MinHeight(0), s.MinWidth(0), s.Padding(4, 0, 0, 0)).Children(func() {
				d.DetailHeader(locales.StudioCharacterList(), locales.CharacterCount(len(people)), locales.StudioNewCharacter(), create)
				if len(people) == 0 {
					empty("users", locales.StudioNoCharacters(), locales.StudioNoCharactersHint(), func() {
						withIcon("plus", locales.StudioNewCharacter()).Style(s.Height(28), s.Radius(6), s.Padding(0, 10)).OnClick(create)
					})
					return
				}
				ui.ScrollView().Label(locales.StudioCharacterList()).Style(s.MinHeight(0), s.Grow(1)).Children(func() {
					for i, p := range people {
						actions := func(m *ui.Menu) {
							d.Menu(m)
							m.Item(locales.StudioEditCharacter()).OnClick(func() { edit.Set(&p) })
							m.Separator()
							m.Item(locales.MoveToTrash()).Danger().OnClick(func() { trash.Set(&p) })
						}
						ui.Row().Style(s.Padding(8), s.Align(s.Start), s.Radius(8), d.Colors, s.MinHeight(76), s.Hover(s.Background(d.Raised.Alpha(.7))),
							s.When(func() bool { return chosen.Get() == i }, s.Background(d.Primary.Alpha(.1)))).PopoverMenu(actions).Children(func() {
							ui.Row().Label(locales.StudioCharacterLabel(p.name)).Role(ui.RoleButton).Style(s.Grow(1), s.MinWidth(0), s.Padding(4), s.Align(s.Start), s.Gap(12)).OnClick(func() {
								selected = p.id
								chosen.Set(i)
							}).Children(func() {
								avatar(p, 48, false)
								ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(4)).Children(func() {
									ui.Row().Style(s.Gap(8)).Children(func() {
										ui.Text(p.name).Style(heading, s.FontWeight(500), s.MaxLines(1), s.MinWidth(0), s.TextColor(func() s.Color {
											if chosen.Get() == i {
												return d.Primary
											}
											return d.Text
										}))
										if p.role != "" {
											ui.Text(p.role).Style(s.MaxLines(1), micro, s.Padding(2, 6), s.Radius(9), s.Background(d.Raised), s.TextColor(d.Secondary))
										}
									})
									desc := p.bio
									if desc == "" {
										desc = locales.StudioNoBio()
									}
									ui.Text(desc).Style(caption, s.FixedLineHeight(20), s.MaxLines(2))
								})
							})
							d.MenuButton(locales.StudioCharacterActions(p.name), actions).Style(s.Width(28)).Children(func() { ui.Icon(d.Icon("dots-vertical")).Style(s.FontSize(16)) })
						})
					}
				})
			})
			ui.Row().Style(s.Align(s.Stretch), s.MinWidth(0), s.MinHeight(0), s.BorderWidth(0, 0, 0, 1), s.BorderColor(d.Border), s.Padding(0, 0, 0, 20)).Children(func() {
				if len(people) == 0 {
					empty("link", locales.StudioNoRelations(), locales.StudioNoRelationsHint(), nil)
					return
				}
				links, err := b.relationships()
				if err != nil {
					showError(err)
					return
				}
				graph := characterGraph{
					book: b, people: people, view: view,
					selectPerson: func(i int) { selected = people[i].id; chosen.Set(i) },
					editPerson:   edit.Set, refresh: refresh,
				}
				graph.render(chosen, links)
			})
		})
	})
	ui.DialogFor(edit, func(p *person, panel ui.Element) {
		b.characterForm(panel, *p, sidebar, func() { edit.Set(nil) }, func(id int64) {
			if p.id == 0 {
				view.Set(graphCamera{})
			}
			sequence++
			edited[id] = sequence
			refresh()
		})
	})
	ui.DialogFor(trash, func(p *person, panel ui.Element) {
		d.Modal(panel)
		confirmDelete(panel, locales.MoveToTrash(), locales.StudioTrashCharacter(p.name), locales.MoveToTrash(), func() { trash.Set(nil) }, func() error {
			return remove(p)
		}, refresh)
	})
}

func sidebarPeople(people []person, create func(), edit, trash func(*person)) {
	ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(4, 0)).Children(func() {
		ui.Row().Style(s.Height(36), s.Gap(8), s.Padding(0, 8)).Children(func() {
			ui.Icon(d.Icon("users")).Style(s.FontSize(16), s.TextColor(d.Muted))
			ui.Text(locales.BooksCharacters()).Style(meta, s.FontWeight(500))
			ui.Spacer()
			ui.Textf("%d", len(people)).Style(meta, s.FontWeight(500))
			iconButton("plus", locales.StudioNewCharacter(), 28, create)
		})
		for _, p := range people {
			ui.Row().Group().Style(d.Colors, s.Gap(8), s.Padding(8), s.Radius(8), s.Hover(s.Background(d.Raised.Alpha(.7)))).Children(func() {
				ui.Row().Role(ui.RoleButton).Label(locales.StudioCharacterLabel(p.name)).OnClick(func() { edit(&p) }).Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
					avatar(person{name: p.name}, 28, true)
					ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
						ui.Text(p.name).Style(small, s.FontWeight(500), s.MaxLines(1))
						role := p.role
						if role == "" {
							role = locales.StudioNoRole()
						}
						ui.Text(role).Style(meta, s.MaxLines(1))
					})
				})
				iconButton("trash", locales.StudioDeleteCharacter(), 24, func() { trash(&p) }).Style(reveal)
			})
		}
	})
}

var inputStyle = s.Of(s.FontSize(15), s.FontWeight(445), s.FixedLineHeight(21.4), s.Padding(8, 12), s.Background(d.Surface), s.TextColor(d.Text), s.BorderWidth(1), s.BorderColor(d.Border), s.Radius(8), s.FocusWithin(s.BorderColor(d.Primary), s.Shadow(s.BoxShadow{Spread: 1, Color: d.Primary.Alpha(.3)})))

func form(panel ui.Element, title string, close func(), fields func()) {
	size := ui.Current().Size()
	panel.Label(title).Style(d.Card, s.Radius(16), s.Width(func() float32 { return min(512, size.Get().Width-40) }), s.Padding(0), s.Gap(0))
	ui.Row().Style(s.Height(48), s.Padding(0, 16), s.BorderWidth(0, 0, 1), s.BorderColor(d.Border)).Children(func() {
		ui.Text(title).Style(heading, s.Grow(1), s.MaxLines(1))
		iconButton("x", locales.Close(), 32, close)
	})
	ui.Column().Style(s.Overflow(s.Scroll), s.MaxHeight(func() float32 { return size.Get().Height * .7 }), s.Padding(16), s.Gap(16)).Children(fields)
}

func field(label string, style s.Attr, control func()) {
	ui.Column().Style(s.Gap(6)).Children(func() {
		ui.Text(label).Style(style)
		control()
	})
}

func withIcon(icon, title string) ui.Element {
	return ui.Button("").Label(title).Style(d.Button, small, s.Height(32), s.Padding(0, 12)).Children(func() {
		ui.Icon(d.Icon(icon)).Style(s.FontSize(16))
		ui.Text(title)
	})
}

func dialogActions(status *ui.Signal[string], action string, close func(), save func() error, refresh func(), disabled func() bool) func() {
	commit := func() {
		if err := save(); err != nil {
			status.Set(err.Error())
			return
		}
		close()
		refresh()
	}
	ui.Show(func() bool { return status.Get() != "" }, func() { ui.Text(status).Style(s.TextColor(d.Danger), s.Padding(0, 16, 8)) })
	ui.Row().Style(s.Gap(8), s.Justify(s.End), s.Padding(12, 16), s.BorderWidth(1, 0, 0), s.BorderColor(d.Border)).Children(func() {
		cancel := ui.Button(locales.Cancel()).Style(d.Button, small, s.Height(32), s.Padding(0, 12)).OnClick(close)
		submit := ui.Button(action).Style(d.PrimaryButton, small, s.Height(32), s.Padding(0, 12), s.Disabled(s.Opacity(.6))).OnClick(commit)
		if disabled != nil {
			submit.Disabled(disabled)
		} else {
			submit.Style(s.Background(d.Danger), s.Hover(s.Background(d.Danger.Alpha(.85))))
			cancel.Focus()
		}
	})
	return commit
}

func confirmDelete(panel ui.Element, title, detail, action string, close func(), remove func() error, refresh func()) {
	form(panel, title, close, func() {
		ui.Text(detail).Style(s.FontSize(15), s.FixedLineHeight(24), s.TextColor(d.Secondary))
	})
	dialogActions(ui.NewSignal(""), action, close, remove, refresh, nil)
}
