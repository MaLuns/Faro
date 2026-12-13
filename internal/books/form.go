package books

import (
	"math"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func bookForm(panel ui.Element, b library.Book, cancel func(), save func(library.Book) error) {
	title, genre, summary := ui.NewSignal(b.Title), ui.NewSignal(b.Genre), ui.NewSignal(b.Summary)
	target, photo := ui.NewSignal(strconv.FormatInt(b.TargetWords, 10)), ui.NewSignal(b.Cover)
	status := ui.NewSignal(b.Status)
	errorText := ui.NewSignal("")
	submit := func() {
		if strings.TrimSpace(title.Peek()) == "" {
			return
		}
		raw := strings.TrimSpace(target.Peek())
		if raw == "" {
			raw = "0"
		}
		number, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || number < 0 {
			errorText.Set(locales.BooksInvalidTarget())
			return
		}
		b.Title, b.Genre, b.Summary, b.TargetWords, b.Cover = title.Peek(), genre.Peek(), summary.Peek(), number, photo.Peek()
		b.Status = status.Peek()
		if err := save(b); err != nil {
			errorText.Set(err.Error())
		}
	}
	heading, action := locales.NewBook, locales.BooksCreateAndOpen
	if b.ID != 0 {
		heading, action = locales.BooksEdit, locales.Save
	}
	modal(panel, heading, 624, cancel, func() {
		ui.Column().Style(s.NoShrink(true), s.Gap(16)).Children(func() {
			ui.Row().Style(s.Gap(20), s.Align(s.Stretch)).Children(func() {
				ui.DynamicOn(photo.Get, func(current library.Cover) {
					coverPicker(current, "photo", locales.BooksChooseCover, photo.Set).Style(
						s.Width(150), s.Height(225), s.When(current.Empty(), s.BorderStyle(s.Dashed)), s.Hover(s.BorderColor(d.Primary)))
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Justify(s.SpaceBetween)).Children(func() {
					bookField(locales.BooksTitle, func() {
						ui.TextInput(title).Placeholder(locales.BooksTitleHint).OnSubmit(submit).Label(locales.BooksTitle).Style(bookInput).Focus()
					})
					bookField(locales.BooksGenre, func() {
						ui.TextInput(genre).Placeholder(locales.BooksGenreHint).Label(locales.BooksGenre).Style(bookInput)
					})
					ui.Row().Style(s.Gap(14)).Children(func() {
						bookField(locales.BooksWordGoal, func() { wordGoalInput(target) }).Style(s.Grow(1))
						if b.ID != 0 {
							bookField(locales.BooksWritingStatus, func() { statusPicker(status) }).Style(s.Grow(1))
						}
					})
				})
			})
			bookField(locales.BooksSummary, func() {
				ui.TextArea(summary).Placeholder(locales.BooksSummaryHint).Label(locales.BooksSummary).Style(bookInput, s.Height(106), s.FixedLineHeight(22))
			})
			ui.Show(func() bool { return errorText.Get() != "" }, func() { ui.Text(errorText).Style(caption, s.TextColor(d.Danger)) })
		})
	}, func() {
		ui.Button(locales.Cancel).Style(d.Button, medium, s.MinWidth(68)).OnClick(cancel)
		ui.Button(action).Style(d.PrimaryButton, medium, s.MinWidth(68), s.Disabled(s.Opacity(.6))).Disabled(func() bool { return strings.TrimSpace(title.Get()) == "" }).OnClick(submit)
	})
}

var bookInput = s.Of(s.Width(s.Fill), s.Height(40), s.Radius(8), s.Padding(8, 12), s.FontSize(15),
	s.Background(s.LightDark(d.Background, d.Raised)), s.TextColor(d.Text), s.PlaceholderColor(d.Muted), s.BorderColor(d.Border), s.BorderWidth(1),
	s.Focused(s.BorderColor(d.Primary), s.Shadow(s.BoxShadow{Spread: 2, Color: d.Primary.Alpha(.12)})))

func bookField(label func() string, input func()) ui.Element {
	return ui.Column().Style(s.Gap(6), s.MinWidth(0)).Children(func() {
		ui.Text(label).Style(caption, s.FixedLineHeight(19), s.FontWeight(500))
		input()
	})
}

func wordGoalInput(target *ui.Signal[string]) {
	ui.TextInput(target).Placeholder(locales.BooksNoGoal).Label(locales.BooksWordGoal).Step(1).Style(bookInput).OnKey(func(ev ui.KeyEvent) bool {
		if ev.Mods != 0 || ev.Key != ui.KeyUp && ev.Key != ui.KeyDown {
			return false
		}
		number, _ := strconv.ParseInt(target.Peek(), 10, 64)
		if ev.Key == ui.KeyUp && number < math.MaxInt64 {
			number++
		} else if ev.Key == ui.KeyDown && number > 0 {
			number--
		}
		target.Set(strconv.FormatInt(max(0, number), 10))
		return true
	})
}

func statusPicker(status *ui.Signal[string]) {
	picker := ui.SelectBase(status)
	label := func() string { return locales.BooksStatus(status.Get()) }
	picker.Trigger.Label(locales.BooksWritingStatus).Value(label).Style(bookInput, d.Colors, s.Justify(s.SpaceBetween),
		s.Hover(s.BorderColor(d.Primary.Alpha(.4))), s.Checked(s.BorderColor(d.Primary))).Checked(picker.Open).Children(func() {
		ui.Text(label)
		ui.Icon(d.Icon("chevron-down")).Style(d.Motion, s.FontSize(16), s.TextColor(d.Secondary), s.Rotate(func() float32 {
			if picker.Open() {
				return 180
			}
			return 0
		}))
	})
	picker.Popup(func(panel ui.Element) {
		panel.Style(d.Card, s.Radius(8), s.Padding(4, 0), s.Shadow(s.BoxShadow{Y: 4, Blur: 20, Color: s.Hex("#000000").Alpha(.12)}, s.BoxShadow{Y: 1, Blur: 4, Color: s.Hex("#000000").Alpha(.05)}))
		for _, value := range []string{"writing", "archived"} {
			picker.Item(value).Label(locales.BooksStatus(value)).Style(d.Colors, s.Justify(s.SpaceBetween), s.Padding(6, 12), s.FontSize(15), s.TextColor(d.Text),
				s.Focused(s.Background(d.Raised)), s.Checked(s.Background(d.Raised), s.FontWeight(500))).Children(func() {
				ui.Text(locales.BooksStatus(value))
				ui.Show(func() bool { return status.Get() == value }, func() {
					ui.Icon(d.Icon("check")).Style(s.FontSize(16), s.TextColor(d.Primary))
				})
			})
		}
	})
}
