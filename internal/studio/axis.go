package studio

import (
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

func (g eventGroup) label() string {
	if g.moment == "" {
		return locales.StudioUnspecifiedTime()
	}
	return g.moment
}

// Cards stack upward and then spill to the right. The navigator below
// allocates the same width to every time point irrespective of card count.
type eventPoint struct {
	start, width, span float32
	rows               int
	id                 int64
}
type eventLayout struct {
	points                 []eventPoint
	viewport, scale, width float32
}

func layoutEvents(groups []eventGroup, w, h, zoom float32) eventLayout {
	l := eventLayout{viewport: w, scale: max(.1, min(zoom, w/280, (h-40)/136))}
	maxRows := max(1, int((h-32)/(l.scale*136+8)))
	for i, g := range groups {
		rows := min(len(g.items), maxRows)
		cols := (len(g.items) + rows - 1) / rows
		width := float32(cols)*(280*l.scale+12) - 12
		span := width
		if i < len(groups)-1 {
			span += 24
		}
		l.points = append(l.points, eventPoint{l.width, width, span, rows, g.items[0].id})
		l.width += span
	}
	l.width = max(l.width, l.points[len(l.points)-1].start+w)
	return l
}

func (l eventLayout) coordinate(offset float32) float64 {
	for i, p := range l.points {
		if offset < p.start+p.span {
			// Smooth scrolling and zoom can stop a fraction of a pixel
			// short of the chosen point. Highlight the card at the edge.
			if i+1 < len(l.points) && l.points[i+1].start-offset < .5 {
				return float64(i + 1)
			}
			return float64(i) + float64((offset-p.start)/p.span)
		}
	}
	return float64(len(l.points) - 1)
}
func (l eventLayout) offset(coordinate float64) float32 {
	i := min(len(l.points)-1, max(0, int(coordinate)))
	p := l.points[i]
	return min(l.width-l.viewport, max(0, p.start+float32(coordinate-float64(i))*p.span))
}

func (t *timeline) goToPoint(g eventGroup, start float32) {
	if t.draft == nil {
		t.scroll.ScrollTo(start, 0, ui.Smooth)
		return
	}
	if !t.flush() {
		return
	}
	// Saving may merge time points. Follow a member of the clicked
	// group that isn't itself changing its story time.
	t.seekEvent = g.items[0].id
	if t.seekEvent == t.selected {
		t.seekEvent = t.draft.saved.Peek().id
		if len(g.items) > 1 {
			t.seekEvent = g.items[1].id
		}
	}
	t.finish()
}

// Keep the same time point in view on reflow, unless a new selection
// needs to be brought into view. Scrolling never rebuilds the cards.
func (t *timeline) restorePosition(groups []eventGroup, l eventLayout) {
	current := ui.Untrack(t.scroll.X)
	x := current
	if t.seekEvent != 0 || t.selected != 0 && t.lastFocus != t.selected {
		for i, g := range groups {
			for j, v := range g.items {
				if v.id == t.seekEvent {
					t.layout, t.lastFocus, t.seekEvent = l, 0, 0
					t.scroll.ScrollTo(l.points[i].start, 0, ui.Smooth)
					return
				}
				if v.id != t.selected {
					continue
				}
				point := l.points[i]
				left := point.start + float32(j/point.rows)*(280*l.scale+12)
				x = min(left, max(x, left+280*l.scale-l.viewport))
			}
		}
	} else if len(t.layout.points) > 0 {
		old := t.layout.coordinate(x)
		index := int(old)
		id := t.layout.points[index].id
		for i, pt := range l.points {
			if pt.id == id {
				old += float64(i - index)
				break
			}
		}
		x = l.offset(old)
	}
	t.layout, t.lastFocus, t.seekEvent = l, t.selected, 0
	// TrackScroll keeps the current offset. Reapplying it would also
	// overwrite a navigation click that just finished an edit.
	if x != current {
		t.scroll.ScrollTo(x, 0)
	}
}

func (t *timeline) strip(groups []eventGroup, l eventLayout) {
	t.restorePosition(groups, l)
	var origin, start float32
	ui.Row().Label(locales.StudioTimelineStrip()).Focusable().Style(s.Grow(1), s.MinHeight(0), s.Overflow(s.ScrollX), s.Align(s.End), s.Padding(0, 0, 8)).
		Scrollbars(false).TrackScroll(t.scroll).OnScroll(func(ev ui.ScrollEvent) bool {
		if ev.Mods&(ui.Cmd|ui.Ctrl) != 0 {
			t.zoom.Set(max(.65, min(1.4, t.zoom.Peek()*float32(math.Exp(-float64(ev.DY)*.002)))))
		} else {
			delta := ev.DY
			if math.Abs(float64(ev.DX)) > math.Abs(float64(delta)) {
				delta = ev.DX
			}
			t.scroll.ScrollTo(t.scroll.X()+delta, 0)
		}
		return true
	}).OnPointer(func(ev ui.PointerEvent) {
		switch ev.Kind {
		case ui.PointerPress:
			start = ev.X
			origin = t.scroll.X() + ev.X
		case ui.PointerMove:
			t.scroll.ScrollTo(origin-ev.X, 0)
		case ui.PointerRelease:
			// A click on empty canvas completes editing. Panning keeps
			// the editor open, as does moving between fields on the card.
			if ev.Button == 0 && math.Abs(float64(ev.X-start)) < 4 {
				t.saveAndFinish()
			}
		}
	}).OnKey(func(ev ui.KeyEvent) bool {
		if t.selected != 0 || ev.Mods != 0 {
			return false
		}
		x := t.scroll.X()
		switch ev.Key {
		case ui.KeyLeft:
			i := int(l.coordinate(x))
			if i > 0 && x < l.points[i].start+.5 {
				prev := l.points[i-1]
				x = prev.start + prev.width - 280*l.scale
			} else {
				x = max(l.points[i].start, x-280*l.scale-12)
			}
		case ui.KeyRight:
			p := l.points[int(l.coordinate(x))]
			x += 280*l.scale + 12
			if x >= p.start+p.width {
				x = p.start + p.span
			}
		case ui.KeyHome:
			x = 0
		case ui.KeyEnd:
			x = l.width
		default:
			return false
		}
		t.scroll.ScrollTo(x, 0)
		return true
	}).Children(func() {
		ui.Row().Style(s.Width(l.width), s.NoShrink(true), s.Align(s.End), s.Gap(24)).Children(func() {
			for i, pt := range l.points {
				t.group(groups, i, pt, l)
			}
		})
	})
}

func (t *timeline) axis(groups []eventGroup, l eventLayout) {
	n := len(groups)
	step := max(112, l.viewport/float32(n))
	cursor := ui.NewSignal(0.0)
	axis := ui.NewScrollState()
	held := false
	ui.Watch(t.scroll.X, func(x, _ float32) {
		v := l.coordinate(x)
		cursor.Set(v)
		if held {
			return
		}
		at := float32(v) * step
		left := axis.X()
		// Keep the active label and event count visible along with the thumb.
		margin := min(step, l.viewport/2)
		if at < left+margin {
			axis.ScrollTo(at-margin, 0)
		} else if at > left+l.viewport-margin {
			axis.ScrollTo(at+margin-l.viewport, 0)
		}
	})
	ui.Row().Label(locales.StudioTimelineNavigation()).Style(s.Height(64), s.Overflow(s.ScrollX), s.NoShrink(true)).TrackScroll(axis).OnClick(t.saveAndFinish).
		OnScroll(func(ev ui.ScrollEvent) bool {
			delta := ev.DY
			if math.Abs(float64(ev.DX)) > math.Abs(float64(delta)) {
				delta = ev.DX
			}
			axis.ScrollTo(axis.X()+delta, 0)
			return true
		}).Children(func() {
		ui.Column().Style(s.Width(step*float32(n)), s.NoShrink(true)).Children(func() {
			last := l.coordinate(l.width - l.viewport)
			seek := func(v float64) { t.scroll.ScrollTo(l.offset(min(last, max(0, v))), 0) }
			slider := ui.Box().Role(ui.RoleSlider).Label(locales.StudioTimeCursor()).Description(locales.StudioCursorHint()).Focusable().Range(0, last, cursor.Get).Step(.1).Value(func() string {
				v := cursor.Get()
				g := groups[int(v)]
				return locales.StudioCursorValue(g.label(), locales.StudioEventCount(len(g.items)), int(math.Round((v-math.Floor(v))*100)))
			}).Style(s.Height(28), s.Width(s.Fill), s.Cursor(s.CursorResizeEW)).Disabled(last <= 0).PassThrough(last <= 0)
			slider.OnKey(func(k ui.KeyEvent) bool {
				if k.Mods != 0 {
					return false
				}
				switch k.Key {
				case ui.KeyLeft:
					seek(cursor.Peek() - .1)
				case ui.KeyRight:
					seek(cursor.Peek() + .1)
				case ui.KeyHome:
					seek(0)
				case ui.KeyEnd:
					seek(last)
				default:
					return false
				}
				return true
			})
			// The pointer may grab either edge of the thumb. As it reaches
			// the viewport boundary keep panning the labels under it.
			c := ui.Current()
			var cancel func()
			var x, grab float32
			stop := func() {
				if cancel != nil {
					cancel()
					cancel = nil
				}
			}
			ui.OnCleanup(stop)
			var drag func()
			drag = func() {
				stop()
				left := axis.X()
				edge := min(32, l.viewport/4)
				speed := (x - min(l.viewport-edge, max(edge, x))) / 3
				next := max(0, min(step*float32(n)-l.viewport, left+speed))
				if next != left {
					axis.ScrollTo(next, 0)
					cancel = c.After(time.Second/60, drag)
				}
				seek(float64((x + next - grab) / step))
			}
			slider.OnPointer(func(e ui.PointerEvent) {
				switch e.Kind {
				case ui.PointerPress:
					if e.Button != 0 {
						return
					}
					held = true
					grab = 0
					pos := float32(cursor.Peek()) * step
					if math.Abs(float64(e.X-max(6, pos))) <= 6 {
						grab = e.X - pos
					}
				case ui.PointerCancel:
					held = false
					stop()
					return
				}
				if !held {
					return
				}
				x = min(l.viewport, max(0, e.X-axis.X()))
				drag()
				if e.Kind == ui.PointerRelease {
					held = false
					stop()
					t.saveAndFinish()
				}
			})
			slider.Draw(func(p *ui.Painter, r ui.Rect) {
				current := cursor.Peek()
				for i := range n {
					color := d.Primary.Alpha(.3)
					if i == int(current) {
						color = d.Primary
					}
					p.Fill(ui.Rect{X: r.X + step*float32(i) + 2, Y: r.Y + 12, W: step - 4, H: 4}, color, 2)
				}
				x := r.X + min(r.W-6, max(6, float32(current)*step))
				p.Fill(ui.Rect{X: x - 6, Y: r.Y + 2, W: 12, H: 24}, d.Text, 4)
				p.Fill(ui.Rect{X: x - 4, Y: r.Y + 4, W: 8, H: 20}, d.Background, 2)
			})
			ui.Effect(func() { cursor.Get(); slider.Repaint() })
			ui.Row().Children(func() {
				for i, g := range groups {
					label := g.label()
					count := locales.StudioEventCount(len(g.items))
					ui.Button("").Label(func() string { return locales.StudioGoToTime(g.label(), locales.StudioEventCount(len(g.items))) }).Tooltip(func() string { return g.label() + " · " + locales.StudioEventCount(len(g.items)) }).Style(d.Ghost, s.Width(step), s.Height(36), s.Padding(0, 8), s.Justify(s.Start)).
						OnClick(func() { t.goToPoint(g, l.points[i].start) }).Children(func() {
						ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
							ui.Text(label).Style(caption, s.FixedLineHeight(16), s.FontWeight(500), s.MaxLines(1), s.TextColor(func() s.Color {
								if i == int(cursor.Get()) {
									return d.Primary
								}
								return d.Secondary
							}))
							ui.Text(count).Style(caption, s.FixedLineHeight(16), s.TextColor(d.Muted))
						})
					})
				}
			})
		})
	})
}
