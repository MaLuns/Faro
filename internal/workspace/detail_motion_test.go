package workspace

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func TestDetailTitleRefreshKeepsOpenForms(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	defer tt.SetLocale("")
	b, err := library.CreateBook(w.db, library.NewBook("远山"))
	if err != nil {
		t.Fatal(err)
	}
	click(t, tt, "作品")
	click(t, tt, b.Title)
	tt.SetLocale("en")
	if !tt.HasExactText("Book Details · 远山") {
		t.Fatal(tt.Texts())
	}
	tt.SetLocale("zh-Hans")
	rename := func(title, field string) {
		t.Helper()
		b.Title = title
		if err := library.UpdateBook(w.db, b); err != nil {
			t.Fatal(err)
		}
		w.refresh()
		tt.Frame()
		if !tt.HasExactText(locales.BookDetailsTitle(title)) || !tt.HasExactText(title) || !tt.Focused(field) {
			t.Fatalf("book title or active form lost on refresh: %q", tt.Texts())
		}
	}
	click(t, tt, "角色库")
	click(t, tt, "新建角色")
	tt.Type("青禾")
	rename("远山来信", "角色姓名")
	click(t, tt, "保存")
	if !tt.HasExactText("角色 青禾") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "时间线")
	click(t, tt, "新增事件")
	tt.Type("启程")
	rename("远山回响", "事件标题")
	tt.Key(ui.Cmd, ui.KeyEnter)
	if !tt.HasExactText("编辑事件：启程") {
		t.Fatal(tt.Texts())
	}
}

func TestDetailMissingBookKeepsBackButton(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	b, err := library.CreateBook(w.db, library.NewBook("北海"))
	if err != nil {
		t.Fatal(err)
	}
	click(t, tt, "作品")
	click(t, tt, b.Title)
	if err := library.Trash(w.db, b.ID, true); err != nil {
		t.Fatal(err)
	}
	w.refresh()
	tt.Frame()
	if strings.Count(strings.Join(tt.Texts(), "\n"), locales.LibraryMissingBook()) != 1 || tt.HasExactText("作品资料") {
		t.Fatalf("expected one error in place of book details: %q", tt.Texts())
	}
	click(t, tt, "返回")
	if w.detail.Peek() != 0 || !tt.HasExactText("新建作品") {
		t.Fatal(tt.Texts())
	}
}

func TestDetailFrostsAndDisablesShelf(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	b, err := library.CreateBook(w.db, library.NewBook("海上来信"))
	if err != nil {
		t.Fatal(err)
	}
	click(t, tt, "作品")
	add := findBox(t, tt, "新建作品")
	click(t, tt, b.Title)
	if _, ok := tt.AccessByRole(ui.RoleButton, "新建作品"); ok {
		t.Fatal("screen reader can reach the covered shelf")
	}
	// The shelf's accent button should tint the glass just beyond its
	// edge. Neither a plain translucent layer nor a solid fill does that.
	tint := func() bool {
		frame := tt.Image()
		x, y := int(add.X), int(add.Center().Y)
		return frame.RGBAAt(x-8, y) != frame.RGBAAt(x-100, y)
	}
	if !tint() {
		t.Fatal("missing shelf blur")
	}
	tt.SetPreferences(ui.Preferences{ReduceTransparency: true})
	if tint() {
		t.Fatal("shelf visible with reduced transparency")
	}
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	if !tint() {
		t.Fatal("glass not restored with reduced motion")
	}
	tt.ClickAt(add.Center())
	tt.Key(ui.Cmd, ui.KeyN)
	if tt.HasExactText("创建并打开") || w.detail.Peek() != b.ID {
		t.Fatal("covered shelf accepted input")
	}
	click(t, tt, "返回")
	tt.Key(ui.Cmd, ui.KeyN)
	if !tt.HasExactText("创建并打开") {
		t.Fatal("shelf shortcut was not restored")
	}
}

func TestDetailRouteMotion(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launchEmbedded(t, ":memory:")
	book, err := library.CreateBook(w.db, library.NewBook("春溪"))
	if err != nil {
		t.Fatal(err)
	}
	click(t, tt, "作品")
	press := func(name string) {
		t.Helper()
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
	}
	title := "作品详情 · " + book.Title
	titleY := func() float32 { return findBox(t, tt, title).Y }
	press(book.Title)
	// Check the actual glyphs on entry and exit, including the outgoing
	// snapshot that has already left the accessibility tree.
	startX := int(findBox(t, tt, title).X)
	paintedTitle := func() int {
		t.Helper()
		frame := tt.Image()
		for y := 0; y < 60; y++ {
			for x := startX; x < startX+150; x++ {
				// Look for a glyph edge locally. The blurred sidebar and
				// canvas can have different colours on the same row.
				delta := int(frame.RGBAAt(x, y).R) - int(frame.RGBAAt(x+1, y).R)
				if delta < -10 || delta > 10 {
					return y
				}
			}
		}
		return -1
	}
	rise := func() {
		t.Helper()
		start := titleY()
		// Around 100 ms in, there should still be visible travel left.
		tt.Advance(80 * time.Millisecond)
		mid, midInk := titleY(), paintedTitle()
		tt.Advance(180 * time.Millisecond)
		end, endInk := titleY(), paintedTitle()
		if endInk < 0 || midInk < endInk+4 {
			t.Fatalf("expected a rising title, painted at %d then %d", midInk, endInk)
		}
		if !(start > mid && mid-end >= 5 && start-end <= 22) {
			t.Fatalf("detail did not rise into place: %g -> %g -> %g", start, mid, end)
		}
	}
	rise()
	rest, restInk := titleY(), paintedTitle()
	fall := func() {
		t.Helper()
		tt.Advance(95 * time.Millisecond)
		if y := paintedTitle(); y <= restInk+3 || y >= restInk+28 {
			t.Fatalf("expected one descending title, top at %d instead of below %d", y, restInk)
		}
	}
	press("返回")
	fall()
	tt.Advance(125 * time.Millisecond)
	click(t, tt, book.Title)
	press("继续写作")
	tt.Type("第一句话。")
	tt.Advance(250 * time.Millisecond)
	session := w.current.Peek().current.Peek().session
	press("返回")
	draft, err := document.Load(w.db, session.ID())
	if err != nil || draft.Text.String() != "第一句话。" || session.Dirty() {
		t.Fatalf("writer lost immediate input or postponed saving: %q, %v", draft.Text.String(), err)
	}
	fall()
	tt.Advance(105 * time.Millisecond)
	rise()
	tt.Key(0, ui.KeyEscape)
	fall()
	tt.Advance(125 * time.Millisecond)
	tt.SetReduceMotion(true)
	press(book.Title)
	if titleY() != rest {
		t.Fatal("detail moved with reduced motion")
	}
	press("返回")
	press(book.Title)
	if titleY() != rest {
		t.Fatal("shelf remained blocked after closing with reduced motion")
	}

	tt.SetReduceMotion(false)
	tt.Frame()
	press("返回")
	fall()
	w.lockEnabled.Set(true)
	w.lock()
	tt.Frame()
	if !tt.HasExactText("输入密码解锁") || tt.HasText(book.Title) || tt.HasText("作品列表") {
		t.Fatalf("lock left the active route visible: %q", tt.Texts())
	}
	// The lock's textured background is static where the title was.
	locked := tt.Image()
	tt.Advance(250 * time.Millisecond)
	after := tt.Image()
	for y := 0; y < 60; y++ {
		a, b := locked.PixOffset(startX, y), locked.PixOffset(startX+150, y)
		if !bytes.Equal(locked.Pix[a:b], after.Pix[a:b]) {
			t.Fatal("the title kept moving after lock")
		}
	}
	if issues := append(tt.Untracked(), tt.OwnedWrites()...); len(issues) > 0 {
		t.Fatal(issues)
	}
}
