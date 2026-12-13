package studio

import (
	"fmt"
	"math"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/chart"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

func relationOptions() []string {
	return []string{
		locales.StudioPartners(), locales.StudioFriends(), locales.StudioRelatives(), locales.StudioLovers(), locales.StudioSpouses(),
		locales.StudioMentor(), locales.StudioClassmates(), locales.StudioColleagues(), locales.StudioAllies(), locales.StudioRivals(),
	}
}

func (g *characterGraph) labels(edges *graphEdges) {
	for _, p := range g.people {
		links := edges.links[p.id]
		if len(links) == 0 {
			continue
		}
		chart.Anchor(0, 1, s.Center, s.Center, func() {
			ui.Column().Style(s.Gap(2)).Children(func() {
				for _, r := range links {
					button := ui.Button(r.label).Label(locales.StudioEditRelationLabel(r.label)).Style(d.Ghost, compact,
						s.FontWeight(500), s.TextColor(d.Primary), s.Background(d.Surface), s.Radius(6), s.Padding(3, 6), s.MaxWidth(128),
						s.Hover(s.Background(d.Primary.Alpha(.12)), s.TextColor(d.Primary))).Tooltip(r.description)
					button.DragFrom(func() any {
						at := project(g.transform.Peek(), g.lines.Peek().links[p.id].start)
						at.X, at.Y = g.canvas.LocalToWindow(at.X, at.Y)
						return linkFrom{source: edges.focus, origin: at, link: r}
					}).OnClick(func() {
						g.connecting.Set(0)
						g.draft.Set(&r)
					}).PopoverMenu(func(m *ui.Menu) {
						d.Menu(m)
						m.Item(locales.StudioEditRelation()).OnClick(func() { g.cancel(); g.edit.Set(&r) })
						m.Separator()
						m.Item(locales.StudioDeleteRelation()).Danger().OnClick(func() { g.cancel(); g.remove.Set(&r) })
					})
				}
			})
		}).Style(ui.LivePose(func() s.Transform {
			mid := g.lines.Get().links[p.id].label
			return s.Transform{X: mid.X, Y: mid.Y}
		}))
	}
}

func (g *characterGraph) save(r relationship) error {
	if err := g.saveRelationship(r); err != nil {
		return err
	}
	// Show the new edge even if neither end was the selected character.
	if id := g.edges.Peek().focus; id != r.source && id != r.target {
		for i, p := range g.people {
			if p.id == r.source {
				g.selectPerson(i)
				break
			}
		}
	}
	return nil
}

func (g *characterGraph) inlineEditor(r *relationship) {
	if r == nil {
		return
	}
	label := ui.NewSignal(r.label)
	updated := func() relationship {
		result := *r
		result.label = strings.TrimSpace(label.Peek())
		return result
	}
	save := func() {
		v := updated()
		if v.label == "" {
			return
		}
		if err := g.save(v); err != nil {
			d.Error(ui.Current(), err.Error())
			return
		}
		g.cancel()
		g.refresh()
	}
	width := func() float32 { return min(364, g.size.Get().Width) }
	ui.Row().Label(locales.StudioSetRelation()).Style(d.Card, s.Position(s.Absolute), s.Left(0), s.Top(0),
		s.Width(width), s.Gap(6), s.Padding(6), s.Shadow(s.BoxShadow{Y: 2, Blur: 12, Color: d.Text.Alpha(.12)}),
		ui.LivePose(func() s.Transform {
			sz := g.size.Get()
			t := g.transform.Get()
			at := project(t, g.lines.Get().draft.label)
			x := max(0, min(sz.Width-width(), at.X-width()/2))
			// A horizontal link may have room for a name but not the
			// whole editor. Keep both avatars available to drag.
			a, b := project(t, g.shown[r.source].Get()), project(t, g.shown[r.target].Get())
			clearance := 62*t.Scale + 26
			if abs32(a.Y-b.Y) < 100*t.Scale && abs32(a.X-b.X) < width()+110*t.Scale &&
				(abs32(at.Y-a.Y) < clearance || abs32(at.Y-b.Y) < clearance) {
				at.Y = min(a.Y, b.Y) - clearance
				if at.Y < 21 {
					at.Y = max(a.Y, b.Y) + clearance
				}
			}
			return s.Transform{X: x, Y: max(0, min(sz.Height-42, at.Y-21))}
		})).Children(func() {
		input := ui.Autocomplete(label, relationOptions).Placeholder(locales.StudioRelationHint()).OnSubmit(save)
		input.SetTextSelection(0, math.MaxInt).Label(locales.StudioRelationName()).Style(choiceStyle, s.Grow(1), s.MinWidth(0))
		input.Focus()
		iconButton("adjustments-horizontal", locales.StudioRelationDetails(), 28, func() {
			v := updated()
			g.cancel()
			g.edit.Set(&v)
		})
		ui.Button(locales.Cancel()).Style(d.Ghost, small, s.Height(28), s.Padding(0, 10)).OnClick(g.cancel)
		ui.Button(locales.Save()).Style(d.PrimaryButton, small, s.Height(28), s.Padding(0, 10)).OnClick(save).Disabled(func() bool { return strings.TrimSpace(label.Get()) == "" })
	})
}

func (g *characterGraph) dialogs() {
	ui.DialogFor(g.edit, func(r *relationship, panel ui.Element) {
		d.Modal(panel)
		choices := []string{}
		names := map[int64]string{}
		ids := map[string]int64{}
		for _, p := range g.people {
			name := p.name
			if ids[name] != 0 {
				name = fmt.Sprintf("%s · %d", name, p.id)
			}
			names[p.id] = name
			ids[name] = p.id
			choices = append(choices, name)
		}
		from, to := ui.NewSignal(names[r.source]), ui.NewSignal(names[r.target])
		label, desc := ui.NewSignal(r.label), ui.NewSignal(r.description)
		close := func() { g.edit.Set(nil) }
		itemLabel := s.Of(heading, s.FontWeight(445))
		form(panel, locales.StudioEditCharacterRelation(), close, func() {
			field(locales.StudioRelationSource(), itemLabel, func() {
				ui.Select(from, choices).Label(locales.StudioRelationSource()).Style(choiceStyle, s.Height(32), s.Width(s.Fill))
			})
			field(locales.StudioRelation(), itemLabel, func() {
				ui.TextInput(label).Placeholder(locales.StudioRelationExample()).Label(locales.StudioRelationName()).Style(inputStyle, s.Height(39.4))
			})
			field(locales.StudioRelationTarget(), itemLabel, func() {
				ui.Select(to, choices).Label(locales.StudioRelationTarget()).Style(choiceStyle, s.Height(32), s.Width(s.Fill))
			})
			field(locales.StudioDescription(), itemLabel, func() { ui.TextArea(desc).Label(locales.StudioRelationDescription()).Style(inputStyle, s.Height(96)) })
		})
		dialogActions(ui.NewSignal(""), locales.Save(), close, func() error {
			return g.save(relationship{r.id, ids[from.Peek()], ids[to.Peek()], label.Peek(), desc.Peek()})
		}, g.refresh, func() bool { return strings.TrimSpace(label.Get()) == "" })
	})
	ui.DialogFor(g.remove, func(r *relationship, panel ui.Element) {
		d.Modal(panel)
		confirmDelete(panel, locales.StudioDeleteCharacterRelation(), locales.StudioDeleteRelationQuestion(r.label), locales.Delete(), func() { g.remove.Set(nil) }, func() error {
			return change(g.db, "DELETE FROM relationships WHERE id=? AND book_id=?", r.id, g.id)
		}, g.refresh)
	})
}
