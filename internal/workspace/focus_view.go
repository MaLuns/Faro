package workspace

import (
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/locales"
)

func (m *manuscript) modeButtons(setup *ui.Signal[bool]) {
	empty := func() bool { return m.current.Get() == nil }
	ui.DynamicOn(m.zen.Get, func(zen bool) {
		icon, title := "arrows-maximize", locales.FocusEnterZen
		if zen {
			icon, title = "layout-navbar-expand", locales.FocusLeaveZen
		}
		d.IconButton(icon, title, m.toggleZen).KeepFocus().Disabled(empty).Checked(zen).
			Style(s.TextColor(d.Muted), s.Hover(s.TextColor(d.Text)), s.Checked(s.TextColor(d.Primary), s.Background(d.Primary.Alpha(.1))))
	})
	d.IconButton("lock", locales.FocusRoom, func() { setup.Set(true) }).KeepFocus().Disabled(empty).
		Style(s.TextColor(d.Muted), s.Hover(s.TextColor(d.Text)))
}

func goalValue(checked bool, input string) int {
	if !checked {
		return 0
	}
	n, err := strconv.ParseUint(input, 10, 32)
	if err != nil || n == 0 {
		return -1
	}
	return int(n)
}

func goalField(checked *ui.Signal[bool], input *ui.Signal[string], label, field, unit string, hint func() string) {
	ui.Column().Style(s.Gap(5)).Children(func() {
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Checkbox(checked, label).Style(s.FontSize(14), s.FontWeight(500))
			ui.Spacer()
			ui.TextInput(input).MaxLength(8).Label(field).Disabled(func() bool { return !checked.Get() }).
				Style(s.Height(32), s.Width(105), s.FontSize(14), s.TextAlign(s.End), s.Radius(7))
			ui.Text(unit).Style(d.Caption, s.Width(42))
		})
		ui.Text(hint).Style(d.Caption, s.FixedLineHeight(18))
	})
}

func focusOption(value *ui.Signal[bool], title string, hint func() string) {
	ui.Row().Style(s.Gap(14)).Children(func() {
		ui.Column().Style(s.Gap(4), s.Grow(1), s.MinWidth(0)).Children(func() {
			ui.Text(title).Style(s.FontSize(14), s.FontWeight(500))
			ui.Text(hint).Style(d.Caption, s.FixedLineHeight(18))
		})
		d.Switch(value, title)
	})
}

func estimatedEnd(now, end time.Time) string {
	layout := "15:04"
	if now.Format(time.DateOnly) != end.Format(time.DateOnly) {
		layout = "01-02 15:04"
	}
	return locales.FocusEnd(end.Format(layout))
}

func (m *manuscript) focusSetup(open *ui.Signal[bool]) {
	ui.Dialog(open, func(panel ui.Element) {
		d.Modal(panel)
		panel.Label(locales.FocusRoom).Style(s.Width(480), s.MaxHeight(s.Fill), s.Padding(0), s.Gap(0), s.Radius(16), s.Background(d.Surface), s.Overflow(s.Clip))
		c := ui.Current()
		count, timed := ui.NewSignal(false), ui.NewSignal(true)
		words, minutes := ui.NewSignal("1000"), ui.NewSignal("25")
		all, early, auto := ui.NewSignal(false), ui.NewSignal(true), ui.NewSignal(true)
		clock := ui.NewSignal(c.Now())
		ui.Watch(clock.Get, func(now, _ time.Time) {
			// Refresh the estimated finish and daily allowance at the next minute.
			next := now.Truncate(time.Minute).Add(time.Minute)
			ui.OnCleanup(c.After(next.Sub(now), func() { clock.Set(c.Now()) }))
		})
		goals := ui.NewMemo(func() focusGoals {
			return focusGoals{
				words: goalValue(count.Get(), words.Get()), minutes: goalValue(timed.Get(), minutes.Get()),
				coverAll: all.Get(), early: early.Get(), auto: auto.Get(),
			}
		})
		problem := func() string { return m.goalProblem(goals.Get()) }
		cancel := func() { open.Set(false) }
		ui.Row().Style(s.Height(54), s.Padding(0, 18), s.Gap(9), s.NoShrink(true)).Children(func() {
			ui.Icon(d.Icon("lock")).Style(s.FontSize(18), s.TextColor(d.Primary))
			ui.Text(locales.FocusRoom).Style(d.Heading, s.FontSize(16))
			ui.Spacer()
			d.IconButton("x", locales.Close, cancel)
		})
		ui.Divider().Style(d.Line)
		ui.Column().Style(s.Padding(16, 20, 20), s.Gap(16), s.MinHeight(0), s.Overflow(s.Scroll)).Children(func() {
			ui.Text(locales.FocusGoals).Style(s.FontSize(13), s.TextColor(d.Secondary))
			goalField(count, words, locales.FocusWords(), locales.FocusWordInput(), locales.StudioWordUnit(), locales.FocusWordHint)
			goalField(timed, minutes, locales.FocusMinutes(), locales.FocusMinuteInput(), locales.StudioMinuteUnit(), func() string {
				hint := locales.FocusTimeHint()
				if n := goals.Get().minutes; n > 0 {
					now := clock.Get()
					hint += "  " + estimatedEnd(now, now.Add(time.Duration(n)*time.Minute))
				}
				return hint
			})
			ui.Divider().Style(d.Line)
			focusOption(all, locales.FocusAllScreens(), locales.FocusAllHint)
			focusOption(early, locales.FocusEarlyAllowed(), func() string {
				if !early.Get() {
					return locales.FocusLocked()
				}
				return locales.FocusEarlyCount(dailyEarlyExits, exitsToday(clock.Get()).remaining())
			})
			focusOption(auto, locales.FocusAuto(), locales.FocusAutoHint)
		})
		ui.Divider().Style(d.Line)
		ui.Row().Style(s.Padding(14, 20), s.Gap(10), s.NoShrink(true)).Children(func() {
			ui.Text(problem).Role(ui.RoleAlert).Style(d.Caption, s.TextColor(d.Danger), s.MinWidth(0), s.Grow(1))
			ui.Button(locales.Cancel).Style(d.Button, s.NoShrink(true)).OnClick(cancel)
			ui.Button(locales.FocusStart).Style(d.PrimaryButton, s.NoShrink(true)).Disabled(func() bool { return problem() != "" }).OnClick(func() {
				g := goals.Peek()
				cancel()
				m.startRoom(g, c.Now())
			})
		})
	})
}

func (r *focusRoom) controls() {
	c := ui.Current()
	done := func() bool { return r.progress.Get().done }
	ui.Row().Style(s.Gap(10), s.Padding(0, 4), s.NoShrink(true), s.FontSize(12), s.TextColor(d.Secondary)).Children(func() {
		ui.Show(done, func() {
			ui.Icon(d.Icon("circle-check")).Style(s.FontSize(16), s.TextColor(d.Success))
			ui.Text(locales.FocusDone).Role(ui.RoleStatus).Style(s.TextColor(d.Success))
		}, func() {
			if r.goals.words > 0 {
				ui.Text(func() string { return locales.FocusProgress(max(0, r.progress.Get().words), r.goals.words) }).Style(s.FontWeight(500))
			}
			if r.goals.minutes > 0 {
				ui.Icon(d.Icon("clock")).Style(s.FontSize(15))
				ui.Text(func() string {
					return editor.FormatDuration(int64(r.progress.Get().secondsLeft))
				})
				ui.Show(func() bool { return r.progress.Get().secondsLeft > 0 }, func() {
					ui.Text(estimatedEnd(c.Now(), r.end))
				})
			}
		})
		ui.Button("").Label(locales.FocusExit).KeepFocus().Style(d.Ghost, s.Gap(6), s.Height(30), s.TextColor(d.Primary), s.Background(d.Primary.Alpha(.09)), s.Hover(s.Background(d.Primary.Alpha(.16)))).OnClick(r.requestExit).Children(func() {
			ui.DynamicOn(done, func(complete bool) {
				if complete {
					ui.Icon(d.Icon("lock-open")).Style(s.FontSize(15))
					ui.Text(locales.FocusExit)
				} else {
					ui.Icon(d.Icon("lock")).Style(s.FontSize(15))
					if r.goals.early {
						ui.Text(locales.FocusEarly)
					} else {
						ui.Text(locales.FocusRoom)
					}
				}
			})
		})
	})
	ui.Dialog(r.confirm, func(panel ui.Element) {
		d.Modal(panel)
		panel.Style(s.Width(388), s.Gap(12), s.Padding(20), s.Radius(14))
		ui.Text(locales.FocusRoom).Style(d.Heading, s.FontSize(16))
		left := exitsToday(c.Now()).remaining()
		switch {
		case !r.goals.early:
			ui.Text(locales.FocusLocked)
		case left == 0:
			ui.Text(locales.FocusSpent)
		default:
			ui.Text(locales.FocusExitPrompt)
			ui.Text(locales.FocusEarlyCount(dailyEarlyExits, left)).Style(d.Caption)
		}
		ui.Row().Style(s.Justify(s.End), s.Gap(10), s.MarginTop(6)).Children(func() {
			if r.goals.early && left > 0 {
				ui.Button(locales.FocusConfirm).Style(d.Button).OnClick(func() { notify(r.leaveEarly(c.Now())) })
			}
			ui.Button(locales.ContinueWriting).Style(d.PrimaryButton).OnClick(func() { r.confirm.Set(false) }).Focus()
		})
	})
}
