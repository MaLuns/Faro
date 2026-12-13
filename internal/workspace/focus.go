package workspace

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

const (
	dailyEarlyExits = 3
	bulkEditWords   = 100
)

type focusGoals struct {
	words, minutes        int
	coverAll, early, auto bool
}

type focusProgress struct {
	words, secondsLeft int
	done               bool
}

type focusRoom struct {
	owner    *manuscript
	goals    focusGoals
	end      time.Time
	progress *ui.Signal[focusProgress]
	confirm  *ui.Signal[bool]
}

// One room for the application, including books in separate windows.
func (m *manuscript) room() *focusRoom {
	if r := m.workspace.room.Get(); r != nil && r.owner == m {
		return r
	}
	return nil
}

func (r *focusRoom) window() *mygo.Window {
	w := r.owner.workspace
	if child := w.editors[r.owner.book.ID]; child != nil {
		return child.window
	}
	return w.main
}

func (m *manuscript) goalProblem(g focusGoals) string {
	if g.words == 0 && g.minutes == 0 {
		return locales.FocusNeedGoal()
	}
	if g.words < 0 || g.minutes < 0 {
		return locales.FocusInvalid()
	}
	t := m.current.Get()
	if t == nil || g.words > 0 && findNode(m.nodes.Get(), t.nodeID).Kind != "chapter" {
		return locales.FocusNeedChapter()
	}
	return ""
}

func (m *manuscript) startRoom(g focusGoals, now time.Time) {
	if m.workspace.room.Peek() != nil || m.goalProblem(g) != "" {
		return
	}
	r := &focusRoom{
		owner: m, goals: g,
		end:      now.Round(0).Add(time.Duration(g.minutes) * time.Minute),
		progress: ui.NewSignal(focusProgress{secondsLeft: g.minutes * 60}),
		confirm:  ui.NewSignal(false),
	}
	m.current.Peek().session.Focus()
	m.workspace.room.Set(r)
}

// Use the wall clock, including time asleep. A delayed tick must not extend a goal.
func (r *focusRoom) advance(now time.Time, delta int) {
	p := r.progress.Peek()
	if p.done {
		return
	}
	p.words += delta
	if p.secondsLeft > 0 {
		left := max(0, r.end.Sub(now.Round(0)))
		p.secondsLeft = int((left + time.Second - 1) / time.Second)
	}
	p.done = p.secondsLeft == 0 && p.words >= r.goals.words
	r.progress.Set(p)
	if p.done {
		r.confirm.Set(false)
		if r.goals.auto {
			r.owner.workspace.room.Set(nil)
			d.NotifySuccess(ui.Current(), locales.FocusDone())
		}
	}
}

func (r *focusRoom) track() {
	c := ui.Current()
	r.advance(c.Now(), 0)
	if r.progress.Peek().done {
		return
	}
	if r.progress.Peek().secondsLeft > 0 {
		var stop func()
		var tick func()
		tick = func() {
			r.advance(c.Now(), 0)
			if r.progress.Peek().secondsLeft > 0 {
				stop = c.After(time.Second, tick)
			}
		}
		stop = c.After(time.Second, tick)
		ui.OnCleanup(func() { stop() })
	}
	if r.goals.words == 0 {
		return
	}
	m := r.owner
	ui.Watch(m.current.Get, func(t, _ *tab) {
		if t == nil || findNode(m.nodes.Peek(), t.nodeID).Kind != "chapter" {
			return
		}
		// Changing chapters establishes a new baseline without losing prior gains.
		t.session.Document().BreakUndoCoalescing()
		last := t.session.WordCount()
		ui.Watch(t.session.WordCount, func(n, _ int) {
			delta := n - last
			last = n
			// A paste and its undo are both single large document changes.
			if delta != 0 && delta < bulkEditWords && delta > -bulkEditWords {
				r.advance(c.Now(), delta)
			}
		})
	})
}

func (r *focusRoom) requestExit() {
	if r.progress.Peek().done {
		r.owner.workspace.room.Set(nil)
		return
	}
	r.confirm.Set(true)
}

type exitUsage struct {
	Day  string
	Used int
}

func exitsToday(now time.Time) exitUsage {
	var usage exitUsage
	preferences.Get("focus.exits", &usage)
	if day := now.Format(time.DateOnly); usage.Day != day {
		return exitUsage{Day: day}
	}
	return usage
}

func (u exitUsage) remaining() int { return max(0, dailyEarlyExits-u.Used) }

func (r *focusRoom) leaveEarly(now time.Time) error {
	// Recheck when confirming: the goal or the local date may have changed.
	if r.owner.workspace.room.Peek() != r {
		return nil
	}
	r.advance(now, 0)
	if !r.progress.Peek().done {
		u := exitsToday(now)
		if !r.goals.early || u.remaining() == 0 {
			return nil
		}
		next := u
		next.Used++
		if err := preferences.Set("focus.exits", next); err != nil {
			_ = preferences.Set("focus.exits", u)
			return err
		}
	}
	r.owner.workspace.room.Set(nil)
	return nil
}
