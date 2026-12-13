package workspace

import (
	"github.com/ebitengine/purego/objc"
	"github.com/egoist/mygo"
)

// AppKit presentation options apply only while Faro is active. Leave Force
// Quit, system lock and session termination available.
const (
	hideDock                = 1 << 1
	hideMenuBar             = 1 << 3
	disableProcessSwitching = 1 << 5
	disableHideApplication  = 1 << 8
	focusPresentation       = hideDock | hideMenuBar | disableProcessSwitching | disableHideApplication

	canJoinAllSpaces       = 1 << 0
	stationary             = 1 << 4
	ignoresCycle           = 1 << 6
	fullScreenAuxiliary    = 1 << 8
	canJoinAllApplications = 1 << 18
	focusCollection        = canJoinAllSpaces | stationary | ignoresCycle | fullScreenAuxiliary | canJoinAllApplications

	statusWindowLevel  = 25
	nonactivatingPanel = 1 << 7
)

// Native full screen moves a window to its own Space. Place a borderless
// window across Spaces instead, including during Mission Control.
func pinFocusWindow(ns objc.ID) {
	ns.Send(objc.RegisterName("setStyleMask:"), ns.Send(objc.RegisterName("styleMask"))&nonactivatingPanel)
	ns.Send(objc.RegisterName("setCollectionBehavior:"), uintptr(focusCollection))
	ns.Send(objc.RegisterName("setLevel:"), uintptr(statusWindowLevel))
}

func showFocusCover(panel *mygo.Window, bounds mygo.Rectangle) {
	pinFocusWindow(objc.ID(panel.NativeHandle()))
	panel.SetBounds(bounds)
	panel.ShowInactive()
}

func enterFocusWindow(win *mygo.Window, coverAll bool) func() {
	if !win.IsFullScreen() {
		return presentFocusWindow(win, coverAll)
	}
	// AppKit owns the style mask until the previous transition finishes.
	var off, restore func()
	finished := false
	off = win.OnLeaveFullScreen(func() {
		off()
		mygo.App.WhenReady(func() {
			if win.IsDestroyed() {
				return
			}
			if finished {
				win.SetFullScreen(true)
				return
			}
			restore = presentFocusWindow(win, coverAll)
		})
	})
	win.SetFullScreen(false)
	return func() {
		finished = true
		if restore != nil {
			restore()
			win.SetFullScreen(true)
		}
	}
}

func presentFocusWindow(win *mygo.Window, coverAll bool) func() {
	app := objc.ID(objc.GetClass("NSApplication")).Send(objc.RegisterName("sharedApplication"))
	ns := objc.ID(win.NativeHandle())
	policy := mygo.App.ActivationPolicy()
	presentation := app.Send(objc.RegisterName("presentationOptions"))
	style := ns.Send(objc.RegisterName("styleMask"))
	collection := ns.Send(objc.RegisterName("collectionBehavior"))
	level := ns.Send(objc.RegisterName("level"))
	bounds, movable := win.Bounds(), win.IsMovable()
	// The hidden-inset title bar uses an NSToolbar. AppKit discards it
	// when the frame becomes borderless and resets the first responder.
	toolbar := ns.Send(objc.RegisterName("toolbar")).Send(objc.RegisterName("retain"))
	responder := ns.Send(objc.RegisterName("firstResponder"))

	// macOS excludes a regular app from other apps' full-screen Spaces
	// even when its windows can join all Spaces.
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)
	app.Send(objc.RegisterName("setPresentationOptions:"), uintptr(focusPresentation))
	ns.Send(objc.RegisterName("setToolbar:"), uintptr(0))
	minSize := objc.Send[struct{ Width, Height float64 }](ns, objc.RegisterName("minSize"))
	win.SetMinimumSize(0, 0)
	pinFocusWindow(ns)
	ns.Send(objc.RegisterName("makeFirstResponder:"), responder)
	win.SetMovable(false)
	uncover := focusDisplays(win, coverAll, func(frame mygo.Rectangle) {
		if win.Bounds() != frame {
			win.SetBounds(frame)
		}
	})
	win.Focus()
	stop := watchFocusActivation(win)
	return func() {
		stop()
		uncover()
		app.Send(objc.RegisterName("setPresentationOptions:"), presentation)
		defer mygo.App.SetActivationPolicy(policy)
		defer toolbar.Send(objc.RegisterName("release"))
		if win.IsDestroyed() || win.NativeHandle() == 0 {
			return
		}
		responder := ns.Send(objc.RegisterName("firstResponder"))
		ns.Send(objc.RegisterName("setLevel:"), level)
		ns.Send(objc.RegisterName("setCollectionBehavior:"), collection)
		ns.Send(objc.RegisterName("setStyleMask:"), style)
		win.SetMinimumSize(int(minSize.Width), int(minSize.Height))
		ns.Send(objc.RegisterName("setToolbar:"), toolbar)
		ns.Send(objc.RegisterName("makeFirstResponder:"), responder)
		win.SetMovable(movable)
		win.SetBounds(bounds)
	}
}

// A Space change can give keyboard focus to an application behind the
// writer. Re-focus once on that transition, leaving system panels alone.
func watchFocusActivation(win *mygo.Window) func() {
	workspace := objc.ID(objc.GetClass("NSWorkspace")).Send(objc.RegisterName("sharedWorkspace"))
	active := true
	off := mygo.App.OnDidResignActive(func() {
		mygo.App.WhenReady(func() {
			if !active || win.IsDestroyed() || mygo.App.IsActive() {
				return
			}
			other := workspace.Send(objc.RegisterName("frontmostApplication"))
			if other != 0 && other.Send(objc.RegisterName("activationPolicy")) == 0 { // NSApplicationActivationPolicyRegular
				win.Focus()
			}
		})
	})
	return func() {
		active = false
		off()
	}
}
