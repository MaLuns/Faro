package design

import (
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

var (
	pageStart = s.Of(s.Y(22), s.Opacity(0))
	pageEntry = s.Of(
		ui.Animate(&ui.Transition{
			Animation: ui.Animation{Duration: 250 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .6, 1)},
			Opacity:   true, Pose: true, AfterExits: true,
			ExitDuration: 220 * time.Millisecond, ExitEase: ui.CubicBezier(.4, 0, 1, 1),
		}),
		s.Enter(pageStart),
	)
	pageMotion = s.Of(pageEntry, s.Exit(s.Y(28), s.Opacity(0)))
	holdPage   = s.Of(ui.Animate(&ui.Transition{AfterExits: true}), s.Enter(s.Opacity(1)))
	sheetBlur  = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 145 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}})
	// Reveal the background near the end of the exit so headings don't overlap.
	sheetReveal = ui.Animate(&ui.Transition{Animation: ui.Animation{Delay: 85 * time.Millisecond, Duration: 135 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, 1, 1)}})
)

// FullscreenPage replaces the current view, waiting for an outgoing page.
func FullscreenPage(content func()) {
	pagePanel(true).Children(content)
}

func pagePanel(enter bool) ui.Element {
	c := ui.Current()
	page := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.MinHeight(0), s.MinWidth(0), s.Overflow(s.Clip), s.Background(Background))
	if enter {
		// InView changes after the first frame is presented. Hold the start
		// pose through construction and layout, independent of the content.
		shown := page.InView(ui.InViewOptions{})
		page.Style(s.When(func() bool { return !shown.Get() && !c.Preferences().ReduceMotion }, pageStart))
	}
	return page.Style(s.When(func() bool { return !c.Preferences().ReduceMotion }, pageMotion))
}

// SheetFor presents a full-window sheet for a nonzero item. The underlying
// view stays mounted at its scroll position, inert until the sheet closes.
func SheetFor[T comparable](item *ui.Signal[T], base func(), content func(T, func())) {
	var zero T
	c := ui.Current()
	covered := func() bool { return item.Get() != zero }
	glass := func() bool { return !c.Preferences().ReduceTransparency }
	dismiss := func() { item.Set(zero) }

	// On return from another page only the outer container is its sibling.
	// Let it wait for the exit and bring an already open sheet back with it.
	entry := holdPage
	if item.Peek() != zero && !ui.Untrack(c.Preferences).ReduceMotion {
		entry = pageEntry
	}
	stack := ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), entry)
	mounted := stack.InView(ui.InViewOptions{})
	stack.Children(func() {
		ui.Column().IgnoreInput(covered).AccessHidden(covered).Style(s.Width(s.Fill), s.Height(s.Fill),
			s.When(func() bool { return covered() && glass() }, s.Blur(22)),
			s.Dynamic(func() s.Attr {
				if c.Preferences().ReduceMotion || !glass() {
					return s.Of()
				}
				if covered() {
					return sheetBlur
				}
				return sheetReveal
			})).Children(base)
		ui.DynamicOn(item.Get, func(value T) {
			if value == zero {
				return
			}
			ui.Shortcut(0, ui.KeyEscape, dismiss)
			pagePanel(mounted.Peek()).Style(s.Position(s.Absolute), s.Insets(0),
				s.When(glass, s.Background(Background.Alpha(.46)))).Children(func() { content(value, dismiss) })
		})
	})
}
