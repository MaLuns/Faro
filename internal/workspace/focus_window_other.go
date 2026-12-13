//go:build !darwin

package workspace

import "github.com/egoist/mygo"

func enterFocusWindow(win *mygo.Window, coverAll bool) func() {
	full, minimizable, onTop := win.IsFullScreen(), win.IsMinimizable(), win.IsAlwaysOnTop()
	win.SetMinimizable(false)
	win.SetAlwaysOnTop(true)
	offMinimize := win.OnMinimize(win.Restore)
	offLeave := win.OnLeaveFullScreen(func() { win.SetFullScreen(true) })
	win.SetFullScreen(true)
	uncover := focusDisplays(win, coverAll, nil)
	return func() {
		offLeave()
		offMinimize()
		uncover()
		win.SetFullScreen(full)
		win.SetAlwaysOnTop(onTop)
		win.SetMinimizable(minimizable)
	}
}

func showFocusCover(panel *mygo.Window, bounds mygo.Rectangle) {
	panel.SetVisibleOnAllWorkspaces(true)
	panel.SetBounds(bounds)
	panel.ShowInactive()
}
