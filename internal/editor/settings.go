package editor

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/filedialog"
	"github.com/MaLuns/faro/locales"
)

type textOptions struct {
	Font                                            string
	FontSize, LineHeight, Tracking, Indent, Spacing float64
	Bold                                            bool
	Formatting                                      formatting
}

const (
	maxImageBlur    = 32
	maxChapterWords = 20_000
)

type settings struct {
	textOptions
	HighlightColor                        string
	Width, Padding                        float64
	Guides                                bool
	Tone, GuideStyle, Image, Fit          string
	ImagePosition                         int // Row-major index in the 3×3 alignment grid.
	GuideOpacity, ImageOpacity, ImageBlur float64
	SaveDelay                             float64
}

// Notify other open writing windows when preferences change.
var preferenceChanges = ui.NewSignal(0)

func defaults() settings {
	return settings{
		textOptions: textOptions{
			FontSize: 16, LineHeight: 2, Tracking: .06, Indent: 2,
			Formatting: formatting{EmptyLines: "collapse", TrimSpaces: true, AutoPair: true},
		},
		Width: 1200, Padding: 24,
		HighlightColor: defaultHighlightColor,
		Tone:           "paper", GuideStyle: "solid", GuideOpacity: .25,
		Fit: "cover", ImagePosition: 4, ImageOpacity: .2,
		SaveDelay: float64(saveDelay.Milliseconds()),
	}
}

func readSettings() settings {
	p := defaults()
	preferences.Get("editor", &p)
	if color, err := s.ParseHex(p.HighlightColor); err != nil || color.Alpha(highlightOpacity).A == 0 {
		p.HighlightColor = defaultHighlightColor
	}
	p.SaveDelay = max(100, min(60000, p.SaveDelay))
	p.FontSize = max(10, min(72, p.FontSize))
	p.LineHeight = max(1, min(3, p.LineHeight))
	p.ImageBlur = max(0, min(maxImageBlur, p.ImageBlur))
	p.Formatting.Threshold = max(0, min(maxChapterWords, p.Formatting.Threshold))
	if p.ImagePosition < 0 || p.ImagePosition > 8 {
		p.ImagePosition = defaults().ImagePosition
	}
	return p
}

func saveSettings(previous, next settings) error {
	if previous == next {
		return nil
	}
	if err := preferences.Set("editor", next); err != nil {
		// MyGo updates its cache before writing the preference file.
		_ = preferences.Set("editor", previous)
		return err
	}
	preferenceChanges.Set(preferenceChanges.Peek() + 1)
	return nil
}

// BodyFont follows the editor's body font. An empty family uses the default.
func BodyFont() string {
	preferenceChanges.Get()
	return readSettings().Font
}

// SetBodyFont updates the body font across open writing windows.
func SetBodyFont(font string) error {
	previous := readSettings()
	p := previous
	p.Font = font
	return saveSettings(previous, p)
}

// AutosaveDelay is shared by document and timeline editors.
func AutosaveDelay() time.Duration {
	return time.Duration(readSettings().SaveDelay) * time.Millisecond
}

// Preference controls follow the panel's lifetime. Updating one value
// redraws the page while keeping focus and scroll in this panel.
func field[T comparable](ptr *T, save func()) *ui.Signal[T] {
	v := ui.NewSignal(*ptr)
	ui.Watch(v.Get, func(next, _ T) {
		if next != *ptr {
			*ptr = next
			save()
		}
	})
	return v
}

var (
	settingCard    = s.Of(control, s.Background(design.Raised.Alpha(.28)), s.Radius(6), s.BorderWidth(1), s.BorderColor(design.Border.Alpha(.65)), s.Padding(10), s.MinWidth(0), s.Gap(8), s.FocusWithin(s.BorderColor(design.Primary.Alpha(.45)), s.Background(design.Raised.Alpha(.45))))
	settingLabel   = s.Of(s.FontSize(12), s.FontWeight(500), s.TextColor(design.Text), s.SingleLine(true))
	settingCaption = s.Of(s.FontSize(10), s.TextColor(design.Muted), s.SingleLine(true))
	settingHalf    = s.Of(settingCard, s.Grow(1), s.Width(0), s.MinHeight(56))
	settingInput   = s.Of(control, s.Background(design.Background), s.FontSize(13), s.BorderColor(design.Border), s.Radius(8),
		s.Focused(s.BorderColor(design.Primary.Alpha(.58)), s.Shadow(s.BoxShadow{Spread: 3, Color: design.Primary.Alpha(.11)})))
)

func settingsPanel(options *ui.Signal[settings], closePanel, format func()) {
	window := ui.Current().Size()
	ui.Column().Label(locales.EditorSettingsPanel()).Material(popoverSurface).Style(editorPopover, entrance(inspectorIn), s.Padding(0), s.Gap(0), s.MaxWidth(s.Fill), s.Position(s.Absolute), s.Top(8), s.Bottom(38), s.ZIndex(3), s.Overflow(s.Clip), s.Dynamic(func() s.Attr {
		if window.Get().Width <= 900 {
			return s.Of(s.Width(360), s.Right(8))
		}
		return s.Of(s.Width(380), s.Right(12))
	})).Children(func() {
		tab, reset := ui.NewSignal(0), ui.NewSignal(0)
		errorText := ui.NewSignal("")
		p, d := options.Peek(), defaults()
		ui.Watch(options.Get, func(v, _ settings) {
			if v != p {
				p = v
				reset.Set(reset.Peek() + 1)
			}
		})
		save := func() {
			if err := saveSettings(options.Peek(), p); err != nil {
				errorText.Set(locales.EditorSettingsError(err.Error()))
				p = options.Peek()
				reset.Set(reset.Peek() + 1)
				return
			}
			errorText.Set("")
		}
		ui.Shortcut(0, ui.KeyEscape, closePanel)
		ui.Row().Style(s.Height(52), s.Padding(0, 14), s.Gap(12)).Children(func() {
			settingIcon("adjustments-horizontal", 32)
			ui.Column().Style(s.Grow(1), s.Gap(1)).Children(func() {
				ui.Text(locales.EditorSettings).Style(s.FontSize(13), s.FontWeight(600))
				ui.Text(locales.EditorSettingsHint).Style(settingCaption)
			})
			ui.Button(locales.ResetAll).Style(design.Ghost, s.FontSize(11), s.Height(28), s.Padding(0, 8)).OnClick(func() { p = d; save(); reset.Set(reset.Peek() + 1) })
			design.IconButton("x", locales.SettingsClose(), closePanel).Style(s.Width(28), s.Height(28))
		})
		ui.Divider().Style(design.Line)
		sections := [...]string{locales.EditorLayoutSection(), locales.EditorBackgroundSection(), locales.EditorFormatSection()}
		ui.Row().Label(locales.EditorSections()).Style(s.Height(44), s.Gap(4), s.Padding(6), s.Background(design.Raised.Alpha(.3))).Children(func() {
			for i, label := range []string{locales.EditorLayout(), locales.EditorBackground(), locales.EditorFormat()} {
				active := func() bool { return tab.Get() == i }
				ui.Button("").Label(sections[i]).Checked(active).Style(design.Ghost, s.Height(32), s.Width(0), s.Grow(1), s.Gap(6), s.Radius(6), s.FontWeight(500), s.FontSize(11), s.Checked(s.Background(design.Surface), s.TextColor(design.Text), s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: design.Text.Alpha(.06)}))).OnClick(func() { tab.Set(i) }).Children(func() {
					ui.Icon(design.Icon([]string{"file-text", "palette", "sparkles"}[i])).Style(s.FontSize(14), s.TextColor(func() s.Color {
						if active() {
							return design.Primary
						}
						return design.Muted
					}))
					ui.Text(label)
				})
			}
		})
		ui.Divider().Style(design.Line)
		ui.Show(func() bool { return errorText.Get() != "" }, func() { ui.Text(errorText).Style(s.TextColor(design.Danger), s.Padding(4, 12)) })
		ui.DynamicOn(reset.Get, func(int) {
			ui.DynamicOn(tab.Get, func(page int) {
				ui.ScrollView().Style(s.Grow(1), s.MinHeight(0), s.Padding(12), s.Gap(8)).Children(func() {
					switch page {
					case 0:
						typographyPanel(&p, d, save)
						autoSaveField(&p.SaveDelay, d.SaveDelay, save)
					case 1:
						backgroundPanel(&p, d, save, errorText)
					case 2:
						formattingPanel(&p.Formatting, d.Formatting, save, format)
					}
				})
			})
		})
	})
}

func settingIcon(name string, size int) {
	ui.Box().Style(s.Align(s.Center), s.Justify(s.Center), s.Width(size), s.Height(size), s.Radius(8), s.Background(design.Primary.Alpha(.1))).Children(func() {
		ui.Icon(design.Icon(name)).Style(s.FontSize(17), s.TextColor(design.Primary))
	})
}

func settingRow(children func()) {
	ui.Row().Style(s.Align(s.Stretch), s.Gap(8)).Children(children)
}

func resetSetting[T comparable](name func() string, value *ui.Signal[T], def T) {
	reset := func() string { return locales.EditorResetOption(name()) }
	ui.Button("").Label(reset).Tooltip(reset).Style(design.Ghost, s.Width(20), s.Height(20), s.Padding(0), s.Radius(5)).Disabled(func() bool { return value.Get() == def }).OnClick(func() { value.Set(def) }).Children(func() {
		ui.Icon(design.Icon("restore")).Style(s.FontSize(14))
	})
}

func rangeSetting(label func() string, unit string, ptr *float64, def, lo, hi, step float64, save func()) {
	v := field(ptr, save)
	ui.Column().Style(settingHalf, s.Height(66), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(label).Style(settingLabel)
			ui.Spacer()
			ui.Text(func() string {
				n := v.Get()
				switch unit {
				case "%":
					return fmt.Sprintf("%.0f%%", 100*n)
				case "indent":
					return locales.EditorIndentSize(strconv.FormatFloat(n, 'f', -1, 64))
				case "words":
					if n == 0 {
						return locales.EditorOff()
					}
					return locales.WordCount(int(n))
				}
				if step == .1 {
					return fmt.Sprintf("%.1f%s", n, unit)
				}
				if step == .01 {
					return fmt.Sprintf("%.2f%s", n, unit)
				}
				return fmt.Sprintf("%.4g%s", n, unit)
			}).Style(s.FontSize(11), s.TextColor(design.Secondary))
			resetSetting(label, v, def)
		})
		slider := ui.SliderBase(v, lo, hi, ui.SliderOptions{Step: step}).Label(label).Group().Style(s.Width(s.Fill), s.Height(14), s.Padding(0, 6.5), s.Cursor(s.CursorPointer))
		size := slider.Size()
		slider.Children(func() {
			ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Right(0), s.Top(5.5), s.Height(3), s.Radius(1.5), s.Background(design.Muted.Alpha(.26)))
			ui.Box().Style(s.Position(s.Absolute), s.Left(func() float32 {
				return float32((v.Get()-lo)/(hi-lo)) * (size.Get().Width - 13)
			}), s.Top(.5), s.Width(13), s.Height(13), s.Radius(6.5), s.BorderWidth(2), s.BorderColor(design.Surface), s.Background(design.Primary),
				s.Shadow(s.BoxShadow{Y: 1, Blur: 4, Color: design.Primary.Alpha(.28)}), thumbPress, s.GroupPressed(s.Scale(1.16)))
		})
	})
}

func toggleSetting(label func() string, description string, ptr *bool, def bool, save func(), attrs ...s.Attr) *ui.Signal[bool] {
	v := field(ptr, save)
	ui.Row().Style(attrs...).Style(s.Gap(6)).Children(func() {
		ui.Button("").Label(label).Style(design.Ghost, s.Padding(0), s.Grow(1), s.MinWidth(0), s.Gap(2), s.Align(s.Stretch), s.Direction(s.Vertical)).OnClick(func() { v.Set(!v.Peek()) }).Children(func() {
			ui.Text(label).Style(settingLabel, s.SingleLine(false)).Tooltip(label)
			if description != "" {
				ui.Text(description).Style(settingCaption, s.SingleLine(false)).Tooltip(description)
			}
		})
		resetSetting(label, v, def)
		design.Switch(v, label())
	})
	return v
}

func typographyPanel(p *settings, d settings, save func()) {
	ui.Column().Style(settingCard, s.Height(83)).Children(func() {
		ui.Text(locales.EditorFont).Style(settingLabel)
		ui.DynamicOn(locales.EditorDefaultFont, func(defaultFont string) {
			fonts := []string{defaultFont}
			for _, f := range ui.FontFamilies() {
				fonts = append(fonts, f.Name)
			}
			value := p.Font
			if value == d.Font {
				value = defaultFont
			}
			font := ui.NewSignal(value)
			ui.Combobox(font, fonts).Label(locales.EditorFont()).Style(settingInput, s.Width(s.Fill), s.Height(35), s.FontSize(15)).OnChange(func() {
				p.Font = font.Peek()
				if p.Font == defaultFont {
					p.Font = d.Font
				}
				save()
			})
		})
	})
	settingRow(func() {
		rangeSetting(locales.EditorFontSize, "px", &p.FontSize, d.FontSize, 10, 72, 1, save)
		rangeSetting(locales.EditorLineHeight, "", &p.LineHeight, d.LineHeight, 1, 3, .1, save)
	})
	settingRow(func() {
		rangeSetting(locales.EditorTracking, "em", &p.Tracking, d.Tracking, -.1, .5, .01, save)
		rangeSetting(locales.EditorSpacing, "em", &p.Spacing, d.Spacing, 0, 3, .1, save)
	})
	settingRow(func() {
		rangeSetting(locales.EditorWidth, "px", &p.Width, d.Width, 480, 1400, 20, save)
		rangeSetting(locales.EditorPadding, "px", &p.Padding, d.Padding, 16, 160, 4, save)
	})
	settingRow(func() {
		rangeSetting(locales.EditorIndent, "indent", &p.Indent, d.Indent, 0, 4, .5, save)
		toggleSetting(locales.EditorBodyBold, locales.EditorBodyBoldHint(), &p.Bold, d.Bold, save, settingHalf)
	})
}

func backgroundPanel(p *settings, d settings, save func(), errText *ui.Signal[string]) {
	tone := field(&p.Tone, save)
	ui.Column().Style(settingCard, s.Height(115)).Children(func() {
		ui.Text(locales.EditorTone).Style(settingLabel)
		ui.Row().Style(s.Gap(6)).Children(func() {
			for i, value := range []string{"paper", "canvas", "soft"} {
				label := []func() string{locales.EditorPaper, locales.EditorCanvas, locales.EditorSoft}[i]
				ui.Button("").Label(func() string { return locales.EditorToneOption(label()) }).Checked(func() bool { return tone.Get() == value }).Style(design.Button, s.Height(67), s.Direction(s.Vertical), s.Width(0), s.Grow(1), s.Align(s.Stretch), s.Gap(6), s.Padding(6), s.FontSize(11), s.Background(s.Transparent), s.Checked(s.BorderColor(design.Primary), s.Background(design.Primary.Alpha(.05)), s.TextColor(design.Primary))).OnClick(func() { tone.Set(value) }).Children(func() {
					ui.Box().Style(s.Height(32), s.Radius(6), s.BorderWidth(1), s.BorderColor(design.Border), s.Background([]s.Color{design.Surface, design.Background, design.Raised}[i]))
					ui.Text(label).Style(s.TextAlign(s.Center))
				})
			}
		})
	})
	var guides *ui.Signal[bool]
	settingRow(func() {
		guides = toggleSetting(locales.EditorGuides, locales.EditorGuidesHint(), &p.Guides, d.Guides, save, settingHalf)
		rangeSetting(locales.EditorGuideOpacity, "%", &p.GuideOpacity, d.GuideOpacity, .05, 1, .05, save)
	})
	// Use the live panel value so hiding the field keeps the chosen style.
	ui.Show(guides, func() {
		ui.Column().Style(settingCard).Children(func() {
			ui.Text(locales.EditorGuideStyle).Style(settingLabel)
			ui.SelectNamed(field(&p.GuideStyle, save), []string{"solid", "dashed", "dotted", "double", "sketch", "wavy"}, locales.EditorGuideStyleOption).Label(locales.EditorGuideStyle()).Style(settingInput, s.Width(s.Fill))
		})
	})
	image := field(&p.Image, save)
	ui.Column().Style(settingCard).Children(func() {
		backgroundPicker(image, errText)
		ui.Show(func() bool { return image.Get() != "" }, func() {
			ui.Divider().Style(design.Line)
			ui.SelectNamed(field(&p.Fit, save), []string{"cover", "contain", "tile"}, locales.EditorImageFitOption).Label(locales.EditorImageFit()).Style(settingInput, s.Width(s.Fill), s.Height(32))
			ui.Row().Style(s.Gap(12)).Children(func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(8)).Children(func() {
					settingRow(func() {
						rangeSetting(locales.EditorImageOpacity, "%", &p.ImageOpacity, d.ImageOpacity, 0, .8, .05, save)
					})
					settingRow(func() {
						rangeSetting(locales.EditorImageBlur, "px", &p.ImageBlur, d.ImageBlur, 0, maxImageBlur, 1, save)
					})
				})
				imagePositionSetting(field(&p.ImagePosition, save), d.ImagePosition)
			})
		})
	})
}

func backgroundPicker(image, errText *ui.Signal[string]) {
	view := ui.Current()
	importing := ui.NewSignal(false)
	closed := false
	ui.OnCleanup(func() { closed = true })
	selected := func(file string, err error) {
		if closed || importing.Peek() {
			return
		}
		if err != nil {
			errText.Set(err.Error())
			return
		}
		importing.Set(true)
		errText.Set("")
		go func() {
			bg, err := importBackground(file)
			view.Post(func() {
				if closed {
					return
				}
				importing.Set(false)
				if err != nil {
					errText.Set(locales.EditorReadImageError(err.Error()))
					return
				}
				currentBackground = bg
				image.Set(bg.path)
			})
		}()
	}
	choose := func() {
		filedialog.Open(locales.EditorChooseImage(), locales.Images(), []string{"png", "jpeg", "jpg", "webp", "gif"}, selected)
	}
	ui.Row().Style(s.Gap(8), s.Cursor(s.CursorPointer)).Disabled(importing).OnClick(choose).Children(func() {
		settingIcon("photo", 36)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(1)).Children(func() {
			ui.Text(locales.EditorCustomBackground).Style(settingLabel)
			ui.Text(func() string {
				if image.Get() != "" {
					return locales.EditorBackgroundImported()
				}
				return locales.EditorBackgroundHint()
			}).Style(settingCaption)
		})
		ui.Button(func() string {
			if importing.Get() {
				return locales.EditorImporting()
			}
			if image.Get() != "" {
				return locales.EditorChange()
			}
			return locales.EditorImport()
		}).Style(design.Button, s.Height(28), s.Padding(0, 10), s.FontSize(12)).OnClick(choose)
		ui.Show(func() bool { return image.Get() != "" }, func() {
			ui.Button(locales.Remove).Style(design.Ghost, s.FontSize(12)).OnClick(func() { image.Set("") })
		})
	})
}

func imagePositionSetting(position *ui.Signal[int], def int) {
	ui.Column().Style(s.Width(114), s.Gap(6), s.NoShrink(true)).Children(func() {
		ui.Row().Children(func() {
			ui.Text(locales.EditorImagePosition).Style(settingLabel)
			ui.Spacer()
			resetSetting(locales.EditorImagePosition, position, def)
		})
		ui.RadioGroup(func() {
			var cells [9]ui.Element
			for i, name := range []string{
				"topLeft", "top", "topRight",
				"left", "center", "right",
				"bottomLeft", "bottom", "bottomRight",
			} {
				label := func() string { return locales.EditorImagePositionOption(name) }
				cells[i] = ui.RadioBase(position, i).Label(label).Tooltip(label).Style(control, s.Radius(5), s.Justify(s.Center), s.Cursor(s.CursorPointer),
					s.Hover(s.Background(design.Raised)), s.Checked(s.Background(design.Primary))).Children(func() {
					ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(design.Muted),
						s.When(func() bool { return position.Get() == i }, s.Background(s.Palette.AccentText)))
				})
				// RadioGroup advances one cell per arrow. Move a row vertically.
				cells[i].OnKey(func(e ui.KeyEvent) bool {
					if e.Mods != 0 || (e.Key != ui.KeyUp && e.Key != ui.KeyDown) {
						return false
					}
					next := (i + 3) % len(cells)
					if e.Key == ui.KeyUp {
						next = (i + len(cells) - 3) % len(cells)
					}
					position.Set(next)
					cells[next].Focus()
					return true
				})
			}
		}).Label(locales.EditorImagePosition).Style(s.Columns(s.Repeat(3, s.Fr(1))), s.Rows(s.Repeat(3, s.Fr(1))), s.Height(114),
			s.Padding(4), s.Gap(2), s.Background(design.Background), s.BorderWidth(1), s.BorderColor(design.Border), s.Radius(8))
	})
}

func formattingPanel(f *formatting, d formatting, save, format func()) {
	ui.Row().Style(settingCard, s.Gap(12), s.Background(design.Primary.Alpha(.05)), s.BorderColor(design.Primary.Alpha(.2))).Children(func() {
		settingIcon("sparkles", 36)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(2)).Children(func() {
			ui.Text(locales.EditorFormatDocument).Style(settingLabel)
			ui.Text(locales.EditorFormatSettingsHint).Style(settingCaption)
		})
		ui.Button(locales.FormatText).Style(design.PrimaryButton, s.Height(28), s.Padding(0, 10), s.FontSize(12)).Disabled(format == nil).OnClick(format)
	})
	ui.Row().Style(settingCard).Children(func() {
		ui.Text(locales.EditorEmptyLines).Style(settingLabel)
		ui.Spacer()
		ui.SelectNamed(field(&f.EmptyLines, save), []string{"keep", "collapse", "remove"}, locales.EditorEmptyLinesOption).Label(locales.EditorEmptyLines()).Style(settingInput, s.Width(176))
	})
	ui.Column().Style(settingCard).Children(func() {
		toggleSetting(locales.EditorTrimSpaces, "", &f.TrimSpaces, d.TrimSpaces, save)
		toggleSetting(locales.EditorSpaceLatin, "", &f.SpaceLatin, d.SpaceLatin, save)
		toggleSetting(locales.EditorChinesePunctuation, "", &f.ChinesePunctuation, d.ChinesePunctuation, save)
		toggleSetting(locales.EditorPeriodOnEnter, "", &f.PeriodOnEnter, d.PeriodOnEnter, save)
		toggleSetting(locales.EditorAutoPair, "", &f.AutoPair, d.AutoPair, save)
		toggleSetting(locales.EditorQuoteAfterColon, "", &f.QuoteAfterColon, d.QuoteAfterColon, save)
	})
	settingRow(func() {
		rangeSetting(locales.EditorThreshold, "words", &f.Threshold, d.Threshold, 0, maxChapterWords, 1000, save)
	})
}

func autoSaveField(ptr *float64, def float64, save func()) {
	value := field(ptr, save)
	text := ui.NewSignal(strconv.Itoa(int(value.Peek())))
	ui.Watch(value.Get, func(v, _ float64) { text.Set(strconv.Itoa(int(v))) })
	commit := func() {
		if n, err := strconv.Atoi(strings.TrimSpace(text.Peek())); err == nil {
			value.Set(float64(max(100, min(60000, n))))
		}
		text.Set(strconv.Itoa(int(value.Peek())))
	}
	ui.Column().Style(settingCard, s.Height(71), s.Gap(4), s.Margin(4, 0, 0, 0)).Children(func() {
		ui.Row().Style(s.Gap(8)).Children(func() {
			ui.Text(locales.EditorSaveInterval).Style(settingLabel)
			ui.Spacer()
			ui.TextInput(text).OnSubmit(commit).Label(locales.EditorSaveMilliseconds()).OnFocus(func(focused bool) {
				if !focused {
					commit()
				}
			}).Style(settingInput, s.Height(32), s.Width(96), s.TextAlign(s.End))
			ui.Text(locales.EditorMilliseconds).Style(design.Caption, s.FontSize(11))
			resetSetting(locales.EditorSaveInterval, value, def)
		})
		ui.Text(locales.EditorAutosaveHint).Style(settingCaption)
	})
}
