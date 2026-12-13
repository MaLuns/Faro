package editor

import (
	"fmt"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/locales"
)

// Save pending edits before restoring. Only a successful commit replaces
// the editor and its undo stack.
func (session *Session) restore(version document.Draft) error {
	if err := session.Flush(); err != nil {
		return err
	}
	draft := session.snapshot()
	draft.Text = version.Text
	draft.RestoredFrom = &version.Revision
	if err := session.write(draft); err != nil {
		return err
	}
	session.searchOpen.Set(false)
	session.doc.SetText(version.Text)
	session.doc.SetSelection(0, 0)
	return session.finish(&saveJob{version: session.doc.Version(), draft: draft}, nil)
}

type versionPreview struct {
	draft   document.Draft
	compare bool
}

func (session *Session) historyButton() {
	open := ui.NewSignal(false)
	button := design.IconButton("clock", locales.VersionHistory(), func() {
		open.Set(!open.Peek())
	}).Style(s.Width(20), s.Height(20), activeTool, design.Colors, s.Radius(4), s.Checked(s.Background(design.Raised), s.TextColor(design.Text))).Checked(open)
	ui.Watch(ui.Current().WindowActive().Get, func(active, _ bool) {
		if !active {
			open.Set(false)
		}
	})
	window := ui.Current().Size()
	ui.PopoverBase(button, open, func(panel ui.Element) {
		closePanel := func() { open.Set(false); button.Focus() }
		panel.Label(locales.EditorVersions()).Focusable().Focus()
		ui.Watch(func() bool { return panel.FocusWithin() || button.Focused() }, func(focused, wasFocused bool) {
			if wasFocused && !focused {
				open.Set(false)
			}
		})
		preview := ui.NewSignal[*versionPreview](nil)
		// Expand to the left so the row under the pointer stays in place.
		anchor := button.Bounds()
		rightInset := window.Peek().Width - anchor.X - anchor.W
		width := func() float32 {
			choice := preview.Get()
			if choice == nil {
				return 320
			}
			if choice.compare {
				return 1200
			}
			return 920
		}
		panel.Style(design.Card, s.Direction(s.Horizontal), s.Align(s.Stretch), s.Height(456), s.Width(width),
			s.MaxHeight(func() float32 { return max(0, window.Get().Height-64) }),
			s.MaxWidth(func() float32 { return max(0, window.Get().Width-rightInset-8) }),
			s.Shadow(s.BoxShadow{Y: 10, Blur: 28, Color: s.Hex("#00000022")}), s.Padding(0), s.Gap(0), s.Overflow(s.Clip))
		ui.DynamicOn(preview.Get, func(choice *versionPreview) {
			if choice != nil {
				session.showVersion(choice)
			}
		})
		ui.Column().Style(s.Width(318), s.MaxWidth(s.Fill), s.NoShrink(true)).Children(func() {
			ui.Row().Style(s.Height(40), s.Padding(0, 12)).Children(func() {
				ui.Text(locales.VersionHistory).Style(s.FontSize(13), s.FontWeight(500))
				ui.Spacer()
				design.IconButton("x", locales.EditorCloseHistory(), closePanel).Style(s.Width(24), s.Height(24))
			})
			ui.Divider().Style(design.Line)
			refresh := ui.NewSignal(0)
			ui.DynamicOn(refresh.Get, func(n int) {
				session.historyList(panel, preview, closePanel, func() { refresh.Set(n + 1) })
			})
		})
	}, ui.Placement{Side: ui.SideTop, Align: s.End, Offset: 8, EdgeMargin: 8})
}

func (session *Session) historyList(panel ui.Element, preview *ui.Signal[*versionPreview], closePanel, reload func()) {
	versions, err := document.History(session.db, session.id)
	if err != nil {
		ui.Text(locales.EditorHistoryError(err.Error())).Style(s.TextColor(design.Danger), s.Padding(12))
		return
	}
	// Only show revisions older than this editor's content. A pending save
	// may have committed before the UI receives its completion callback.
	version := ui.Untrack(session.doc.Version)
	through := session.revision
	if version == session.savedVersion.Peek() {
		through--
	} else if job := session.pending; job != nil && job.draft.Mode == document.SaveWithHistory && job.version != version {
		through++
	}
	for len(versions) > 0 && versions[0].Revision > through {
		versions = versions[1:]
	}
	if len(versions) == 0 {
		ui.Box().Style(s.Grow(1), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Text(locales.EditorNoHistory).Style(design.Caption) })
		return
	}
	warning := ui.NewSignal("")
	confirm := ui.NewSignal(false)
	ui.List(versions, func(v document.Version) int64 { return v.Revision }, func(v document.Version, _ ui.ListRow) {
		selected := func() bool {
			choice := preview.Get()
			return choice != nil && choice.draft.Revision == v.Revision
		}
		load := func() (document.Draft, bool) {
			confirm.Set(false)
			warning.Set("")
			if choice := preview.Peek(); choice != nil && choice.draft.Revision == v.Revision {
				return choice.draft, true
			}
			past, err := document.LoadVersion(session.db, session.id, v.Revision)
			if err != nil {
				warning.Set(locales.EditorHistoryError(err.Error()))
			}
			return past, err == nil
		}
		show := func(compare bool) {
			if past, ok := load(); ok {
				preview.Set(&versionPreview{draft: past, compare: compare})
			}
		}
		apply := func() {
			past, ok := load()
			if !ok {
				return
			}
			if err := session.restore(past); err != nil {
				warning.Set(locales.EditorRestoreError(err.Error()))
				return
			}
			closePanel()
		}
		versionRow(v, selected, show, apply)
	}).Label(locales.EditorHistoryList()).Style(s.Grow(1), s.MinHeight(0), s.Padding(6), s.Gap(4))
	ui.Divider().Style(design.Line)
	// Move focus off controls before removing them so the popover stays open.
	setConfirm := func(show bool) {
		panel.Focus(ui.FocusOptions{PreventScroll: true})
		warning.Set("")
		confirm.Set(show)
	}
	clearHistory := func() {
		if err := document.ClearHistory(session.db, session.id, versions[0].Revision); err != nil {
			warning.Set(locales.EditorClearHistoryError(err.Error()))
			return
		}
		panel.Focus(ui.FocusOptions{PreventScroll: true})
		preview.Set(nil)
		reload()
	}
	ui.Show(func() bool { return warning.Get() != "" }, func() {
		ui.Text(warning).Role(ui.RoleAlert).Style(design.Caption, s.TextColor(design.Danger), s.Padding(8, 12, 0))
	})
	ui.DynamicOn(confirm.Get, func(asking bool) {
		action := s.Of(s.Height(26), s.Padding(0, 8), s.FontSize(12), s.Radius(6), s.NoShrink(true))
		if !asking {
			ui.Row().Style(s.NoShrink(true), s.Padding(6, 8, 6, 12), s.Gap(8)).Children(func() {
				ui.Text(locales.EditorHistoryHint).Style(design.Caption, s.MinWidth(0), s.Grow(1))
				ui.Button(locales.EditorClearHistory).OnClick(func() { setConfirm(true) }).Style(design.Ghost, action,
					s.TextColor(design.Danger), s.Hover(s.Background(design.Danger.Alpha(.09)), s.TextColor(design.Danger)))
			})
			return
		}
		ui.Column().Style(s.NoShrink(true), s.Padding(10, 12), s.Gap(8)).Children(func() {
			ui.Text(func() string { return locales.EditorClearHistoryQuestion(len(versions)) }).Style(s.FontSize(13), s.FixedLineHeight(19))
			ui.Row().Style(s.Gap(8), s.Justify(s.End)).Children(func() {
				ui.Button(locales.EditorClearHistoryConfirm).OnClick(clearHistory).Style(design.PrimaryButton, action,
					s.Background(design.Danger), s.Hover(s.Background(design.Danger.Alpha(.9))))
				ui.Button(locales.Cancel).Style(design.Button, action).OnClick(func() { setConfirm(false) }).Focus()
			})
		})
	})
}

func versionRow(v document.Version, selected func() bool, show func(bool), apply func()) {
	name := fmt.Sprintf("v%d", v.Revision)
	hovered := ui.NewSignal(false)
	ui.Row().OnHover(hovered.Set).Style(s.Height(58), s.Radius(7), s.Hover(s.Background(design.Text.Alpha(.055))),
		s.When(selected, s.Background(design.Primary.Alpha(.1)))).Children(func() {
		item := ui.ButtonBase().Label(locales.EditorPreviewVersion(name)).Checked(selected).OnClick(func() { show(false) }).
			Style(s.Grow(1), s.MinWidth(0), s.Height(58), s.Direction(s.Vertical), s.Align(s.Stretch), s.Gap(2), s.Padding(8, 10), s.FontSize(13)).Children(func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				ui.Text(name).Style(s.FontWeight(500), s.TextColor(design.Text))
				ui.Text(v.Summary).Style(s.SingleLine(true), s.Grow(1), s.MinWidth(0), s.TextColor(design.Secondary))
			})
			ui.Text(locales.EditorVersionDate(v.ArchivedAt)).Style(s.SingleLine(true), s.FontSize(12), s.TextColor(design.Muted))
		})
		actions := ui.Row().Style(s.Gap(6), s.NoShrink(true), s.Margin(0, 8, 0, 0))
		actions.Children(func() {
			ui.Show(func() bool { return hovered.Get() || item.FocusVisible() || actions.FocusWithin() }, func() {
				action := s.Of(s.Height(26), s.Padding(0, 8), s.FontSize(12), s.Radius(6))
				ui.Button(locales.EditorCompare).Label(locales.EditorCompareVersion(name)).Style(design.Button, action).OnClick(func() {
					item.Focus(ui.FocusOptions{PreventScroll: true})
					show(true)
				})
				ui.Button(locales.EditorApply).Label(locales.EditorApplyVersion(name)).Style(design.PrimaryButton, action).OnClick(func() {
					item.Focus(ui.FocusOptions{PreventScroll: true})
					apply()
				})
			})
		})
	})
}
