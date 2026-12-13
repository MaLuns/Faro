package editor

import (
	"fmt"
	"math"
	"runtime"
	"slices"
	"unicode/utf8"

	"github.com/egoist/mygo/i18n"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/richtext"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/studio"
	"github.com/MaLuns/faro/locales"
)

// EmptyView has no document, save timer or active writing clock.
func EmptyView(settingsOpen *ui.Signal[bool]) {
	ui.OnCleanup(func() { settingsOpen.Set(false) })
	options := ui.NewSignal(readSettings())
	ui.Watch(preferenceChanges.Get, func(int, int) { options.Set(readSettings()) })
	ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Align(s.Center), s.Justify(s.Center), s.Grow(1), s.Gap(12)).Children(func() {
			ui.Icon(design.Icon("file")).Style(s.FontSize(26), s.TextColor(design.Muted))
			ui.Text(locales.EditorEmpty).Style(s.FontSize(15), s.FontWeight(600), s.TextColor(design.Text))
		})
		ui.Divider().Style(design.Line, s.Opacity(.5))
		statusRow().Children(func() {
			ui.Text(locales.WordCount(0)).Style(s.TextColor(design.Secondary))
			ui.Text(locales.EditorSessionNet("+0")).Style(s.TextColor(design.Success))
			ui.Text(locales.EditorSessionTime(FormatDuration(0)))
			ui.Text(locales.EditorSpeed(0))
			ui.Spacer()
			design.IconButton("clock", locales.VersionHistory(), nil).Style(s.Width(20), s.Height(20), activeTool).Disabled(true)
			ui.Button(locales.Saved).Label(locales.Save()).Style(design.Ghost, s.FontSize(9.64)).Disabled(true)
		})
		ui.Show(settingsOpen, func() {
			settingsPanel(options, func() { settingsOpen.Set(false) }, nil)
		})
	})
}

// Element.Size reports the previous frame. Measure the actual writing column
// during layout so that text wraps at its final inset before the first paint.
type stageMeasure struct{ width *ui.Signal[float32] }

func (stageMeasure) ContentSize() (float32, float32) { return 0, 0 }
func (m stageMeasure) Place(w, _ float32)            { m.width.Set(w) }

func (session *Session) View() {
	c := ui.Current()
	ui.Watch(preferenceChanges.Get, func(int, int) { session.options.Set(readSettings()) })
	session.autosave(c)
	ui.OnCleanup(func() { session.searchOpen.Set(false) })
	keys := activeShortcuts
	ui.DynamicOn(keys.Get, func(keys Shortcuts) {
		for i := saveDocument; i <= formatDocument; i++ {
			if k := keys[i]; !k.IsZero() {
				ui.Shortcut(k.Mods, k.Key, func() {
					if !c.ShortcutRepeated() {
						session.run(i)
					}
				})
			}
		}
	})
	highlights := newAnnotations(s.Of(s.Background(design.Primary.Alpha(.12)), s.Underline(true)))
	ui.Column().Style(s.Grow(1), s.MinWidth(0), s.MinHeight(0)).Children(func() {
		ui.Box().Style(s.Height(0), s.Width(s.Fill)).Placer(stageMeasure{session.stageWidth})
		ui.Column().Style(s.Grow(1), s.MinHeight(0)).Children(func() {
			ui.DynamicOn(session.options.Get, func(p settings) { p.guides(session.scroll) })
			window := c.Size()
			ui.Column().Style(s.Grow(1), s.MinHeight(0), s.MarginTop(func() float32 {
				if window.Get().Width <= 900 {
					return 20
				}
				return 24
			})).Children(func() {
				// Only the rich text options require rebuilding the native
				// editor. Background changes keep its focus and selection.
				ui.DynamicOn(func() textOptions { return session.options.Get().textOptions }, func(p textOptions) {
					ui.DynamicOn(locales.EditorPlaceholder, func(placeholder string) {
						session.writingArea(p, placeholder, keys, highlights)
					})
				})
			})
		})
		// Tracking must continue while the status bar is hidden.
		seconds := studio.Track(session.db, session.id, session.doc.Version)
		ui.OnCleanup(func() { session.seconds += seconds.Peek() })
		ui.Show(func() bool { return session.HideStatus == nil || !session.HideStatus() }, func() {
			ui.Divider().Style(design.Line, s.Opacity(.5))
			session.statusBar(seconds)
		})
		ui.Show(session.searchOpen, func() { session.findBar(highlights, keys) })
		ui.Show(session.settingsOpen, func() {
			settingsPanel(session.options, func() { session.settingsOpen.Set(false); session.body.Focus() }, session.format)
		})
		session.formatNotice()
		session.markDialog()
	})
}

func writingTheme(p textOptions) *richtext.Theme {
	t := richtext.DefaultTheme()
	t.Caret = design.Primary
	t.Selection = design.Primary.Alpha(.18)
	t.ParagraphSpacing = float32(p.Spacing)
	t.CodeSize = .88
	t.CodeBackground, t.CodeBlockBackground = design.Raised, design.Raised
	t.CodeBlockRadius = 6 / float32(p.FontSize)
	t.CodeBlockPadding = [2]float32{16 / float32(p.FontSize), 16 / float32(p.FontSize)}
	t.Indent = 1.75
	t.QuoteBar = design.Primary.Alpha(.68)
	for i, scale := range []float32{1.8, 1.42, 1.18} {
		size := 16 * scale / float32(p.FontSize)
		t.Headings[i] = richtext.HeadingStyle{Size: size, Weight: 650, Color: design.Text, Top: 1.6, Bottom: .65 * size}
	}
	return t
}

func (p textOptions) family() string {
	if p.Font != "" {
		return p.Font
	}
	// Preserve full-width Chinese punctuation when the system UI face
	// would otherwise substitute proportional punctuation.
	switch runtime.GOOS {
	case "darwin":
		return "PingFang SC"
	case "windows":
		return "Microsoft YaHei UI"
	default:
		return ""
	}
}

func (p textOptions) editorOptions(label string, highlights *annotations) richtext.EditorOptions {
	return richtext.EditorOptions{
		Label: label, Font: p.family(), FontSize: float32(p.FontSize), LineHeight: float32(p.LineHeight),
		Theme: writingTheme(p),
		Spans: func(index int, style richtext.ParagraphStyle, spans []ui.Span) []ui.Span {
			if !style.CodeBlock {
				for i := range spans {
					span := &spans[i]
					if style.Heading != 0 {
						span.Style = s.Of(span.Style, s.LetterSpacing(float32(-.02*p.FontSize)))
					} else if p.Tracking != 0 {
						span.Style = s.Of(span.Style, s.LetterSpacing(float32(p.Tracking*p.FontSize)))
					}
					if p.Bold && style.Heading == 0 {
						span.Style = s.Of(span.Style, s.FontWeight(600))
					}
				}
			}
			if highlights != nil {
				spans = highlights.paint(index, spans)
			}
			// MyGo's built-in prose indent skips the opening paragraph and
			// text following an empty line. Pad just the first glyph instead,
			// without inserting whitespace or shifting any text offsets.
			if p.Indent > 0 && len(spans) > 0 && style.Heading == 0 && style.List == richtext.NoList && style.Row == richtext.NoRow && !style.CodeBlock && style.Align == richtext.AlignStart {
				first := spans[0]
				if _, n := utf8.DecodeRuneInString(first.Text); n < len(first.Text) {
					spans[0].Text = first.Text[n:]
					first.Text = first.Text[:n]
					spans = slices.Insert(spans, 0, first)
				}
				spans[0].Style = s.Of(first.Style, s.Padding(0, 0, 0, float32(p.Indent*p.FontSize)))
			}
			return spans
		},
	}
}

func (o settings) textInset(width float32, compact bool) float32 {
	if compact {
		return 20
	}
	return max(float32(o.Padding), (width-float32(o.Width))/2)
}

func (session *Session) writingArea(p textOptions, placeholder string, keys ui.Reader[Shortcuts], highlights *annotations) {
	doc := session.doc
	marks := session.activeMarks()
	opts := p.editorOptions(locales.EditorBody(), highlights)
	opts.TagStyle = marks.style
	opts.SpansVersion = func() int { return highlights.version.Get() + markVersion.Get() }
	opts.Placeholder = placeholder
	opts.OnCommand = session.documentCommand
	opts.OnChange = punctuationInput(doc, p.Formatting)
	// Keep the scroll viewport full width. Only the text column is inset.
	window := ui.Current().Size()
	body := richtext.EditorBase(doc, opts).TrackScroll(session.scroll).
		ScrollbarStyle(ui.ScrollbarStyle{TrackWidth: 6, ThumbWidth: 6, Flush: true}).
		Style(s.Width(s.Fill), s.Grow(1), s.MinHeight(0), s.PaddingX(func() float32 {
			return session.options.Get().textInset(session.stageWidth.Get(), window.Get().Width <= 900)
		}))
	body.OnKey(func(e ui.KeyEvent) bool {
		if e.Key == ui.KeyEnter && e.Mods == 0 && session.enter(p.Formatting) {
			return true
		}
		// Insert backticks literally without disabling other Markdown shortcuts.
		if e.Key == ui.KeyBackquote && e.Mods == 0 {
			doc.InsertText("`")
			return true
		}
		return session.documentKey(e, keys.Peek())
	})
	session.body = body
	if !session.settingsOpen.Peek() && !session.searchOpen.Peek() {
		body.Focus()
	}
	ui.OnCleanup(func() {
		if session.body.ID() == body.ID() {
			session.body = ui.Element{}
		}
	})
	session.markDetails(body, marks)
	session.selectionMenu()
}

func FormatDuration(seconds int64) string {
	return fmt.Sprintf("%02d:%02d:%02d", seconds/3600, seconds/60%60, seconds%60)
}
func perMinute(words, seconds int64) int {
	if seconds <= 0 || words <= 0 {
		return 0
	}
	return int(math.Round(float64(words) * 60 / float64(seconds)))
}

// SaveIndicator is shared by the document tab and its save control.
func (session *Session) SaveIndicator() s.Color {
	switch session.status.Get() {
	case saved:
		return design.Success
	case saving:
		return design.Primary
	case changed:
		return design.Warning
	default:
		return design.Danger
	}
}

func statusRow() ui.Element {
	return ui.Row().Label(locales.EditorStatusBar()).Style(s.Height(27), s.Padding(0, 12), s.Gap(10), s.FontSize(9.64), s.TextColor(design.Muted), s.NoShrink(true))
}

func (session *Session) statusBar(seconds ui.Reader[int64]) {
	words := ui.NewMemo(session.WordCount)
	net := func() int { return words.Get() - session.startWords }
	duration := func() int64 { return session.seconds + seconds.Get() }
	statusRow().Children(func() {
		ui.Row().Style(s.Grow(1), s.MinWidth(0), s.Gap(10), s.Overflow(s.Clip), s.SingleLine(true)).Children(func() {
			ui.Text(func() string { return locales.WordCount(words.Get()) }).Style(s.FontWeight(500), s.TextColor(design.Secondary))
			ui.Text(func() string {
				return locales.EditorSessionNet(i18n.FormatNumber(i18n.Locale(), net(), i18n.NumberOptions{SignDisplay: i18n.SignAlways}))
			}).Style(s.TextColor(func() s.Color {
				if net() < 0 {
					return design.Danger
				}
				return design.Success
			}))
			ui.Text(func() string { return locales.EditorSessionTime(FormatDuration(duration())) }).Label(locales.EditorSessionDuration())
			ui.Show(func() bool { return session.stageWidth.Get() > 460 }, func() {
				ui.Text(func() string { return locales.EditorSpeed(perMinute(int64(net()), duration())) })
			})
			ui.Show(func() bool { return session.stageWidth.Get() > 1000 }, func() {
				day := ui.NewMemo(func() string {
					session.savedVersion.Get()
					seconds.Get()
					today, err := studio.Today(session.db, session.bookID)
					if err != nil {
						return locales.EditorTodayUnavailable()
					}
					return locales.EditorToday(int(today.Words), int(today.Added), int(today.Deleted), FormatDuration(today.Seconds), perMinute(today.Words, today.Seconds))
				})
				ui.Box().Style(s.Width(1), s.Height(12), design.Line)
				ui.Text(day)
			})
			ui.Show(session.chapterLimitReached, func() {
				ui.Text(locales.EditorChapterLimit).Style(s.Radius(9), s.Padding(2, 6), s.TextColor(design.Primary), s.Background(design.Primary.Alpha(.1)))
			})
		})
		ui.Row().Style(s.Gap(4), s.NoShrink(true)).Children(func() {
			session.historyButton()
			ui.Button("").Style(design.Ghost, s.Height(20), s.Padding(0, 6), s.Gap(6), s.FontSize(9.64), s.FontWeight(500), s.TextColor(func() s.Color {
				if state := session.status.Get(); state == failed || state == conflict {
					return design.Danger
				}
				return design.Muted
			})).
				Label(locales.Save()).Tooltip(shortcutTip(saveDocument)).OnClick(func() { session.run(saveDocument) }).Children(func() {
				session.SaveDot()
				ui.Text(func() string {
					switch session.status.Get() {
					case changed:
						return locales.EditorUnsaved()
					case saving:
						return locales.EditorSaving()
					case failed:
						return locales.SaveFailed()
					case conflict:
						return locales.EditorConflict()
					default:
						return locales.Saved()
					}
				}).Role(ui.RoleStatus)
			})
		})
	})
}
