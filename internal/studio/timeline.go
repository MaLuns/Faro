package studio

import (
	"slices"
	"time"

	"github.com/egoist/mygo/plugins/sqlite"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type eventGroup struct {
	moment string
	items  []event
}

func groupEvents(events []event) []eventGroup {
	var groups []eventGroup
	index := map[string]int{}
	for _, v := range events {
		i, ok := index[v.moment]
		if !ok || v.moment == "" {
			i = len(groups)
			index[v.moment] = i
			groups = append(groups, eventGroup{moment: v.moment})
		}
		groups[i].items = append(groups[i].items, v)
	}
	return groups
}

type timeDrag int
type eventDrag struct{ group, index int }

type timelineData struct {
	events []event
	err    error
}

type timeline struct {
	storyLine
	ctx       *ui.Context
	saveDelay time.Duration
	tracks    []storyLine
	data      *ui.Signal[*timelineData]
	draft     *eventDraft
	selected  int64
	deleting  bool
	scroll    *ui.ScrollState
	zoom      *ui.Signal[float32]
	layout    eventLayout
	lastFocus int64
	seekEvent int64
}

func (t *timeline) reload() { t.data.Set(t.load()) }

func (t *timeline) load() *timelineData {
	tracks, err := t.lines()
	if err != nil {
		return &timelineData{err: err}
	}
	t.tracks = tracks
	for _, line := range tracks {
		if !line.active {
			continue
		}
		if t.lineID != line.lineID {
			t.scroll = ui.NewScrollState()
			t.layout = eventLayout{}
			t.lastFocus, t.seekEvent = 0, 0
		}
		t.storyLine = line
		events, err := line.events()
		return &timelineData{events, err}
	}
	return &timelineData{err: errMissing}
}

func Timeline(db *sqlite.DB, bookID int64, saveDelay time.Duration) {
	t := &timeline{ctx: ui.Current(), saveDelay: saveDelay, zoom: ui.NewSignal(float32(1)), data: ui.NewSignal[*timelineData](nil)}
	t.book = book{db, bookID}
	ui.OnCleanup(func() { t.flush() })
	// Watch runs on mount and whenever the window changes activity.
	ui.Watch(t.ctx.WindowActive().Get, func(active, before bool) {
		if !active && before {
			t.flush()
		} else if t.draft == nil {
			t.reload()
		}
	})
	add := func() { t.edit(event{}, false) }
	ui.Column().Label(locales.StudioTimeline()).Style(s.Grow(1), s.MinHeight(0), s.Width(s.Fill), s.Padding(4, 0, 0, 0)).Children(func() {
		// Keep the menu and add button mounted while a press on either
		// finishes editing the card below.
		ui.DynamicOn(func() storyLine {
			if t.data.Get().err != nil {
				return storyLine{}
			}
			return t.storyLine
		}, func(line storyLine) {
			if line.lineID != 0 {
				t.header(add)
			}
		})
		// Size is zero for a new element's first frame. Keep this container
		// alive across refreshes so the strip and axis never go blank.
		frame := ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MinWidth(0)).OnPressOutside(t.saveAndFinish)
		size := frame.Size()
		frame.Children(func() {
			ui.DynamicOn(t.data.Get, func(r *timelineData) {
				if r.err != nil {
					showError(r.err)
					ui.Button(locales.StudioReload()).Style(d.Button).OnClick(t.reload)
					return
				}
				events := r.events
				if t.selected < 0 {
					events = append(events, event{id: t.selected, moment: t.draft.original.moment})
				}
				if len(events) == 0 {
					empty("timeline", locales.StudioNoEvents(), locales.StudioNoEventsHint(), func() {
						withIcon("plus", locales.StudioFirstEvent()).Style(s.Height(28), s.Radius(6), s.Padding(0, 10)).OnClick(add)
					})
					return
				}
				t.canvas(groupEvents(events), size)
			})
		})
	})
}

func (t *timeline) canvas(groups []eventGroup, size ui.Reader[ui.Size]) {
	// Folding the book header changes the viewport every frame. Keep
	// cards and the focused field alive until the layout actually changes.
	layout := ui.NewMemoFunc(func() eventLayout {
		sz := size.Get()
		if sz.Height <= 64 || sz.Width <= 0 {
			return eventLayout{}
		}
		return layoutEvents(groups, sz.Width, sz.Height-64, t.zoom.Get())
	}, func(a, b eventLayout) bool {
		return a.viewport == b.viewport && a.scale == b.scale && a.width == b.width && slices.Equal(a.points, b.points)
	})
	ui.Dynamic(func() {
		geometry := layout.Get()
		if len(geometry.points) == 0 {
			return
		}
		t.strip(groups, geometry)
		t.axis(groups, geometry)
	})
}

func (t *timeline) commit(order []eventGroup) {
	if t.draft != nil {
		return
	}
	if err := t.reorder(order); err != nil {
		d.Error(ui.Current(), err.Error())
		return
	}
	t.reload()
}

func moveIndex(from, to int, after bool) int {
	if after {
		to++
	}
	if from < to {
		to--
	}
	return to
}

func moveAfterRemoval[T any](items []T, from, to int) []T {
	if from < to {
		to++
	}
	return ui.MoveItems(items, []int{from}, to)
}

func fadeOnDrag(dragging *ui.Signal[bool]) s.Attr {
	return s.Opacity(func() float32 {
		if dragging.Get() {
			return .4
		}
		return 1
	})
}

// Drop coordinates are in the window. Resolve them against the target
// after scrolling and zooming. Stacked events are ordered bottom to top.
func insertMarker[T any](target ui.Element, horizontal bool, accept func(T) bool, move func(T, bool)) {
	side := ui.NewSignal(0)
	position := func(from T, p ui.Point) int {
		if !accept(from) {
			return 0
		}
		r := target.Bounds()
		if (horizontal && p.X > r.X+r.W/2) || (!horizontal && p.Y < r.Y+r.H/2) {
			return 1
		}
		return -1
	}
	target.OnDragMove(func(from T, p ui.Point) { side.Set(position(from, p)) }).
		OnDragOver(func(_ T, over bool) {
			if !over {
				side.Set(0)
			}
		}).
		OnDrop(func(from T, p ui.Point) {
			if at := position(from, p); at != 0 {
				move(from, at > 0)
			}
		})
	ui.DynamicOn(side.Get, func(at int) {
		if at == 0 {
			return
		}
		marker := ui.Box().Label(locales.StudioDropPosition()).Style(s.Position(s.Absolute), s.ZIndex(10), s.Background(d.Primary), s.Radius(1))
		if horizontal {
			marker.Style(s.Width(2), s.Top(0), s.Bottom(0))
			if at > 0 {
				marker.Style(s.Right(0))
			} else {
				marker.Style(s.Left(0))
			}
		} else {
			marker.Style(s.Height(2), s.Left(0), s.Right(0))
			if at > 0 {
				marker.Style(s.Top(0))
			} else {
				marker.Style(s.Bottom(0))
			}
		}
	})
}

func (t *timeline) group(groups []eventGroup, i int, pt eventPoint, l eventLayout) {
	g := groups[i]
	label := g.label()
	move := func(from, to int) {
		if from != to && to >= 0 && to < len(groups) {
			t.commit(moveAfterRemoval(groups, from, to))
		}
	}
	reorder := func(from, to int) {
		if from == to || to < 0 || to >= len(g.items) {
			return
		}
		order := slices.Clone(groups)
		order[i].items = moveAfterRemoval(g.items, from, to)
		t.commit(order)
	}
	dragging := ui.NewSignal(false)
	group := ui.Column().Label(func() string { return locales.StudioTimePoint(g.label()) }).Style(s.Width(pt.width), s.NoShrink(true), fadeOnDrag(dragging))
	group.Children(func() {
		insertMarker(group, true, func(from timeDrag) bool { return int(from) != i }, func(from timeDrag, after bool) {
			move(int(from), moveIndex(int(from), i, after))
		})
		ui.Row().Style(s.Height(32), s.Gap(4)).Children(func() {
			iconButton("grip-horizontal", locales.StudioMoveTimePoint(label), 28, func() { t.scroll.ScrollTo(pt.start, 0, ui.Smooth) }).Drag(timeDrag(i)).OnDragging(dragging.Set).Disabled(t.draft != nil || len(groups) < 2).IgnoreInput(t.draft != nil).OnKey(func(k ui.KeyEvent) bool {
				switch k.Key {
				case ui.KeyLeft:
					move(i, i-1)
				case ui.KeyRight:
					move(i, i+1)
				default:
					return false
				}
				return true
			})
			ui.Text(label).Style(caption, s.FontWeight(500), s.MaxLines(1), s.MinWidth(0), s.Grow(1), s.TextColor(func() s.Color {
				if int(l.coordinate(t.scroll.X())) == i {
					return d.Primary
				}
				return d.Secondary
			}))
			iconButton("plus", locales.StudioAddEventAt(label), 28, func() { t.edit(event{moment: g.moment}, false) })
		})
		ui.Row().Label(locales.StudioConcurrentEvents()).Style(s.Gap(12), s.Align(s.End)).Children(func() {
			for start := 0; start < len(g.items); start += pt.rows {
				ui.Column().Style(s.Gap(8), s.Width(280*l.scale), s.NoShrink(true)).Children(func() {
					for j := min(start+pt.rows, len(g.items)) - 1; j >= start; j-- {
						v := g.items[j]
						ui.Box().Style(s.Width(280*l.scale), s.Height(136*l.scale), s.Overflow(s.Clip)).Children(func() {
							card := ui.Column().Style(d.Card, s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(280), s.Height(136), s.Scale(l.scale), s.Origin(0, 0), s.Gap(8), s.Overflow(s.Clip))
							if v.id == t.selected {
								t.editor(card)
								return
							}
							if t.draft == nil && len(g.items) > 1 {
								active := ui.NewSignal(false)
								card.Style(fadeOnDrag(active)).Drag(eventDrag{i, j}).OnDragging(active.Set).OnKey(func(k ui.KeyEvent) bool {
									if k.Mods != ui.Alt {
										return false
									}
									switch k.Key {
									case ui.KeyLeft, ui.KeyDown:
										reorder(j, j-1)
									case ui.KeyRight, ui.KeyUp:
										reorder(j, j+1)
									default:
										return false
									}
									return true
								})
							}
							t.eventCard(card, v)
							if t.draft == nil && len(g.items) > 1 {
								insertMarker(card, pt.rows == 1, func(from eventDrag) bool { return from.group == i && from.index != j }, func(from eventDrag, after bool) {
									reorder(from.index, moveIndex(from.index, j, after))
								})
							}
						})
					}
				})
			}
		})
	})
}

func (v event) label() string {
	if v.title == "" {
		return locales.StudioUntitledEvent()
	}
	return v.title
}

func (t *timeline) eventCard(card ui.Element, v event) {
	title, body, moment := v.label(), v.body, v.moment
	if body == "" {
		body = locales.StudioEventHint()
	}
	if moment == "" {
		moment = locales.StudioStoryTime()
	}
	edit := func() { t.edit(v, false) }
	menu := func(m *ui.Menu) {
		d.Menu(m)
		m.Item(locales.StudioEditEvent()).OnClick(edit)
		m.Item(locales.StudioConcurrentEvent()).OnClick(func() { t.edit(event{moment: v.moment}, false) })
		if len(t.tracks) > 1 {
			m.Submenu(locales.StudioMoveToTimeline(), func(sub *ui.Menu) {
				for _, line := range t.tracks {
					if line.lineID != t.lineID {
						sub.Item(line.name).OnClick(func() {
							if !t.flush() {
								return
							}
							if err := t.moveEvent(v.id, line); err != nil {
								d.Error(t.ctx, err.Error())
								return
							}
							t.finish()
							d.NotifySuccess(t.ctx, locales.StudioMoved(line.name))
						})
					}
				}
			})
		}
		m.Separator()
		m.Item(locales.StudioDeleteEvent()).Danger().OnClick(func() { t.edit(v, true) })
	}
	card.Label(func() string { return locales.StudioEditEventLabel(v.label()) }).Role(ui.RoleButton).Focusable().OnClick(edit).PopoverMenu(menu).Style(d.Colors, s.Hover(s.BorderColor(d.Primary.Alpha(.5)))).Children(func() {
		ui.Text(title).Style(heading, s.FixedLineHeight(20), s.Height(20), s.MaxLines(1))
		ui.Text(body).Style(caption, s.MaxLines(2), s.FixedLineHeight(20), s.Grow(1))
		ui.Row().Style(s.Height(24)).Children(func() {
			ui.Text(moment).Style(caption, s.TextColor(d.Muted), s.Grow(1), s.MaxLines(1))
			d.MenuButton(locales.StudioEventActions(title), menu).Style(s.Width(20), s.Height(20)).Children(func() { ui.Icon(d.Icon("dots-vertical")).Style(s.FontSize(14)) })
		})
	})
}
