package naming

import (
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

var categories = []func() string{
	locales.NamingPerson, locales.NamingPlace, locales.NamingManual,
	locales.NamingElixir, locales.NamingArtifact, locales.NamingMartialArt,
}

func View(open *ui.Signal[bool], apply func(string)) {
	ui.Dialog(open, func(panel ui.Element) {
		d.Modal(panel)
		// Keep the dialog centered independently of the current batch.
		height := 568
		if apply != nil {
			height -= 52 // The character editor only offers people.
		}
		panel.Label(locales.NameGenerator).Style(s.Width(768), s.Height(height), s.MaxWidth(s.Fill), s.MaxHeight(s.Fill),
			s.Padding(0), s.Gap(0), s.Radius(16), s.Overflow(s.Clip), s.Background(d.Background))
		ui.Row().Style(s.Height(56), s.NoShrink(true), s.Padding(0, 16, 0, 20)).Children(func() {
			ui.Text(locales.NameGenerator).Style(d.Heading, s.FontSize(17))
			ui.Spacer()
			d.IconButton("x", locales.NamingClose, func() { open.Set(false) })
		})
		picker(open, apply)
	})
}

func picker(open *ui.Signal[bool], apply func(string)) {
	category := ui.NewSignal(0)
	lengths := []string{"random", "one", "two"}
	length := ui.NewSignal(lengths[0])
	surname, pattern, suffix := ui.NewSignal(""), ui.NewSignal(""), ui.NewSignal("")
	invalid := ui.NewSignal(false)
	results := ui.NewSignalFunc[[]candidate](nil, nil)
	refresh := func() {
		if i := category.Peek(); i != 0 {
			invalid.Set(false)
			results.Set(fantasyNames(i, suffix.Peek()))
			return
		}
		names, ok := people(surname.Peek(), slices.Index(lengths, length.Peek()), pattern.Peek())
		invalid.Set(!ok)
		if ok {
			results.Set(names)
		}
	}
	ui.Watch(category.Get, func(int, int) {
		refresh()
		// An invalid pattern may keep the previous people, never a different type.
		if invalid.Peek() {
			results.Set(nil)
		}
	})

	ui.Column().Style(s.NoShrink(true), s.Padding(0, 20, 18), s.Gap(16)).Children(func() {
		if apply == nil {
			categoryTabs(category)
		}
		caption := s.Of(d.Caption, s.FontSize(13), s.FixedLineHeight(18), s.SingleLine(true))
		field := s.Of(s.FontSize(13), s.Padding(0, 10), s.Height(34), s.MinWidth(0), s.Background(d.Background),
			s.Radius(8), s.BorderColor(d.Border), s.BorderWidth(1))
		ui.Row().Style(s.Gap(12), s.Align(s.End)).Children(func() {
			ui.Show(func() bool { return category.Get() == 0 }, func() {
				ui.Column().Style(s.Width(180), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Text(locales.NamingOptionalSurname).Style(caption)
					ui.TextInput(surname).Placeholder(locales.NamingSurnamePlaceholder).OnSubmit(refresh).Label(locales.NamingSurname).Style(field)
				})
				ui.Column().Style(s.Width(140), s.Gap(6)).Children(func() {
					ui.Text(locales.NamingLength).Style(caption)
					ui.SelectNamed(length, lengths, locales.NamingLengthOption).Label(locales.NamingLength).Style(field)
				})
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Gap(4)).Tooltip(locales.NamingHelp).Children(func() {
						ui.Text(locales.NamingOptionalElements).Style(caption)
						ui.Icon(d.Icon("info-circle")).Style(s.FontSize(14), s.TextColor(d.Secondary))
					})
					ui.TextInput(pattern).Placeholder(locales.NamingElementsPlaceholder).OnChange(func() { invalid.Set(false) }).OnSubmit(refresh).
						Label(locales.NamingElements).Description(locales.NamingHelp).Invalid(invalid).Style(field, s.Invalid(s.BorderColor(d.Danger)))
				})
			}, func() {
				ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
					ui.Text(locales.NamingOptionalSuffix).Style(caption)
					ui.TextInput(suffix).Placeholder(locales.NamingSuffixPlaceholder).OnSubmit(refresh).Label(locales.NamingSuffix).Style(field)
				})
			})
			ui.ButtonBase().Label(locales.NamingRefresh).Style(d.PrimaryButton, s.MinWidth(108), s.Height(34), s.Padding(0, 12), s.Gap(8)).OnClick(refresh).Children(func() {
				ui.Icon(d.Icon("refresh")).Style(s.FontSize(16))
				ui.Text(locales.NamingRefresh)
			})
		})
		ui.Show(invalid, func() { ui.Text(locales.NamingInvalidElements).Style(d.Caption, s.TextColor(d.Danger)) })
	})
	ui.Divider().Style(d.Line)
	ui.Dynamic(func() {
		names := results.Get()
		ui.ScrollView().Label(locales.NamingSuggestions).Style(s.Grow(1), s.MinHeight(0), s.Gap(14), s.Padding(18, 20), s.Background(d.Surface)).Children(func() {
			suggestions(names, open, apply)
		})
	})
}

func categoryTabs(category *ui.Signal[int]) {
	tabs := ui.SegmentedBase(category)
	tabs.Group.Label(locales.NamingCategory).Style(s.Height(36), s.Padding(3), s.Radius(10), s.Background(d.Raised)).Children(func() {
		for _, title := range categories {
			tabs.Segment().Label(title).Style(d.Colors, s.Width(0), s.Grow(1), s.Height(30), s.Radius(7), s.Justify(s.Center),
				s.FontSize(14), s.TextColor(d.Secondary), s.Hover(s.TextColor(d.Text)),
				s.Checked(s.Background(d.Background), s.TextColor(d.Text), s.FontWeight(550), s.Shadow(s.BoxShadow{Y: 1, Blur: 3, Color: d.Text.Alpha(.12)}))).
				Children(func() { ui.Text(title).Style(s.SingleLine(true)) })
		}
	})
}

func suggestions(names []candidate, open *ui.Signal[bool], apply func(string)) {
	if len(names) == 0 {
		return
	}
	personal := len(names[0].parts) > 0
	columns, height := 2, 48
	if personal {
		columns, height = 3, 56
	}
	selected := ui.NewSignal(0)
	ui.Box().Style(s.Columns(s.Repeat(columns, s.Fr(1))), s.Gap(10), s.NoShrink(true)).Children(func() {
		for i, item := range names {
			active := func() bool { return personal && selected.Get() == i }
			ui.Row().Style(d.Card, s.Height(height), s.Padding(0, 8, 0, 0), s.Gap(4), s.Radius(10), s.MinWidth(0), s.Background(d.Background),
				s.When(active, s.Background(d.Primary.Alpha(.06)), s.BorderColor(d.Primary))).Children(func() {
				nameLabel(item, active, func() { selected.Set(i) })
				d.IconButton("copy", func() string { return locales.NamingCopy(item.name) }, func() {
					ui.Current().Clipboard().SetText(item.name)
					d.NotifySuccess(ui.Current(), locales.NamingCopied())
				})
				if apply != nil {
					ui.Button(locales.NamingUse).Label(func() string { return locales.NamingUseName(item.name) }).
						Style(d.Button, s.Height(28), s.Padding(0, 8)).OnClick(func() {
						apply(item.name)
						open.Set(false)
					})
				}
			})
		}
	})
	if personal {
		ui.DynamicOn(selected.Get, func(i int) { meanings(names[i]) })
	}
}

func nameLabel(item candidate, active func() bool, selectName func()) {
	var label ui.Element
	if len(item.parts) == 0 {
		label = ui.Row()
	} else {
		label = ui.ButtonBase().Label(func() string { return locales.NamingMeaning(item.name) }).Checked(active).OnClick(selectName).
			Style(s.NoShrink(false), s.Hover(s.TextColor(d.Primary)))
	}
	label.Style(s.Grow(1), s.MinWidth(0), s.Height(s.Fill), s.Padding(0, 0, 0, 14), s.Justify(s.Start), s.Gap(4)).Children(func() {
		ui.Text(item.name).Style(s.FontSize(16), s.FontWeight(550), s.MinWidth(0), s.SingleLine(true), s.Margin(0, 4, 0, 0)).TooltipTruncated()
		for _, part := range item.parts {
			ui.Text(part.element).Style(d.Caption, s.Background(d.Text.Alpha(.055)), s.Padding(2, 4), s.Radius(5), s.NoShrink(true))
		}
	})
}

func meanings(item candidate) {
	ui.Row().Style(s.MinHeight(76), s.NoShrink(true), s.Padding(10, 16), s.Gap(16), s.Radius(10), s.Background(d.Raised)).Children(func() {
		ui.Text(item.name).Style(d.Heading, s.FontSize(16), s.Width(80), s.SingleLine(true)).TooltipTruncated()
		ui.Divider().Style(d.Line)
		ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Gap(6)).Children(func() {
			for _, part := range item.parts {
				ui.Row().Style(s.Gap(10)).Children(func() {
					ui.Text(part.char).Style(s.FontSize(14), s.FontWeight(550), s.NoShrink(true))
					ui.Text(func() string { return locales.NamingElement(part.element) }).Style(d.Caption, s.NoShrink(true))
					ui.Text(part.text).Style(s.MinWidth(0), s.FontSize(13), s.FixedLineHeight(20), s.TextColor(d.Secondary))
				})
			}
		})
	})
}
