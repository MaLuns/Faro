package workspace

import (
	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Rebuild only the covers affected by a change in display layout.
func focusDisplays(win *mygo.Window, coverAll bool, fit func(mygo.Rectangle)) func() {
	covers := make(map[mygo.Rectangle]*mygo.Window)
	refresh := func() {
		current := mygo.Screen.DisplayMatching(win.Bounds()).Bounds
		if current.Width <= 0 || current.Height <= 0 {
			return
		}
		if fit != nil {
			fit(current)
		}
		if !coverAll {
			return
		}
		targets := coverBounds(current, mygo.Screen.Displays())
		for bounds, panel := range covers {
			if !targets[bounds] {
				panel.Destroy()
				delete(covers, bounds)
			}
		}
		for bounds := range targets {
			if covers[bounds] == nil {
				panel := mygo.NewWindow(coverOptions(bounds))
				showFocusCover(panel, bounds)
				covers[bounds] = panel
			}
		}
	}
	refresh()
	offDisplays := mygo.Screen.OnDisplaysChanged(refresh)
	offMove := win.OnMove(refresh)
	return func() {
		offDisplays()
		offMove()
		for _, panel := range covers {
			panel.Destroy()
		}
	}
}

// Mirrored displays share an origin and must never cover the writer.
func coverBounds(current mygo.Rectangle, displays []mygo.Display) map[mygo.Rectangle]bool {
	if current.Width <= 0 || current.Height <= 0 {
		return nil
	}
	bounds := make(map[mygo.Rectangle]bool)
	for _, d := range displays {
		b := d.Bounds
		if b.Width > 0 && b.Height > 0 && (b.X != current.X || b.Y != current.Y) {
			bounds[b] = true
		}
	}
	return bounds
}

func coverOptions(bounds mygo.Rectangle) mygo.WindowOptions {
	const background = "#101012"
	return mygo.WindowOptions{
		Position: &mygo.Point{X: bounds.X, Y: bounds.Y}, Width: bounds.Width, Height: bounds.Height,
		Hidden: true, Panel: true, Frameless: true, DisableFocus: true, DisableClose: true,
		DisableMove: true, DisableResize: true, DisableShadow: true,
		BackgroundColor: background, Content: ui.View(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex(background)))
		}),
	}
}
