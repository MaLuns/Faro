package editor

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
)

func TestHistoryClear(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	for _, text := range []string{"江南", "春早", "。"} {
		tt.Type(text)
		if err := session.Flush(); err != nil {
			t.Fatal(err)
		}
	}
	current := session.doc.Text()
	click(t, tt, "版本历史")
	if err := tt.Hover("预览版本 v1"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "对比版本 v1")
	click(t, tt, "清理")
	if !tt.HasText("2 个历史版本") || !tt.HasExactText("确认清理") || !tt.Focused("取消") {
		t.Fatal("expected confirmation for the two older versions", tt.Texts())
	}
	click(t, tt, "取消")
	if !tt.HasExactText("预览 v1") || !tt.HasExactText("当前正文") || !tt.HasExactText("预览版本 v2") {
		t.Fatal("cancel lost the comparison or list", tt.Texts())
	}
	if _, err := session.db.Execute(t.Context(), "CREATE TRIGGER deny_clear BEFORE DELETE ON draft_history BEGIN SELECT RAISE(ABORT, 'cannot clear'); END"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "清理")
	click(t, tt, "确认清理")
	if !tt.HasText("清理失败") || !tt.HasExactText("预览 v1") || !tt.HasExactText("当前正文") {
		t.Fatal("failed deletion lost the error or comparison", tt.Texts())
	}
	if _, err := session.db.Execute(t.Context(), "DROP TRIGGER deny_clear"); err != nil {
		t.Fatal(err)
	}
	click(t, tt, "确认清理")
	if !tt.Focused("历史版本") || !tt.HasExactText("暂无历史版本") || tt.HasExactText("清理") || tt.HasText("清理失败") || tt.HasExactText("预览 v1") {
		t.Fatal("expected the empty history panel after retry", tt.Texts())
	}
	if session.Dirty() || session.Revision() != 3 || !session.doc.Text().Equal(current) {
		t.Fatal("clearing history changed the draft")
	}
	versions, err := document.History(session.db, session.id)
	if err != nil || len(versions) != 1 || versions[0].Revision != 3 {
		t.Fatalf("expected only the current revision, got %v, %v", versions, err)
	}
	if issues := tt.Untracked(); len(issues) != 0 {
		t.Errorf("untracked reads: %v", issues)
	}
}

func TestHistoryClearWithUnsavedChanges(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(session.View, 1200, 800)
	defer tt.Close()
	defer tt.SetLocale("")
	tt.SetLocale("en")
	tt.Type("Spring")
	if err := session.Flush(); err != nil {
		t.Fatal(err)
	}
	tt.Type(" rain")
	click(t, tt, "Version History")
	click(t, tt, "Clear")
	if !tt.HasText("1 previous version") {
		t.Fatal("expected the last saved version to be listed", tt.Texts())
	}
	click(t, tt, "Clear History")
	if !tt.HasExactText("No previous versions") || !session.Dirty() || session.doc.Text().String() != "Spring rain" {
		t.Fatal("clearing history lost unsaved changes or left stale versions", tt.Texts())
	}
	saved, err := document.Load(session.db, session.id)
	if err != nil || saved.Text.String() != "Spring" {
		t.Fatalf("clearing history changed the saved draft: %v, %v", saved, err)
	}
}
