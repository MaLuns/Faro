package workspace

import (
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
)

func TestLanguageSettings(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace") })
	w, tt := launch(t, ":memory:")
	defer tt.SetLocale("")
	if langs := mygo.App.Languages(); !slices.Equal(langs, []string{"zh-Hans", "en"}) {
		t.Fatalf("unexpected app languages %v", langs)
	}
	tt.SetLocale("zh-Hans")
	click(t, tt, "设置")
	click(t, tt, "界面语言")
	if !tt.HasExactText("简体中文") || !tt.HasExactText("English") {
		t.Fatalf("language menu: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.SetLocale("en")
	tt.Advance(250 * time.Millisecond)
	for _, label := range []string{"Settings", "General", "Interface Language", "English", "Editor Window", "New Window", "App Lock"} {
		if !tt.HasExactText(label) {
			t.Fatalf("missing %q after switching to English: %q", label, tt.Texts())
		}
	}
	click(t, tt, "Editor Window")
	click(t, tt, "Current Window")
	if w.prefs.Peek().NewWindow {
		t.Fatal("English mode selector did not update the setting")
	}
	click(t, tt, "Appearance")
	for _, label := range []string{"Color Mode", "Theme", "Faro", "Accent", "Background", "Foreground", "Reset Colors"} {
		findBox(t, tt, label)
	}
	click(t, tt, "Advanced")
	tt.Advance(time.Second)
	for _, label := range []string{"Interface Font", "Interface Font Weight", "Body Font", "Contrast"} {
		findBox(t, tt, label)
	}
	click(t, tt, "Shortcuts")
	if err := tt.Focus("Search shortcuts"); err != nil {
		t.Fatal(err)
	}
	tt.Type("replace")
	if !tt.HasExactText("Find and Replace") || tt.HasExactText("Global Shortcuts") {
		t.Fatalf("English command search: %q", tt.Texts())
	}
	click(t, tt, "General")
	tt.SetLocale("zh-Hans")
	tt.Advance(250 * time.Millisecond)
	if !tt.HasExactText("当前窗体打开") || !tt.HasExactText("简体中文") || tt.HasExactText("General") {
		t.Fatalf("inconsistent settings after switching back: %q", tt.Texts())
	}
	click(t, tt, "关闭设置")
	findBox(t, tt, "写作概览")
}

func TestLanguageChangeWhileWriting(t *testing.T) {
	w, tt := outlineBook(t)
	defer tt.SetLocale("")
	m := w.current.Peek()
	tab := m.current.Peek()
	tt.Type("正文 stays here")
	tt.SetLocale("en")
	if w.current.Peek() != m || m.current.Peek() != tab || !tab.session.Dirty() || tab.session.Document().Text().String() != "正文 stays here" {
		t.Fatal("changing the interface language interrupted the writing session")
	}
	for _, label := range []string{"Chapters", "Notes", "Characters", "Bookmarks", "Close 第1章", "Editor Settings", "Version History"} {
		findBox(t, tt, label)
	}
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	n := findNode(m.nodes.Peek(), tab.nodeID)
	versions, err := document.History(w.db, n.DraftID)
	if err != nil || len(versions) != 1 || versions[0].Summary() != "Draft · 4 words" {
		t.Fatalf("English history: %v, %v", versions, err)
	}
	tt.SetLocale("zh-Hans")
	findBox(t, tt, "关闭第1章")
	if got := versions[0].Summary(); got != "正文 · 4 字" {
		t.Fatalf("history did not follow the interface language: %q", got)
	}
}
