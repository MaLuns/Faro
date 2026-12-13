package editor

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

const (
	defaultHighlightColor = "#fbbf24"
	highlightOpacity      = .42
	highlightArrowWidth   = 18.0
)

type highlightSelection struct {
	color s.Color
	mixed bool
}

// Formatting reports the first run's background. A mixed selection should
// take the chosen color regardless of which end is already highlighted.
func (session *Session) selectionHighlight() highlightSelection {
	doc := session.doc
	a, b := doc.Selection()
	if a == b {
		return highlightSelection{color: doc.Formatting().Attributes.Background}
	}
	var color s.Color
	seen := false
	for _, run := range doc.Text().Runs(min(a, b), max(a, b)) {
		if run.Text == "\n" {
			continue
		}
		if seen && run.Attributes.Background != color {
			return highlightSelection{mixed: true}
		}
		color, seen = run.Attributes.Background, true
	}
	return highlightSelection{color: color}
}

// Even a solid ink leaves the text readable. The opacity slider can
// lighten it further. An unset color removes only the highlight.
func (session *Session) setHighlight(ink s.Color) {
	background := ink.Alpha(highlightOpacity)
	session.doc.Format(func(attr *richtext.Attributes) { attr.Background = background })
}

func (session *Session) rememberHighlight(ink s.Color) {
	previous := session.options.Peek()
	if s.Hex(previous.HighlightColor) == ink {
		return
	}
	next := previous
	next.HighlightColor = fmt.Sprintf("#%02x%02x%02x%02x", ink.R, ink.G, ink.B, ink.A)
	if err := saveSettings(previous, next); err != nil {
		design.Error(ui.Current(), locales.EditorSettingsError(err.Error()))
	}
}

func (session *Session) highlightTool() {
	selection := ui.NewMemo(session.selectionHighlight)
	ink := ui.NewMemo(func() s.Color {
		preferred := s.Hex(session.options.Get().HighlightColor)
		// Use the original alpha when available to avoid rounding twice.
		if bg := selection.Get().color; bg.A != 0 && bg != preferred.Alpha(highlightOpacity) {
			return bg.Alpha(1 / highlightOpacity)
		}
		return preferred
	})
	session.commandButton(highlight).Style(s.Width(28), s.Height(28), s.Radius(6), s.TextColor(design.Secondary)).
		Checked(func() bool { return selection.Get().color.A != 0 }).Children(func() {
		ui.Box().Style(s.Position(s.Absolute), s.Bottom(2), s.Left(6), s.Width(16), s.Height(3), s.Radius(1.5), s.Background(ink.Get))
	})
	open := ui.NewSignal(false)
	arrow := design.IconButton("chevron-down", locales.EditorHighlightColor(), func() { open.Set(!open.Peek()) }).
		KeepFocus().Style(activeTool, s.Width(highlightArrowWidth), s.Height(28), s.Radius(5)).Checked(open)
	ui.PopoverBase(arrow, open, func(panel ui.Element) {
		panel.Material(popoverSurface).Style(editorPopover, entrance(popoverIn), s.Width(266), s.Padding(12), s.Gap(10))
		panel.Focusable().Focus()
		pick := ui.NewSignal(ink.Peek())
		background := func() s.Color { return pick.Get().Alpha(highlightOpacity) }
		apply := func(ink s.Color) {
			if ink.IsSet() {
				session.rememberHighlight(ink)
			}
			session.setHighlight(ink)
			open.Set(false)
			session.body.Focus()
		}
		ui.ScrollView().Style(s.MinHeight(0)).Children(func() {
			ui.ColorPicker(pick).Label(locales.EditorHighlightColor())
		})
		ui.Row().Style(s.Gap(6), s.NoShrink(true)).Children(func() {
			ui.Text("Aa").Style(s.FontSize(14), s.TextColor(design.Text), s.Background(background), s.Padding(3, 5), s.Radius(4))
			design.IconButton("restore", locales.EditorResetOption(locales.EditorHighlightColor()), func() {
				pick.Set(s.Hex(defaultHighlightColor))
			}).Style(s.Width(24), s.Height(24))
			ui.Spacer()
			if current := selection.Peek(); current.mixed || current.color.A != 0 {
				ui.Button(locales.Remove).Label(locales.EditorRemoveHighlight()).Style(design.Ghost, s.FontSize(12)).OnClick(func() { apply(s.Color{}) })
			}
			ui.Button(locales.EditorApply).Style(design.PrimaryButton).Disabled(func() bool { return background().A == 0 }).OnClick(func() { apply(pick.Peek()) })
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.Center, Offset: 10, EdgeMargin: 8})
}
