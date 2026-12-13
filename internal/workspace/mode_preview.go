package workspace

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
)

func modePreview(mode string, light, dark func() d.ThemeColors) {
	box := ui.Box().IgnoreInput(true).Style(s.Width(76), s.Height(56), s.NoShrink(true))
	var day, night d.ThemeColors
	ui.Effect(func() {
		if mode != "dark" {
			day = light()
		}
		if mode != "light" {
			night = dark()
		}
		box.Repaint()
	})
	box.Draw(func(p *ui.Painter, r ui.Rect) {
		window := func(x float32, colors d.ThemeColors) {
			rect := func(dx, dy, w, h float32) ui.Rect {
				return ui.Rect{X: x + dx, Y: r.Y + dy, W: w, H: h}
			}
			paper, ink, accent := s.Hex(colors.Canvas), s.Hex(colors.Ink), s.Hex(colors.Accent)
			tint := paper.Mix(ink, .02+.0003*float32(colors.Contrast))
			frame := rect(0, 5, 66, 46)
			p.Fill(r, tint, 0)
			p.Shadow(frame, 5, 0, 2, 4, 0, s.RGBA(0, 0, 0, .14))
			p.Fill(frame, paper, 5)
			p.Clip(frame, 5, func() { p.Fill(rect(0, 5, 13, 46), d.SidebarColor(paper, ink), 0) })
			p.Border(frame, ink.Alpha(.14), .75, 5)
			p.Fill(rect(12, 5, 1, 46), ink.Alpha(.08), 0)
			p.Icon(d.Icon("book"), rect(2.5, 8, 8, 8), ink.Alpha(.55))
			p.Fill(rect(30, 10, 31, 2), accent.Alpha(.75), 1)
			for i, width := range []float32{42, 30, 36, 22, 42} {
				p.Fill(rect(18, 16+float32(i)*4, width, 2), ink.Alpha(.18), 1)
			}
			p.Fill(rect(44, 36, 17, 2), accent.Alpha(.75), 1)
			p.Border(rect(18, 40, 43, 7), ink.Alpha(.22), .75, 4)
			p.Fill(rect(55, 41.5, 4, 4), accent, 2)
		}
		p.Clip(r, 8, func() {
			switch mode {
			case "light":
				window(r.X+5, day)
			case "dark":
				window(r.X+5, night)
			case "system":
				window(r.X+5, day)
				half := ui.Rect{X: r.X + r.W/2, Y: r.Y, W: r.W / 2, H: r.H}
				p.Clip(half, 0, func() { window(half.X, night) })
			}
		})
	})
}
