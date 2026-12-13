package workspace

import (
	_ "embed"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

//go:embed stardust.png
var grainPNG []byte

type leafPose struct {
	turn, slant, scale, x, y, alpha float32
}

type leaf struct {
	path                     ui.Path
	seconds, offset, opacity float32
	from, to                 leafPose
}

func orchidLeaves() [28]leaf {
	var leaves [28]leaf
	for i := range leaves {
		variation := func(salt float64) float32 {
			x := math.Sin(float64(i+1)*12.9898+salt*78.233) * 43758.5453
			return float32(x - math.Floor(x))
		}
		length := 150 + variation(1)*180
		spread := float32(i)/28*2.2 - 1.1
		a := &leaves[i]
		a.path.MoveTo(380, 300).CubeTo(350+spread*80, 300-length*.3, 280+spread*200, 300-length*.7, 230+spread*280, 300-length*.5).QuadTo(283+spread*200, 303-length*.7, 379, 300).Close()
		a.opacity = .7 + variation(2)*.2
		a.seconds = 10 + variation(3)*10
		a.offset = variation(4) * 20
		a.from = leafPose{-2 - variation(5)*3, -1 - variation(7), .95 + variation(9)*.05, -8 - variation(11)*10, 5 + variation(13)*8, .6 + variation(15)*.2}
		a.to = leafPose{2 + variation(6)*3, 1 + variation(8), 1.05 + variation(10)*.05, 8 + variation(12)*10, -5 - variation(14)*8, .9 + variation(16)*.1}
	}
	return leaves
}

var swayCurve = ui.CubicBezier(.42, 0, .58, 1)

func sway(seconds, duration, offset float32) float32 {
	cycle := (seconds + offset) / duration
	return swayCurve(1 - float32(math.Abs(math.Mod(float64(cycle), 2)-1)))
}

// Follow the reference's translate, scale, skew and rotate around the
// bottom of the 400 by 300 drawing. The paths themselves never change.
func (a leafPose) transform(origin float32) ui.Matrix {
	sn, cs := math.Sincos(float64(a.turn) * math.Pi / 180)
	skew := float32(math.Tan(float64(a.slant) * math.Pi / 180))
	x, y := a.scale*float32(cs), a.scale*float32(sn)
	m := ui.Matrix{A: x, B: y, C: skew*x - y, D: skew*y + x}
	m.X = origin + m.A*(a.x-origin) + m.C*(a.y-300)
	m.Y = 300 + m.B*(a.x-origin) + m.D*(a.y-300)
	return m
}

func orchid() {
	leaves := orchidLeaves()
	flowers := []struct {
		seconds, offset, x, y float32
		stem                  *ui.Path
		angles                []float32
	}{
		{8, 0, 283, 91, new(ui.Path).MoveTo(380, 300).QuadTo(310, 210, 283, 91), []float32{12, 86, 158, 226}},
		{11, 5, 192, 126, new(ui.Path).MoveTo(380, 300).QuadTo(267, 236, 192, 126), []float32{5, 79, 151, 221, 291}},
		{7, 3, 116, 180, new(ui.Path).MoveTo(380, 300).QuadTo(215, 268, 116, 180), []float32{18, 105, 194, 284}},
	}
	petal := new(ui.Path).Circle(0, 0, 1)
	start := ui.Current().Now()
	ink := s.Hex("#dfdfdf")
	ui.Box().IgnoreInput(true).Style(s.Position(s.Absolute), s.Insets(0), s.Blur(2)).Draw(func(p *ui.Painter, r ui.Rect) {
		var elapsed float32
		if !p.ReduceMotion() {
			elapsed = float32(p.Now().Sub(start)/time.Millisecond) / 1000
			p.AnimationFrameRate(30)
		}
		scale := min(r.W/400, r.H/300)
		art := ui.Matrix{A: scale, D: scale, X: r.X + r.W - 400*scale + 20, Y: r.Y + r.H - 300*scale + 30}
		p.Transform(art, func() {
			for i := range leaves {
				l := &leaves[i]
				t := sway(elapsed, l.seconds, l.offset)
				mix := func(x, y float32) float32 { return x + (y-x)*t }
				a, b := l.from, l.to
				pose := leafPose{mix(a.turn, b.turn), mix(a.slant, b.slant), mix(a.scale, b.scale), mix(a.x, b.x), mix(a.y, b.y), mix(a.alpha, b.alpha)}
				p.Transform(pose.transform(400), func() { p.FillPath(&l.path, ink.Alpha(.28*pose.alpha*l.opacity)) })
			}
			for i, f := range flowers {
				t := sway(elapsed, f.seconds, f.offset)
				pose := leafPose{turn: -2 + 5*t, scale: .97 + .06*t, x: -2 + 4*t, y: -6 * t}
				p.Transform(pose.transform(200), func() {
					p.StrokePath(f.stem, 2, ink.Alpha(.28))
					for j, angle := range f.angles {
						sn, cs := math.Sincos(float64(angle) * math.Pi / 180)
						w, h := float32(9), float32(3)
						if i == 2 || j >= 3 || (i == 1 && j == 1) {
							w, h = 8, 2.5
						} else if i == 0 && j == 0 {
							w = 10
						}
						p.Transform(ui.Matrix{A: w * float32(cs), B: w * float32(sn), C: -h * float32(sn), D: h * float32(cs), X: f.x, Y: f.y}, func() { p.FillPath(petal, ink.Alpha(.28)) })
					}
				})
			}
		})
	})
	if grain, err := ui.DecodeBitmapScaled(grainPNG, 720); err == nil {
		ui.Image(grain).Fit(ui.Cover).IgnoreInput(true).Style(s.Position(s.Absolute), s.Insets(0), s.Width(s.Fill), s.Height(s.Fill), s.Opacity(.16))
	}
}
