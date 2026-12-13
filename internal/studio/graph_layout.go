package studio

import (
	"cmp"
	"math"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Coordinates are the centers of the character cards in the graph, independent
// of the window, the current selection and the sidebar's last-edited order.
type graphLayout map[int64]ui.Point

func placeCharacters(people []person, saved graphLayout) graphLayout {
	ordered := slices.SortedFunc(slices.Values(people), func(a, b person) int { return cmp.Compare(a.id, b.id) })
	points := make(graphLayout, len(people))
	for id, p := range saved {
		points[id] = p
	}
	// The default layout has up to eight people on each ellipse. Once
	// arranged by hand, give new characters an unoccupied spot on a ring.
	slot := 0
	for _, p := range ordered {
		if _, ok := points[p.id]; ok {
			continue
		}
		if len(points) == 0 {
			points[p.id] = ui.Point{}
			continue
		}
		for {
			ring := slot / 8
			count := 8
			if len(saved) == 0 {
				count = min(count, len(people)-1-ring*8)
			}
			theta := float64(slot%8) * 2 * math.Pi / float64(count)
			at := ui.Point{
				X: float32(220+ring*160) * float32(math.Sin(theta)),
				Y: -float32(162+ring*125) * float32(math.Cos(theta)),
			}
			slot++
			if len(saved) == 0 || points.vacant(at) {
				points[p.id] = at
				break
			}
		}
	}
	return points
}

func (l graphLayout) vacant(at ui.Point) bool {
	for _, p := range l {
		if abs32(at.X-p.X) < 116 && abs32(at.Y-p.Y) < 120 {
			return false
		}
	}
	return true
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}

type graphCamera struct {
	center ui.Point
	scale  float32
}

func (l graphLayout) fit(sz ui.Size) graphCamera {
	x1, y1 := float32(math.MaxFloat32), float32(math.MaxFloat32)
	x2, y2 := -x1, -y1
	for _, p := range l {
		x1, y1 = min(x1, p.X), min(y1, p.Y)
		x2, y2 = max(x2, p.X), max(y2, p.Y)
	}
	// Reserve room for the larger selected avatar at either edge.
	return graphCamera{
		center: ui.Point{X: (x1 + x2) / 2, Y: (y1 + y2) / 2},
		scale:  max(.1, min(1.15, (sz.Width-48)/(x2-x1+124), (sz.Height-62)/(y2-y1+132))),
	}
}

func (c graphCamera) transform(sz ui.Size) s.Transform {
	return s.Transform{X: sz.Width/2 - c.center.X*c.scale, Y: sz.Height/2 - c.center.Y*c.scale, Scale: c.scale}
}

func (c graphCamera) zoom(sz ui.Size, x, y, factor float32) graphCamera {
	next := min(2, max(.1, c.scale*factor))
	// The graph point under the cursor stays there as the scale changes.
	c.center.X += (x - sz.Width/2) * (1/c.scale - 1/next)
	c.center.Y += (y - sz.Height/2) * (1/c.scale - 1/next)
	c.scale = next
	return c
}

func project(t s.Transform, p ui.Point) ui.Point {
	return ui.Point{X: t.X + p.X*t.Scale, Y: t.Y + p.Y*t.Scale}
}

// Handle offsets are relative to the center of the unscaled card.
func handles(active bool) [4]ui.Point {
	y := float32(43)
	if active {
		y = 51
	}
	return [4]ui.Point{{Y: -y}, {X: -48}, {Y: y + 5}, {X: 48}}
}

func (l graphLayout) handle(id, focus int64, side int) ui.Point {
	p, h := l[id], handles(id == focus)[side]
	if id == focus {
		h.X *= 1.1
		h.Y *= 1.1
	}
	return ui.Point{X: p.X + h.X, Y: p.Y + h.Y}
}

type graphLine struct {
	start, end, label ui.Point
}

func (l graphLayout) line(from, to, focus int64) graphLine {
	a, b := l[from], l[to]
	dx, dy := b.X-a.X, b.Y-a.Y
	horizontal := abs32(dx) > abs32(dy)
	i, j := 2, 0
	if horizontal {
		i, j = 3, 1
	}
	if horizontal && dx < 0 || !horizontal && dy < 0 {
		i, j = j, i
	}
	mid := ui.Point{X: (a.X + b.X) / 2, Y: (a.Y + b.Y) / 2}
	// For a short link, leave both cards on the same side. Also bend
	// around a third character covering the label between the two cards.
	if horizontal && abs32(dx) < 156 {
		i, j, mid.Y = 0, 0, min(a.Y, b.Y)-82
	} else if !horizontal && abs32(dy) < 142 {
		i, j, mid.X = 3, 3, max(a.X, b.X)+96
	}
	start, end := l.handle(from, focus, i), l.handle(to, focus, j)
	if i != j {
		mid = ui.Point{X: (start.X + end.X) / 2, Y: (start.Y + end.Y) / 2}
	}
	origin := mid
	for id, p := range l {
		if id == from || id == to || abs32(origin.X-p.X) >= 80 || abs32(origin.Y-p.Y) >= 68 {
			continue
		}
		if horizontal {
			mid.Y = min(mid.Y, p.Y-82)
		} else {
			mid.X = max(mid.X, p.X+96)
		}
	}
	return graphLine{start, end, mid}
}

func (l graphLine) path(t s.Transform) *ui.Path {
	a, b, mid := project(t, l.start), project(t, l.end), project(t, l.label)
	// The quadratic passes through the label at its halfway point.
	return (&ui.Path{}).MoveTo(a.X, a.Y).QuadTo(2*mid.X-(a.X+b.X)/2, 2*mid.Y-(a.Y+b.Y)/2, b.X, b.Y)
}
