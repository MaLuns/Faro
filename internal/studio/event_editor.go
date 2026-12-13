package studio

import (
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type eventStatus uint8

const (
	eventIdle eventStatus = iota
	eventEmpty
	eventSaving
	eventSaved
	eventFailed
)

func (v *eventDraft) statusText() string {
	switch v.status.Get() {
	case eventEmpty:
		return locales.StudioEmptyEvent()
	case eventSaving:
		return locales.StudioSaving()
	case eventSaved:
		return locales.Saved()
	case eventFailed:
		return locales.SaveFailed()
	}
	return ""
}

// A new card keeps its temporary layout ID while the user types. Only the
// first write inserts a row. Later saves, including cancel, use the real ID.
type eventDraft struct {
	title, body, moment *ui.Signal[string]
	original            event
	saved               *ui.Signal[event]
	status              *ui.Signal[eventStatus]
	timer, deadline     func()
}

func (v *eventDraft) value() event {
	return event{v.saved.Peek().id, v.moment.Peek(), v.title.Peek(), v.body.Peek()}
}

func (v *eventDraft) stop() {
	if v.timer != nil {
		v.timer()
		v.timer = nil
	}
	if v.deadline != nil {
		v.deadline()
		v.deadline = nil
	}
}

func (t *timeline) edit(v event, deleting bool) {
	if !t.flush() {
		return
	}
	t.selected, t.deleting = v.id, deleting
	if v.id == 0 {
		t.selected = -1
		t.lastFocus = 0
	}
	t.draft = &eventDraft{
		title: ui.NewSignal(v.title), body: ui.NewSignal(v.body), moment: ui.NewSignal(v.moment),
		original: v, saved: ui.NewSignal(v), status: ui.NewSignal(eventIdle),
	}
	t.reload()
}

func (t *timeline) finish() {
	t.draft = nil
	t.selected = 0
	t.deleting = false
	t.reload()
}

func (t *timeline) saveAndFinish() {
	if t.draft != nil && t.flush() {
		t.finish()
	}
}

// Only write the draft. Rebuilding the strip here would reset focus, IME
// composition and the current text selection on every automatic save.
func (t *timeline) flush() bool {
	v := t.draft
	if v == nil {
		return true
	}
	v.stop()
	next, prev := v.value(), v.saved.Peek()
	if next == prev {
		return true
	}
	var err error
	// A plus on a time point prefills its date. It isn't a new event
	// until the user actually writes something.
	prefilled := v.original.id == 0 && strings.TrimSpace(next.moment) == v.original.moment && strings.TrimSpace(next.title) == "" && strings.TrimSpace(next.body) == ""
	if next.empty() || prefilled {
		if v.original.id != 0 {
			v.status.Set(eventEmpty)
			return true
		}
		if prev.id != 0 {
			err = t.deleteEvent(prev.id)
		}
		next.id = 0
	} else {
		err = t.saveEvent(&next)
	}
	if err != nil {
		v.status.Set(eventFailed)
		d.Error(t.ctx, err.Error())
		return false
	}
	v.saved.Set(next)
	if next.id == 0 {
		v.status.Set(eventIdle)
	} else {
		v.status.Set(eventSaved)
	}
	return true
}

func (t *timeline) cancelEdit() {
	v := t.draft
	v.stop()
	// Cancel reverts the entire edit, even if the pause timer already ran.
	if saved := v.saved.Peek(); saved != v.original && saved.id != 0 {
		var err error
		if v.original.id == 0 {
			err = t.deleteEvent(saved.id)
		} else {
			err = t.saveEvent(&v.original)
		}
		if err != nil {
			d.Error(t.ctx, err.Error())
			return
		}
	}
	t.finish()
}

func (t *timeline) editor(card ui.Element) {
	v := t.draft
	name := locales.StudioEditTimelineEvent
	if v.original.id == 0 {
		name = locales.StudioAddTimelineEvent
	}
	submit := t.saveAndFinish
	if t.deleting {
		name = locales.StudioDeleteTimelineEvent
		submit = func() {
			if err := t.deleteEvent(v.original.id); err != nil {
				d.Error(t.ctx, err.Error())
				return
			}
			t.finish()
		}
	}
	// Give the padding its own press target so it never starts a canvas click.
	card.Label(name).Focusable().Style(s.BorderColor(d.Primary)).OnFocusLeave(func() {
		if t.draft == v {
			t.flush()
		}
	}).OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyEscape {
			t.cancelEdit()
			return true
		}
		if k.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			switch k.Key {
			case ui.KeyEnter:
				submit()
				return true
			case ui.KeyS:
				t.flush()
				return true
			}
		}
		return false
	}).Children(func() {
		if t.deleting {
			ui.Text(v.original.label()).Style(heading, s.Height(20))
			ui.Text(locales.StudioDeleteEventQuestion()).Style(caption, s.Grow(1))
			ui.Row().Style(s.Height(24), s.Gap(4)).Children(func() {
				ui.Text(eventGroup{moment: v.original.moment}.label()).Style(caption, s.TextColor(d.Muted), s.Grow(1))
				iconButton("x", locales.StudioCancelDelete(), 20, t.cancelEdit).Focus()
				iconButton("trash", locales.StudioConfirmDelete(), 20, submit).Style(s.TextColor(d.Danger))
			})
			return
		}
		t.fields(v)
	})
}

func (t *timeline) fields(v *eventDraft) {
	changed := func() {
		if v.value() == v.saved.Peek() {
			v.stop()
			v.status.Set(eventIdle)
			return
		}
		v.status.Set(eventSaving)
		if v.timer != nil {
			v.timer()
		}
		write := func() { t.flush() }
		v.timer = t.ctx.After(t.saveDelay, write)
		if v.deadline == nil {
			v.deadline = t.ctx.After(max(t.saveDelay, 5*time.Second), write)
		}
	}
	ui.TextInputBase(v.title).MaxLength(200).Placeholder(locales.StudioEventTitle()).OnChange(changed).OnSubmit(t.saveAndFinish).Label(locales.StudioEventTitle()).Style(heading, s.FixedLineHeight(20), s.Height(20)).Focus()
	ui.TextAreaBase(v.body).MaxLength(20000).Placeholder(locales.StudioEventHint()).OnChange(changed).OnSubmit(t.saveAndFinish).Label(locales.StudioEventDescription()).Style(caption, s.Grow(1), s.MinHeight(0), s.FixedLineHeight(20))
	ui.TextInputBase(v.moment).MaxLength(120).Placeholder(locales.StudioStoryTime()).OnChange(changed).OnSubmit(t.saveAndFinish).Label(locales.StudioStoryTime()).Style(caption, s.TextColor(d.Muted), s.Height(24), s.MinWidth(0))
}
