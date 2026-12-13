package workspace

import (
	"time"

	"github.com/egoist/mygo/ui"
)

var (
	sidebarSlide = ui.Animation{Duration: 200 * time.Millisecond, Ease: ui.CubicBezier(0, 0, .2, 1)}
	cssEase      = ui.CubicBezier(.25, .1, .25, 1)
	tabMotion    = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: cssEase}, Colors: true, Opacity: true})
	backMotion   = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: cssEase}, Colors: true})
)
