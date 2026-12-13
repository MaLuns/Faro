package studio

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type linkFrom struct {
	source int64
	origin ui.Point
	link   relationship
}

// Dragging a label keeps the selected end fixed, including when it
// is the target of the original relationship.
func (l linkFrom) to(id int64) (relationship, bool) {
	r := l.link
	if id == 0 || id == l.source || id == r.source || id == r.target {
		return r, false
	}
	if r.target == l.source {
		r.source = id
	} else {
		r.source, r.target = l.source, id
	}
	return r, true
}

func (g *characterGraph) dropTarget(el ui.Element, target int64) {
	el.OnDragMove(func(link linkFrom, at ui.Point) {
		g.lineFrom.X, g.lineFrom.Y, _ = g.canvas.WindowToLocal(link.origin.X, link.origin.Y)
		g.lineTo.X, g.lineTo.Y, _ = g.canvas.WindowToLocal(at.X, at.Y)
		g.drawing = true
		g.background.Repaint()
	}).OnDragOver(func(link linkFrom, over bool) {
		if !over {
			g.over.Set(0)
			g.drawing = false
			g.background.Repaint()
		} else if _, ok := link.to(target); ok {
			g.over.Set(target)
		}
	}).OnDrop(func(link linkFrom, _ ui.Point) {
		if r, ok := link.to(target); ok {
			g.connecting.Set(0)
			g.draft.Set(&r)
		}
	})
}

// Only commit on release. The first move pins the other cards in place
// too, so adding a person later cannot rearrange them.
func (g *characterGraph) move(id int64, offset *ui.Signal[ui.Point]) {
	was, at := g.layout[id], offset.Peek()
	if at == was {
		return
	}
	g.view.Set(g.camera.Peek())
	g.layout[id] = at
	changes := graphLayout{id: at}
	if g.savedCount.Peek() < len(g.layout) {
		changes = g.layout
	}
	if err := g.saveGraphPositions(changes); err != nil {
		g.layout[id] = was
		offset.Set(was)
		d.Error(ui.Current(), err.Error())
		return
	}
	g.savedCount.Set(len(g.layout))
}

func (g *characterGraph) node(i int, p person) {
	focused := func() bool { return g.edges.Get().focus == p.id }
	dragging := ui.NewSignal(false)
	offset := ui.NewSignal(g.layout[p.id])
	start := func() {
		g.draft.Set(nil)
		g.connecting.Set(p.id)
	}
	connect := func(el ui.Element) {
		el.OnClick(start).DragFrom(func() any { return linkFrom{source: p.id, origin: el.Bounds().Center()} })
	}
	edit := func() { g.cancel(); g.editPerson(&p) }
	highlight := func() bool {
		r := g.draft.Get()
		return focused() || g.over.Get() == p.id || dragging.Get() || g.connecting.Get() != 0 ||
			r != nil && (r.source == p.id || r.target == p.id)
	}
	color := func() s.Color {
		if highlight() {
			return d.Primary
		}
		return d.Border
	}
	node := ui.Column().Label(locales.StudioGraphCharacter(p.name)).Role(ui.RoleButton).Focusable().
		Style(s.Position(s.Absolute), s.Left(-48), s.Top(-43), s.Width(96), s.Height(86), s.Align(s.Center),
			s.When(focused, s.ZIndex(1), s.Top(-51), s.Height(102), s.Scale(1.1)),
			s.Cursor(s.CursorGrab), s.When(dragging.Get, s.ZIndex(3), s.Cursor(s.CursorGrabbing)),
			s.Opacity(func() float32 {
				if highlight() || len(g.edges.Get().links[p.id]) > 0 {
					return 1
				}
				return .55
			}), s.Hover(s.Opacity(1)), s.FocusWithin(s.Opacity(1))).
		Draggable(offset, ui.DraggableOptions{
			Shown: g.shown[p.id], Dragging: dragging,
			OnDragEnd: func(ui.Point) { g.move(p.id, offset) },
		}).OnPointer(func(ev ui.PointerEvent) {
		if ev.Button == 0 && ev.Kind == ui.PointerRelease && ev.Clicks == 2 && !dragging.Peek() && g.connecting.Peek() == 0 {
			edit()
		}
	}).OnClick(func() {
		if source := g.connecting.Peek(); source != 0 {
			g.connecting.Set(0)
			if source != p.id {
				g.draft.Set(&relationship{source: source, target: p.id})
			}
			return
		}
		g.selectPerson(i)
	}).PopoverMenu(func(m *ui.Menu) {
		d.Menu(m)
		m.Item(locales.StudioEditCharacter()).OnClick(edit)
		m.Item(locales.StudioNewRelation()).OnClick(start)
	})
	g.dropTarget(node, p.id)
	node.Children(func() {
		ui.DynamicOn(focused, func(active bool) {
			diameter, height := float32(44), float32(86)
			if active {
				diameter, height = 60, 102
			}
			ui.Box().Style(d.Motion, s.BorderWidth(2), s.BorderColor(color), s.Radius(34), s.Background(d.Surface),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: d.Text.Alpha(.08)}),
				s.When(func() bool { return g.over.Get() == p.id || dragging.Get() },
					s.Shadow(s.BoxShadow{Spread: 4, Blur: 6, Color: d.Primary.Alpha(.18)}))).Children(func() { avatar(p, diameter, true) })
			ui.Text(p.name).Style(small, s.FontWeight(500), s.TextColor(d.Text), s.MaxLines(1), s.MaxWidth(96), s.Margin(6, 0, 0))
			role := p.role
			if role == "" {
				role = locales.StudioUnassigned()
			}
			ui.Text(role).Style(micro, s.TextColor(d.Secondary), s.MaxLines(1), s.MaxWidth(96), s.Margin(2, 0, 0))
			for _, pt := range handles(active) {
				// Keep the visible dot small, with extra room to grab it.
				dot := ui.Box().Group().Label(locales.StudioDragToConnect(p.name)).Tooltip(locales.StudioDragToConnect(p.name)).
					Style(s.Position(s.Absolute), s.Top(height/2+pt.Y-9), s.Left(48+pt.X-9), s.Width(18), s.Height(18), s.Align(s.Center), s.Justify(s.Center), s.Cursor(s.CursorCrosshair))
				connect(dot)
				dot.Children(func() {
					ui.Box().Style(d.Motion, s.Width(10), s.Height(10), s.Radius(5), s.BorderWidth(2), s.BorderColor(d.Surface), s.Background(color), s.GroupHover(s.Scale(1.45), s.Background(d.Primary)))
				})
			}
			if active {
				add := ui.Button("").Label(locales.StudioNewRelationFrom(p.name)).Tooltip(locales.StudioNewRelation()).
					Style(d.Ghost, d.Motion, s.Position(s.Absolute), s.Left(66), s.Top(36), s.Width(20), s.Height(20),
						s.Padding(0), s.Radius(10), s.BorderWidth(2), s.BorderColor(d.Surface), s.Background(d.Primary),
						s.TextColor(s.Palette.AccentText), s.Hover(s.Scale(1.1), s.Background(d.Primary), s.TextColor(s.Palette.AccentText))).
					Children(func() { ui.Icon(d.Icon("plus")).Style(s.FontSize(12)) })
				connect(add)
			}
		})
	})
}
