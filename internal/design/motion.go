package design

import (
	"slices"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Standard controls use Tailwind's default transition.
var (
	Standard    = ui.Animation{Duration: 150 * time.Millisecond, Ease: ui.CubicBezier(.4, 0, .2, 1)}
	Colors      = ui.Animate(&ui.Transition{Animation: Standard, Colors: true})
	Motion      = ui.Animate(&ui.Transition{Animation: Standard, Colors: true, Opacity: true, Shadow: true, Pose: true})
	easeOut     = ui.CubicBezier(0, 0, .58, 1)
	modalEntry  = entrance(200*time.Millisecond, easeOut, s.Scale(.95))
	menuEntry   = entrance(120*time.Millisecond, easeOut, s.Y(-2))
	popupShadow = s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.Hex("#00000022")})
)

func entrance(duration time.Duration, curve ui.Easing, from s.Attr) s.Attr {
	return s.Of(s.Enter(s.Opacity(0), from), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: duration, Ease: curve}, Pose: true, Opacity: true,
	}))
}

// Each dialog blurs only the content immediately below it, including a
// second dialog opened by a book or password form. UI roots are per window.
var modalStack = map[ui.Element][]ui.Element{}

func Modal(panel ui.Element) {
	c := ui.Current()
	pref := ui.Untrack(c.Preferences)
	if !pref.ReduceMotion {
		panel.Style(modalEntry)
	}
	if pref.ReduceTransparency {
		return
	}
	root := c.Root()
	stack := modalStack[root]
	under := root
	if len(stack) > 0 {
		under = stack[len(stack)-1]
	}
	under.Blur(4)
	modalStack[root] = append(stack, panel)
	ui.OnCleanup(func() {
		stack := modalStack[root]
		i := slices.Index(stack, panel)
		if i == len(stack)-1 {
			if i == 0 {
				root.Blur(0)
			} else {
				stack[i-1].Blur(0)
			}
		}
		stack = slices.Delete(stack, i, i+1)
		if len(stack) == 0 {
			delete(modalStack, root)
		} else {
			modalStack[root] = stack
		}
	})
}
