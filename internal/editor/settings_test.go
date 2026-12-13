package editor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/document"
)

func TestChapterThresholdRange(t *testing.T) {
	preferencesDir(t)
	o := defaults()
	o.Formatting.Threshold = 32_000
	if err := preferences.Set("editor", o); err != nil {
		t.Fatal(err)
	}
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 950, 840)
	defer tt.Close()
	click(t, tt, "编辑器自定义")
	click(t, tt, "排版与输入辅助")
	slider, ok := tt.AccessByRole(ui.RoleSlider, "自动分章字数")
	if !ok || slider.Min != 0 || slider.Max != 20_000 || slider.Now != 20_000 || slider.Step != 1000 {
		t.Fatalf("unexpected chapter threshold: %+v", slider)
	}
	click(t, tt, "重置自动分章字数")
	if got := readSettings().Formatting.Threshold; got != 0 {
		t.Fatalf("reset should disable automatic chapters, got %v", got)
	}
}

func TestBodyFontFollowsEditorSettings(t *testing.T) {
	preferencesDir(t)
	session := openSession(t)
	tt := ui.NewTester(func() { editorView(session) }, 780, 740)
	defer tt.Close()
	other, window := setup(t, func(document.Draft) error { return nil })
	var body string
	settingsView := ui.NewTester(func() {
		ui.Effect(func() { body = BodyFont() })
	}, 200, 100)
	defer settingsView.Close()
	if body != "" {
		t.Fatal("expected default body font")
	}

	click(t, tt, "编辑器自定义")
	click(t, tt, "正文加粗")
	want := readSettings()
	want.Font = "Georgia"
	if err := SetBodyFont(want.Font); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	window.Frame()
	settingsView.Frame()
	if body != want.Font || readSettings() != want || session.options.Peek() != want || other.options.Peek() != want {
		t.Fatal("font changes did not reach all windows or changed other preferences")
	}
	field, ok := tt.AccessByRole(ui.RoleComboBox, "正文字体")
	if !ok || field.Value != want.Font {
		t.Fatal("font field did not update", field.Value)
	}
	tt.ClickAt(field.Bounds.Center())
	click(t, tt, "默认字体")
	settingsView.Frame()
	window.Frame()
	if body != "" || other.options.Peek().Font != "" || readSettings().Font != "" {
		t.Fatal("changing body font in the editor did not sync", body)
	}
}

func TestBodyFontRejectsFailedSave(t *testing.T) {
	preferencesDir(t)
	before := readSettings()
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "preferences.json")
	if err := os.Mkdir(path, 0700); err != nil {
		t.Fatal(err)
	}
	defer os.Remove(path)
	if err := SetBodyFont("Georgia"); err == nil || readSettings() != before {
		t.Fatal("a failed write left the rejected font in the preferences cache")
	}
}
