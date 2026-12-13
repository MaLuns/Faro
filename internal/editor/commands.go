package editor

import (
	"errors"
	"net/url"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/locales"
)

var editorPopover = s.Of(design.Card, s.Radius(8), s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: design.Text.Alpha(.11)}, s.BoxShadow{Y: 2, Blur: 8, Color: design.Text.Alpha(.05)}))
var activeTool = s.Of(control, s.Radius(8), s.TextColor(design.Muted), s.Hover(s.Background(design.Raised), s.TextColor(design.Text)), s.Checked(s.Background(design.Primary.Alpha(.1)), s.TextColor(design.Primary)))

func (session *Session) format() {
	session.formatChanges.Set(formatText(session.doc, session.options.Peek().Formatting))
	session.body.Focus()
}

func (session *Session) formatNotice() {
	ui.Show(func() bool { return session.formatChanges.Get() >= 0 }, func() {
		ui.Row().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Bottom(40), s.ZIndex(4), s.Justify(s.Center)).Children(func() {
			ui.Row().Material(panelSurface{14, .96}).Style(design.Card, s.Radius(6), s.BorderColor(design.Primary.Alpha(.25)), s.Padding(8, 12), s.Gap(12), s.FontSize(12), s.TextColor(design.Primary), s.Shadow(s.BoxShadow{Y: 10, Blur: 30, Color: design.Text.Alpha(.1)})).Children(func() {
				ui.Text(func() string { return locales.EditorFormatResult(session.formatChanges.Get()) })
				ui.Button(locales.Close).Label(locales.EditorDismissFormatResult()).Style(design.Ghost, s.Padding(0), s.FontSize(12), s.TextColor(design.Primary)).OnClick(func() { session.formatChanges.Set(-1) })
			})
		})
	})
}

func (session *Session) toggleFind() {
	session.settingsOpen.Set(false)
	session.searchOpen.Set(!session.searchOpen.Peek())
	if !session.searchOpen.Peek() {
		session.body.Focus()
	}
}

func (session *Session) run(action int) {
	doc := session.doc
	switch action {
	case saveDocument:
		session.save(ui.Current(), document.SaveWithHistory)
	case searchDocument:
		session.settingsOpen.Set(false)
		if session.searchInput.Valid() {
			session.searchInput.Focus()
		} else {
			session.searchOpen.Set(true)
		}
		return
	case formatDocument:
		session.format()
	case undo:
		doc.Undo()
	case redo:
		doc.Redo()
	case bold:
		doc.ToggleBold()
	case italic:
		doc.ToggleItalic()
	case underline:
		doc.ToggleUnderline()
	case strike:
		doc.ToggleStrikethrough()
	case highlight:
		var ink s.Color
		if session.selectionHighlight().color.A == 0 {
			ink = s.Hex(session.options.Peek().HighlightColor)
		}
		session.setHighlight(ink)
	}
	session.body.Focus()
}

func (session *Session) commandButton(action int) ui.Element {
	cmd := commands[action]
	return design.IconButton(cmd.icon, cmd.label(), func() { session.run(action) }).Tooltip(shortcutTip(action)).Style(activeTool)
}

// Toolbar keeps window-level controls available when the last tab is closed.
func Toolbar(session *Session, settingsOpen *ui.Signal[bool], pickName func()) {
	if session != nil {
		settingsOpen = session.settingsOpen
	}
	window := ui.Current().Size()
	wide := func() bool {
		if session == nil {
			return window.Get().Width > 1068
		}
		return session.stageWidth.Get() > 860
	}
	closeSearch := func() {
		if session != nil {
			session.searchOpen.Set(false)
		}
	}
	ui.Row().Label(locales.EditorEditHistory()).Style(s.Gap(1)).Children(func() {
		session.commandButton(undo).Disabled(func() bool { return session == nil || !session.doc.CanUndo() })
		session.commandButton(redo).Disabled(func() bool { return session == nil || !session.doc.CanRedo() })
		ui.Box().Style(s.Width(1), s.Height(30), s.Margin(0, 5), design.Line, s.Opacity(.5))
	})
	ui.Row().Style(s.Gap(2)).Children(func() {
		ui.Button("").Label(locales.FormatText()).Tooltip(shortcutTip(formatDocument)).Style(design.Ghost, activeTool, s.Height(30), s.Gap(6), s.Dynamic(func() s.Attr {
			if wide() {
				return s.Padding(0, 9)
			}
			return s.Of(s.Width(30), s.Padding(0))
		})).
			Disabled(session == nil).OnClick(session.format).Children(func() {
			ui.Icon(design.Icon("text-wrap")).Style(s.FontSize(16))
			ui.Show(wide, func() { ui.Text(locales.EditorFormat).Style(s.FontSize(10.71), s.FontWeight(500)) })
		})
		design.IconButton("bookmark", locales.EditorAddBookmark(), session.newMark).Style(activeTool).Disabled(session == nil)
		design.IconButton("search", locales.FindReplace(), session.toggleFind).Style(activeTool).Tooltip(shortcutTip(searchDocument)).Disabled(session == nil).Checked(func() bool { return session != nil && session.searchOpen.Get() })
		design.IconButton("dice", locales.NameGenerator(), func() {
			closeSearch()
			settingsOpen.Set(false)
			pickName()
		}).Style(activeTool)
		design.IconButton("adjustments-horizontal", locales.EditorSettings(), func() {
			closeSearch()
			settingsOpen.Set(!settingsOpen.Peek())
			if session != nil && !settingsOpen.Peek() {
				session.body.Focus()
			}
		}).Checked(settingsOpen).Style(activeTool)
	})
}

func clearFormatting(doc *richtext.Document) {
	doc.Edit(func(e *richtext.Edit) {
		a, b := e.Selection()
		e.Format(min(a, b), max(a, b), func(attr *richtext.Attributes) {
			*attr = richtext.Attributes{Attachment: attr.Attachment, Tag: attr.Tag}
		})
		e.FormatParagraphs(min(a, b), max(a, b), func(p *richtext.ParagraphStyle) {
			if p.Row == 0 {
				*p = richtext.ParagraphStyle{ID: p.ID}
			}
		})
	})
}

func (session *Session) selectionMenu() {
	doc, body := session.doc, session.body
	link := ui.NewSignal(false)
	size := body.Size()
	ui.Show(func() bool {
		a, b := doc.Selection()
		return (a != b || link.Get()) && !session.searchOpen.Get() && !session.settingsOpen.Get()
	}, func() {
		format := ui.NewMemo(doc.Formatting)
		window := ui.Current().Size()
		place := ui.NewMemo(func() ui.Rect {
			session.scroll.Y()
			bounds := size.Get()
			p := session.options.Get()
			inset := p.textInset(bounds.Width, window.Get().Width <= 900)
			r, visible := doc.CaretRect()
			start, end := doc.Selection()
			if !visible {
				return ui.Rect{Y: -1000}
			}
			// MyGo reports the moving end of the selection. Anchor the
			// toolbar over its midpoint in either selection direction.
			center := bounds.Width / 2
			lo, hi := min(start, end), max(start, end)
			text := doc.Text()
			_, last := text.ParagraphRange(lo)
			if hi <= last && hi-lo <= 256 {
				label := text.Slice(lo, hi).String()
				if label == "" {
					center = r.X
				} else {
					line := ui.ShapeText(label, s.Of(s.Font(p.family()), s.FontSize(float32(p.FontSize)), s.LetterSpacing(float32(p.Tracking*p.FontSize))), 0).Lines[0]
					if end > start && line.Width <= r.X-inset+1 {
						center = r.X - line.Width/2
					}
					if end < start && line.Width <= bounds.Width-inset-r.X+1 {
						center = r.X + line.Width/2
					}
				}
			}
			// Formatting commands plus clear and link, the color arrow and a separator.
			const tools = (highlight - bold + 1) + 2
			const width = tools*28 + highlightArrowWidth + 5 + (tools+1)*2 + 2*5
			x := max(0, min(center-width/2, bounds.Width-width))
			y := r.Y - 46
			if y < 0 {
				y = r.Y + r.H + 4
			}
			return ui.Rect{X: x, Y: min(y, bounds.Height-38)}
		})
		ui.Row().Material(panelSurface{18, .97}).Style(design.Card, s.Position(s.Absolute), s.Left(func() float32 { return place.Get().X }), s.Top(func() float32 { return place.Get().Y }),
			s.ZIndex(2), s.Radius(6), s.Padding(4), s.Gap(2), s.Shadow(s.BoxShadow{Y: 12, Blur: 30, Color: design.Text.Alpha(.12)}, s.BoxShadow{Y: 2, Blur: 6, Color: design.Text.Alpha(.05)})).Label(locales.EditorSelection()).Children(func() {
			for i := bold; i <= strike; i++ {
				session.commandButton(i).Style(s.Width(28), s.Height(28), s.Radius(6), s.TextColor(design.Secondary)).Checked(func() bool {
					f := format.Get()
					switch i {
					case bold:
						return f.Bold == richtext.FormatOn
					case italic:
						return f.Italic == richtext.FormatOn
					case underline:
						return f.Underline == richtext.FormatOn
					default:
						return f.Strikethrough == richtext.FormatOn
					}
				})
			}
			session.highlightTool()
			design.IconButton("clear-formatting", locales.EditorClearFormatting(), func() { clearFormatting(doc); body.Focus() }).Style(s.Width(28), s.Height(28))
			ui.Box().Style(design.Line, s.Width(1), s.Height(18), s.Margin(0, 2))
			anchor := design.IconButton("link", locales.EditorLink(), func() { link.Set(!link.Peek()) }).Style(activeTool, s.Width(28), s.Height(28)).Checked(func() bool { return format.Get().Link != "" })
			session.linkPopover(anchor, link)
		})
	})
}

func (session *Session) linkPopover(anchor ui.Element, link *ui.Signal[bool]) {
	doc, body := session.doc, session.body
	ui.PopoverBase(anchor, link, func(panel ui.Element) {
		panel.Material(popoverSurface).Style(editorPopover, entrance(popoverIn), s.Width(288), s.Padding(12), s.Gap(8))
		initial := ui.Untrack(doc.Formatting).Link
		value, warning := ui.NewSignal(initial), ui.NewSignal("")
		ui.Watch(value.Get, func(string, string) { warning.Set("") })
		set := func(target string) {
			setLink(doc, initial, target)
			link.Set(false)
			body.Focus()
		}
		apply := func() {
			target, err := normalizeLink(value.Peek())
			if err != nil {
				warning.Set(err.Error())
				return
			}
			set(target)
		}
		ui.Text(locales.EditorLinkAddress).Style(design.Caption)
		ui.TextInput(value).Placeholder("https://example.com").OnSubmit(apply).Label(locales.EditorEnterLink()).Style(settingInput).Focus()
		ui.Show(func() bool { return warning.Get() != "" }, func() { ui.Text(warning).Style(design.Caption, s.TextColor(design.Danger)) })
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Spacer()
			if initial != "" {
				ui.Button(locales.Remove).Style(design.Ghost).OnClick(func() { set("") })
			}
			ui.Button(locales.EditorApply).Style(design.PrimaryButton).OnClick(apply)
		})
	}, ui.Placement{Side: ui.SideBottom, Align: s.Start, Offset: 12, EdgeMargin: 8})
}

// A change to a portion of a link applies to the entire link, while
// retaining the original text selection and the other marks in each run.
func setLink(doc *richtext.Document, old, target string) {
	a, b := doc.Selection()
	if old == "" || a == b {
		doc.SetLink(target)
		return
	}
	lo, hi := min(a, b), max(a, b)
	text := doc.Text()
	left, right := text.ParagraphRange(lo)
	for lo > left && text.AttributesAt(lo-1).Link == old {
		lo--
	}
	for hi < right && text.AttributesAt(hi).Link == old {
		hi++
	}
	doc.Edit(func(e *richtext.Edit) { e.Format(lo, hi, func(attr *richtext.Attributes) { attr.Link = target }) })
}

func normalizeLink(input string) (string, error) {
	raw := strings.TrimSpace(input)
	if raw == "" {
		return "", nil
	}
	if !strings.Contains(raw, ":") {
		raw = "https://" + raw
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", errors.New(locales.EditorInvalidLink())
	}
	switch u.Scheme {
	case "http", "https":
		if u.Hostname() == "" {
			return "", errors.New(locales.EditorMissingHost())
		}
	case "mailto", "tel":
		if u.Opaque == "" {
			return "", errors.New(locales.EditorIncompleteLink())
		}
	default:
		return "", errors.New(locales.EditorUnsupportedLink())
	}
	return u.String(), nil
}
