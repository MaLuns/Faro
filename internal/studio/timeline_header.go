package studio

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

func (t *timeline) header(add func()) {
	edit := ui.NewSignal[*storyLine](nil)
	remove := ui.NewSignal(false)
	menu := func(m *ui.Menu) {
		d.Menu(m)
		for _, line := range t.tracks {
			m.Item(line.name).Radio(line.active).OnClick(func() {
				if line.active || !t.flush() {
					return
				}
				if err := line.selectLine(); err != nil {
					d.Error(t.ctx, err.Error())
					return
				}
				t.finish()
			})
		}
		m.Separator()
		m.Item(locales.StudioNewTimeline()).OnClick(func() {
			if t.flush() {
				edit.Set(&storyLine{})
			}
		})
		m.Item(locales.StudioRenameTimeline()).OnClick(func() {
			if t.flush() {
				edit.Set(&t.storyLine)
			}
		})
		if !t.main {
			m.Separator()
			m.Item(locales.StudioDeleteTimeline()).Danger().OnClick(func() {
				if t.flush() {
					remove.Set(true)
				}
			})
		}
	}
	d.DetailHeaderRow(locales.StudioAddEvent(), add, func() {
		ui.ButtonBase().Label(locales.StudioSwitchTimeline()).Tooltip(locales.StudioManageTimeline()).PopoverMenuButton(menu, ui.PopoverMenuButtonOptions{
			Placement: ui.Placement{Align: s.Start, Offset: 4},
		}).Style(d.Ghost, s.Height(28), s.MinWidth(0), s.MaxWidth(288), s.Gap(4), s.Padding(0, 6), s.Margin(0, 0, 0, -6), s.Radius(5)).Children(func() {
			ui.Text(t.name).Style(d.DetailLabel, s.MinWidth(0), s.MaxLines(1))
			ui.Icon(d.Icon("chevron-down")).Style(s.FontSize(13), s.TextColor(d.Muted))
		})
		ui.Spacer()
		ui.DynamicOn(t.data.Get, func(data *timelineData) {
			draft := t.draft
			if draft != nil && !t.deleting {
				ui.Text(draft.statusText).Style(d.DetailLabel, s.TextColor(d.Primary))
			}
			ui.Text(func() string {
				n := len(data.events)
				if draft != nil && draft.original.id == 0 && draft.saved.Get().id > 0 {
					n++
				}
				return locales.StudioEventCount(n)
			}).Style(d.DetailLabel, s.NoShrink(true))
		})
	})
	ui.DialogFor(edit, func(line *storyLine, panel ui.Element) {
		d.Modal(panel)
		close := func() { edit.Set(nil) }
		title, action, save := locales.StudioNewTimeline, locales.StudioCreate, t.createLine
		if line.lineID != 0 {
			title, action, save = locales.StudioRenameTimeline, locales.Save, line.rename
		}
		name, status := ui.NewSignal(line.name), ui.NewSignal("")
		var submit func()
		form(panel, title(), close, func() {
			field(locales.StudioTimelineName(), caption, func() {
				ui.TextInput(name).MaxLength(lineNameLimit).Placeholder(locales.StudioTimelineExample()).OnSubmit(func() { submit() }).Label(locales.StudioTimelineName()).Style(inputStyle, s.Height(40)).Focus()
			})
		})
		submit = dialogActions(status, action(), close, func() error { return save(name.Peek()) }, t.finish, func() bool { return strings.TrimSpace(name.Get()) == "" })
	})
	ui.Dialog(remove, func(panel ui.Element) {
		d.Modal(panel)
		confirmDelete(panel, locales.StudioDeleteTimeline(), locales.StudioDeleteTimelineHint(t.name, t.tracks[0].name), locales.Delete(), func() { remove.Set(false) }, t.deleteLine, t.finish)
	})
}
