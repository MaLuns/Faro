package editor

import (
	"time"

	"github.com/egoist/mygo/plugins/glass"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/design"
)

type panelSurface struct {
	blur, opacity float32
}

func (surface panelSurface) PaintMaterial(p *ui.Painter, r ui.Rect, corners [4]float32) {
	glass.Blur{Radius: surface.blur}.PaintMaterial(p, r, corners)
	p.FillRadii(r, corners, design.Surface.Alpha(surface.opacity))
}

var (
	popoverSurface = panelSurface{18, .96}
	ease           = ui.CubicBezier(.25, .1, .25, 1)
	easeOut        = ui.CubicBezier(0, 0, .58, 1)
	control        = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: ease}, Colors: true, Shadow: true})
	thumbPress     = ui.Animate(&ui.Transition{Animation: ui.Animation{Duration: 120 * time.Millisecond, Ease: ease}, Pose: true})
	popoverIn      = s.Of(s.Enter(s.Opacity(0)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 140 * time.Millisecond, Ease: easeOut}, Opacity: true,
	}))
	inspectorIn = s.Of(s.Enter(s.Opacity(0), s.X(8)), ui.Animate(&ui.Transition{
		Animation: ui.Animation{Duration: 160 * time.Millisecond, Ease: easeOut}, Opacity: true, Pose: true,
	}))
)

func entrance(style s.Attr) s.Attr {
	if ui.Untrack(ui.Current().Preferences).ReduceMotion {
		return s.Of()
	}
	return style
}

// SaveDot is shared by the tab and footer. Run the repeating keyframes only
// while a write is in flight, and show a solid dot with reduced motion.
func (session *Session) SaveDot() ui.Element {
	pulse := ui.NewAnimated(1, ui.Animation{})
	ui.Watch(session.status.Get, func(state, _ saveState) {
		if state != saving {
			pulse.Jump(1)
			return
		}
		pulse.Jump(0)
		pulse.Play([]ui.Keyframe{
			{Value: 0},
			{At: 700 * time.Millisecond, Value: 1, Ease: ui.CubicBezier(.42, 0, .58, 1)},
		}, ui.KeyframeOptions{Repeat: ui.RepeatForever, Alternate: true})
	})
	return ui.Box().Style(s.Width(6), s.Height(6), s.NoShrink(true), s.Radius(3), s.Background(session.SaveIndicator),
		s.Scale(func() float32 { return .8 + .2*pulse.Get() }),
		s.Opacity(func() float32 { return .35 + .65*pulse.Get() }))
}
