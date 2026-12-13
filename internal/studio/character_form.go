package studio

import (
	"os"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/filedialog"
	"github.com/MaLuns/faro/internal/naming"
	"github.com/MaLuns/faro/locales"
)

func (b book) characterForm(panel ui.Element, p person, sidebar bool, close func(), saved func(int64)) {
	d.Modal(panel)
	title := locales.StudioNewCharacter
	if p.id != 0 {
		title = locales.StudioEditCharacter
	}
	name, role, bio, image := ui.NewSignal(p.name), ui.NewSignal(p.role), ui.NewSignal(p.bio), ui.NewSignal(p.avatar)
	status := ui.NewSignal("")
	label := s.Of(s.FontSize(13), s.FixedLineHeight(18), s.FontWeight(500), s.TextColor(d.Text))
	description := locales.StudioBio
	if sidebar {
		description = locales.StudioDescription
	}
	form(panel.Style(s.MinWidth(0)), title(), close, func() {
		ui.Row().Style(s.Gap(20)).Children(func() {
			if !sidebar {
				avatarPicker(name, image, status)
			}
			ui.Column().Style(s.Grow(1), s.MinWidth(0), s.Width(0), s.Gap(14)).Children(func() {
				field(locales.StudioName(), label, func() { characterNameField(name, !sidebar) })
				field(locales.StudioRole(), label, func() {
					ui.TextInput(role).Placeholder(locales.StudioRoleHint).Label(locales.StudioRole).Style(characterInput)
				})
			})
		})
		field(description(), label, func() {
			ui.TextArea(bio).Placeholder(locales.StudioBioHint).Label(locales.StudioBio).Style(characterInput, s.Height(112))
		})
	})
	dialogActions(status, locales.Save(), close, func() error {
		p.name, p.role, p.bio, p.avatar = name.Peek(), role.Peek(), bio.Peek(), image.Peek()
		return b.savePerson(&p)
	}, func() { saved(p.id) }, func() bool { return strings.TrimSpace(name.Get()) == "" })
}

var characterInput = s.Of(inputStyle, s.Height(38), s.Padding(8, 11), s.FontSize(14), s.FixedLineHeight(20),
	s.Background(s.LightDark(d.Background, d.Raised)), s.PlaceholderColor(d.Muted),
	s.FocusWithin(s.BorderColor(d.Primary), s.Shadow(s.BoxShadow{Spread: 2, Color: d.Primary.Alpha(.12)})))

func characterNameField(name *ui.Signal[string], offerNames bool) {
	ui.Row().Style(characterInput, s.Padding(0, 4, 0, 11)).Children(func() {
		input := ui.TextInputBase(name).Placeholder(locales.StudioCharacterNameHint)
		input.Label(locales.StudioCharacterName).Style(s.Grow(1), s.Width(0), s.MinWidth(0), s.Height(36), s.MarginRight(7), s.PlaceholderColor(d.Muted))
		input.Focus()
		if !offerNames {
			return
		}
		gen := ui.NewSignal(false)
		naming.View(gen, name.Set)
		ui.Box().Style(s.Width(1), s.Height(16), d.Line, s.MarginRight(4))
		ui.ButtonBase().Label(locales.NameGenerator).KeepFocus().OnClick(func() { gen.Set(true) }).
			Style(d.Ghost, s.Radius(5), s.Height(28), s.Padding(0, 7), s.Gap(5), s.FontSize(12), s.FontWeight(500),
				s.Hover(s.Background(d.Primary.Alpha(.08)), s.TextColor(d.Primary))).Children(func() {
			ui.Icon(d.Icon("dice")).Style(s.FontSize(16))
			ui.Text(locales.NameGenerator)
		})
	})
}

func avatarPicker(name, image, status *ui.Signal[string]) {
	choose := func() {
		filedialog.Open(locales.StudioChooseCharacterAvatar(), locales.Images(), []string{"png", "jpg", "jpeg", "gif"}, func(file string, err error) {
			if err != nil {
				status.Set(err.Error())
				return
			}
			data, err := os.ReadFile(file)
			if err != nil {
				status.Set(err.Error())
				return
			}
			if _, err := ui.DecodeBitmapScaled(data, 128); err != nil {
				status.Set(locales.StudioAvatarError())
				return
			}
			image.Set(string(data))
			status.Set("")
		})
	}
	const size = 84
	ui.Box().Style(s.Width(104), s.NoShrink(true)).Children(func() {
		ui.ButtonBase().Label(locales.StudioChooseAvatar).Group().OnClick(choose).
			Style(s.Direction(s.Vertical), s.Gap(9), s.Radius(10), s.TextColor(d.Secondary), d.Colors, s.Hover(s.TextColor(d.Primary))).Children(func() {
			ui.DynamicOn(image.Get, func(data string) {
				if data != "" {
					avatar(person{avatar: data}, size, true)
					return
				}
				ui.Box().Style(s.Width(size), s.Height(size), s.Radius(size/2), s.Align(s.Center), s.Justify(s.Center),
					d.Colors, s.TextColor(d.Primary), s.Background(d.Primary.Alpha(.1)), s.GroupHover(s.Background(d.Primary.Alpha(.16)))).Children(func() {
					ui.DynamicOn(func() string { return characterInitial(name.Get()) }, func(initial string) {
						if initial == "" {
							ui.Icon(d.Icon("user")).Style(s.FontSize(36))
						} else {
							ui.Text(initial).Style(s.FontSize(30), s.FontWeight(550))
						}
					})
				})
			})
			ui.Row().Style(s.Gap(5), s.FontSize(12), s.FontWeight(500)).Children(func() {
				ui.Icon(d.Icon("photo")).Style(s.FontSize(15))
				ui.Text(locales.StudioChooseAvatar)
			})
		})
		ui.Show(func() bool { return image.Get() != "" }, func() {
			d.IconButton("x", locales.Remove, func() { image.Set("") }).Style(s.Position(s.Absolute), s.Top(0), s.Right(8),
				s.Width(24), s.Height(24), s.Radius(12), s.Background(d.Background), s.BorderWidth(1), s.BorderColor(d.Border), s.Hover(s.TextColor(d.Danger)))
		})
	})
}
