package studio

import (
	"math"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type graphEdges struct {
	focus int64
	total int
	links map[int64][]relationship
}

func relatedTo(id int64, links []relationship) *graphEdges {
	e := &graphEdges{focus: id, links: map[int64][]relationship{}}
	for _, r := range links {
		other := r.target
		if r.target == id {
			other = r.source
		} else if r.source != id {
			continue
		}
		e.links[other] = append(e.links[other], r)
		e.total++
	}
	return e
}

type graphLines struct {
	links map[int64]graphLine
	draft graphLine
}

type characterGraph struct {
	book
	people       []person
	selectPerson func(int)
	editPerson   func(*person)
	refresh      func()

	canvas, background ui.Element
	size               ui.Reader[ui.Size]
	view               *ui.Signal[graphCamera]
	camera             *ui.Memo[graphCamera]
	transform          *ui.Memo[s.Transform]
	layout             graphLayout
	shown              map[int64]*ui.Signal[ui.Point]
	savedCount         *ui.Signal[int]
	lines              *ui.Memo[*graphLines]
	edges              *ui.Memo[*graphEdges]

	connecting, over    *ui.Signal[int64]
	draft, edit, remove *ui.Signal[*relationship]
	lineFrom, lineTo    ui.Point
	drawing             bool
}

func (g *characterGraph) render(chosen *ui.Signal[int], links []relationship) {
	saved, err := g.graphPositions()
	if err != nil {
		showError(err)
		return
	}
	g.layout = placeCharacters(g.people, saved)
	g.savedCount = ui.NewSignal(len(saved))
	g.shown = make(map[int64]*ui.Signal[ui.Point], len(g.layout))
	for id, at := range g.layout {
		g.shown[id] = ui.NewSignal(at)
	}
	g.edges = ui.NewMemo(func() *graphEdges { return relatedTo(g.people[chosen.Get()].id, links) })
	g.connecting, g.over = ui.NewSignal(int64(0)), ui.NewSignal(int64(0))
	g.draft, g.edit, g.remove = ui.NewSignal[*relationship](nil), ui.NewSignal[*relationship](nil), ui.NewSignal[*relationship](nil)
	// Line drawing and hit targets share one coordinate calculation.
	// Moving the camera doesn't change the routes.
	g.lines = ui.NewMemo(func() *graphLines {
		edges := g.edges.Get()
		points := make(graphLayout, len(g.shown))
		for id, pt := range g.shown {
			points[id] = pt.Get()
		}
		lines := &graphLines{links: make(map[int64]graphLine, len(edges.links))}
		for id := range edges.links {
			lines.links[id] = points.line(edges.focus, id, edges.focus)
		}
		if r := g.draft.Get(); r != nil {
			lines.draft = points.line(r.source, r.target, edges.focus)
		}
		return lines
	})
	g.canvas = ui.Box().Label(func() string {
		return locales.StudioGraph(g.people[chosen.Get()].name, g.edges.Get().total)
	}).Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0), s.Overflow(s.Clip))
	g.size = g.canvas.Size()
	g.camera = ui.NewMemo(func() graphCamera {
		if c := g.view.Get(); c.scale != 0 {
			return c
		}
		return g.layout.fit(g.size.Get())
	})
	g.transform = ui.NewMemo(func() s.Transform { return g.camera.Get().transform(g.size.Get()) })
	ui.Watch(chosen.Get, func(i, previous int) {
		if i == previous {
			return
		}
		g.cancel()
		// A character picked in the sidebar may be outside the viewport.
		sz := g.size.Peek()
		p := g.layout[g.people[i].id]
		at := project(g.transform.Peek(), p)
		if sz.Width > 0 && (at.X < 0 || at.Y < 0 || at.X > sz.Width || at.Y > sz.Height) {
			g.view.Set(graphCamera{p, g.camera.Peek().scale})
		}
	})
	g.canvas.OnScroll(func(e ui.ScrollEvent) bool {
		c := g.camera.Peek()
		if e.Precise && e.Mods&(ui.Cmd|ui.Ctrl) == 0 {
			c.center.X += e.DX / c.scale
			c.center.Y += e.DY / c.scale
			g.view.Set(c)
		} else {
			g.view.Set(c.zoom(g.size.Peek(), e.X, e.Y, float32(math.Exp(-float64(e.DY)*.002))))
		}
		return true
	}).OnPinch(func(e ui.Pinch) {
		g.view.Set(g.camera.Peek().zoom(g.size.Peek(), e.X, e.Y, e.Scale))
	}).OnKey(func(e ui.KeyEvent) bool {
		if e.Key != ui.KeyEscape || g.draft.Peek() == nil && g.connecting.Peek() == 0 {
			return false
		}
		g.cancel()
		return true
	}).Children(func() {
		g.backdrop()
		g.dropTarget(g.canvas, 0)
		// Pan and zoom the whole graph without remounting draggable nodes,
		// decoding avatars again or taking focus away from the editor.
		ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(0), s.Height(0), ui.LivePose(g.transform)).Children(func() {
			ui.DynamicOn(g.edges.Get, g.labels)
			for i, p := range g.people {
				g.node(i, p)
			}
		})
		g.controls()
		ui.DynamicOn(g.draft.Get, g.inlineEditor)
	})
	g.dialogs()
}

func (g *characterGraph) cancel() {
	g.connecting.Set(0)
	g.draft.Set(nil)
}

func (g *characterGraph) backdrop() {
	var origin ui.Point
	var start graphCamera
	var moved bool
	area := s.Of(s.Position(s.Absolute), s.Width(s.Fill), s.Height(s.Fill))
	grid := ui.Box().Style(area)
	ui.Watch(g.transform.Get, func(t, _ s.Transform) {
		grid.Draw(func(p *ui.Painter, r ui.Rect) { drawGrid(p, r, t) })
		grid.Repaint()
	})
	g.background = ui.Box().KeepFocus().Style(area, s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing))).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button != 0 {
			return
		}
		switch ev.Kind {
		case ui.PointerPress:
			start, origin, moved = g.camera.Peek(), ev.Window, false
		case ui.PointerMove:
			dx, dy := ev.Window.X-origin.X, ev.Window.Y-origin.Y
			if !moved && dx*dx+dy*dy < 9 {
				return
			}
			moved = true
			c := start
			c.center.X -= dx / c.scale
			c.center.Y -= dy / c.scale
			g.view.Set(c)
		case ui.PointerRelease:
			if !moved {
				g.cancel()
			}
		}
	})
	ui.Effect(func() {
		t, lines := g.transform.Get(), g.lines.Get()
		g.background.Draw(func(p *ui.Painter, r ui.Rect) {
			pose := t
			pose.X += r.X
			pose.Y += r.Y
			z := t.Scale
			for _, line := range lines.links {
				p.StrokePath(line.path(pose), max(1, 1.5*z), d.Border)
			}
			if g.drawing {
				p.Line(r.X+g.lineFrom.X, r.Y+g.lineFrom.Y, r.X+g.lineTo.X, r.Y+g.lineTo.Y, 2*z, d.Primary)
			} else if g.draft.Peek() != nil {
				p.StrokePath(lines.draft.path(pose).Dash(0, 5*z, 4*z), max(1, 2*z), d.Primary)
			}
		})
		g.background.Repaint()
	})
}

func drawGrid(p *ui.Painter, r ui.Rect, t s.Transform) {
	z := t.Scale
	step := 20 * z
	for step < 9 {
		step *= 2
	}
	radius := max(.65, z)
	for x := float32(math.Mod(float64(t.X), float64(step))); x < r.W; x += step {
		for y := float32(math.Mod(float64(t.Y), float64(step))); y < r.H; y += step {
			p.Fill(ui.Rect{X: r.X + x - radius, Y: r.Y + y - radius, W: 2 * radius, H: 2 * radius}, d.Border, radius)
		}
	}
}

func (g *characterGraph) controls() {
	ui.Text(func() string {
		if r := g.draft.Get(); r != nil {
			var from, to string
			for _, p := range g.people {
				switch p.id {
				case r.source:
					from = p.name
				case r.target:
					to = p.name
				}
			}
			return locales.StudioSaveRelationHint(from, to)
		}
		if g.connecting.Get() != 0 {
			return locales.StudioSelectTargetHint()
		}
		if len(g.people) < 2 {
			return locales.StudioAddCharactersHint()
		}
		return locales.StudioConnectHint()
	}).IgnoreInput(true).Style(s.Position(s.Absolute), s.Left(15), s.Top(15), s.MaxWidth(func() float32 { return max(0, g.size.Get().Width-30) }),
		micro, s.MaxLines(2), s.TextColor(d.Secondary), s.Background(d.Surface.Alpha(.94)), s.Radius(8), s.Padding(4, 8), s.BorderColor(d.Border), s.BorderWidth(1))
	adjust := func(factor float32) {
		size := g.size.Peek()
		g.view.Set(g.camera.Peek().zoom(size, size.Width/2, size.Height/2, factor))
	}
	reset := ui.NewSignal(false)
	ui.Column().Label(locales.StudioGraphControls()).KeepFocus().Style(s.Position(s.Absolute), s.Right(15), s.Bottom(15), s.Radius(8), s.Background(d.Surface.Alpha(.94)), s.BorderWidth(1), s.BorderColor(d.Border)).Children(func() {
		iconButton("plus", locales.StudioZoomIn(), 28, func() { adjust(1.2) }).Disabled(func() bool { return g.camera.Get().scale >= 2 })
		iconButton("minus", locales.StudioZoomOut(), 28, func() { adjust(1 / 1.2) }).Disabled(func() bool { return g.camera.Get().scale <= .1 })
		iconButton("arrows-maximize", locales.StudioFit(), 28, func() { g.view.Set(graphCamera{}) })
		ui.Show(func() bool { return g.savedCount.Get() > 0 }, func() {
			iconButton("restore", locales.StudioResetLayout(), 28, func() { reset.Set(true) })
		})
	})
	ui.Dialog(reset, func(panel ui.Element) {
		d.Modal(panel)
		close := func() { reset.Set(false) }
		form(panel, locales.StudioResetLayout(), close, func() {
			ui.Text(locales.StudioResetLayoutQuestion()).Style(small)
		})
		dialogActions(ui.NewSignal(""), locales.StudioResetLayout(), close, g.resetGraphPositions, func() {
			g.view.Set(graphCamera{})
			g.refresh()
		}, func() bool { return false })
	})
}
