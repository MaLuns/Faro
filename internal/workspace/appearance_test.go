package workspace

import (
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/editor"
)

func TestThemeCustomization(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() {
		preferences.Delete("workspace")
		preferences.Delete("themeColors")
	})
	w, tt := launch(t, ":memory:")
	tt.SetLocale("zh-Hans")
	defer tt.SetLocale("")
	tt.SetDark(false)
	click(t, tt, "设置")
	click(t, tt, "外观")

	selectPreset := func(name string) {
		t.Helper()
		click(t, tt, "主题")
		if tt.HasExactText("Codex 主题") || tt.HasExactText("Ayu") != w.mainContext.Theme().Dark ||
			findBox(t, tt, "Faro").Y >= findBox(t, tt, "ChatGPT").Y ||
			findBox(t, tt, "ChatGPT").Y >= findBox(t, tt, "Absolutely").Y {
			t.Fatalf("unexpected theme list: %q", tt.Texts())
		}
		click(t, tt, name)
	}
	edit := func(label, value string) {
		t.Helper()
		click(t, tt, label)
		click(t, tt, "十六进制")
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(value)
		tt.Key(0, ui.KeyEscape)
		tt.Advance(time.Millisecond * 250)
	}
	check := func(name, accent, bg, fg string) {
		t.Helper()
		theme := w.mainContext.Theme()
		if !tt.HasExactText(name) || theme.Accent != s.Hex(accent) || theme.Background != s.Hex(bg) || theme.Text != s.Hex(fg) {
			t.Fatalf("expected %s, got %v %v %v", name, theme.Accent, theme.Background, theme.Text)
		}
	}

	check("Faro", "#BD373B", "#FBFAF7", "#292729")
	selectPreset("Catppuccin")
	edit("强调色", "#7943A8")
	check("Catppuccin", "#7943A8", "#EFF1F5", "#4C4F69")
	tt.SetDark(true)
	check("Faro", "#FF8983", "#1B1B1E", "#E9E6E1")
	selectPreset("Absolutely")
	check("Absolutely", "#CC7D5E", "#2D2D2B", "#F9F9F7")
	edit("背景", "#191A24")
	edit("前景", "#F2FAFF")
	click(t, tt, "高级")
	tt.Advance(time.Second)
	click(t, tt, "对比度")
	tt.Key(0, ui.KeyEnd)
	tt.Advance(time.Second)

	p := readConfig()
	saved := readThemeColors().Peek()
	if p.ColorMode != "system" || saved[p.DarkTheme].Contrast != 100 || saved[p.LightTheme].Accent != "#7943A8" {
		t.Fatalf("expected independent light and dark settings, got %s %v", p.ColorMode, saved)
	}
	tt.SetDark(false)
	check("Catppuccin", "#7943A8", "#EFF1F5", "#4C4F69")
	tt.SetDark(true)
	check("Absolutely", "#CC7D5E", "#191A24", "#F2FAFF")
	tt.Scroll(findBox(t, tt, "对比度").Center(), 0, -1000)
	tt.Advance(time.Second)
	selectPreset("Dracula")
	check("Dracula", "#FF79C6", "#282A36", "#F8F8F2")
	selectPreset("Absolutely")
	check("Absolutely", "#CC7D5E", "#191A24", "#F2FAFF")
	click(t, tt, "重置背景")
	check("Absolutely", "#CC7D5E", "#2D2D2B", "#F2FAFF")
	click(t, tt, "恢复预设配色")
	check("Absolutely", "#CC7D5E", "#2D2D2B", "#F9F9F7")
	if colors := readThemeColors().Peek(); len(colors) != 1 || colors[p.LightTheme] != saved[p.LightTheme] {
		t.Fatalf("reset should only clear the current preset: %v", colors)
	}
	selectPreset("ChatGPT")
	check("ChatGPT", "#339CFF", "#181818", "#FFFFFF")
	click(t, tt, "主题")
	tt.Scroll(findBox(t, tt, "GitHub").Center(), 0, 1800)
	tt.Advance(time.Second)
	click(t, tt, "Xcode")
	check("Xcode", "#5482FF", "#1F1F24", "#FFFFFF")
	// The menu should reopen near the current preset without another scroll.
	click(t, tt, "主题")
	click(t, tt, "VS Code Plus")
	check("VS Code Plus", "#007ACC", "#1E1E1E", "#D4D4D4")
	if len(tt.Untracked())+len(tt.OwnedWrites()) > 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}

func TestThemeKeyboardPreview(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace") })
	w, tt := launch(t, ":memory:")
	tt.SetDark(false)
	click(t, tt, "设置")
	click(t, tt, "外观")
	outside := findBox(t, tt, "视觉风格").Center()
	check := func(background, saved string, open bool) {
		t.Helper()
		tt.Advance(250 * time.Millisecond)
		if got := w.mainContext.Theme().Background; got != s.Hex(background) {
			t.Fatalf("background = %v, want %s", got, background)
		}
		if got := d.Appearance.Theme(readConfig().LightTheme).Name; got != saved {
			t.Fatalf("saved theme = %s, want %s", got, saved)
		}
		if !tt.HasExactText("视觉风格") || tt.HasExactText("Absolutely") != open {
			t.Fatalf("expected Appearance with menu open=%t: %q", open, tt.Texts())
		}
	}

	click(t, tt, "主题")
	tt.Key(0, ui.KeyDown)
	check("#FFFFFF", "Faro", true)
	tt.Key(0, ui.KeyEscape)
	check("#FBFAF7", "Faro", false)

	click(t, tt, "主题")
	for range 3 {
		tt.Key(0, ui.KeyDown)
	}
	check("#EFF1F5", "Faro", true)
	tt.Key(0, ui.KeyEnter)
	check("#EFF1F5", "Catppuccin", false)

	click(t, tt, "主题")
	tt.Key(0, ui.KeyUp)
	check("#F9F9F7", "Catppuccin", true)
	tt.ClickAt(outside)
	check("#EFF1F5", "Catppuccin", false)

	// Scrolling with the keyboard must not refocus a row under the mouse.
	tt.SetDark(true)
	click(t, tt, "主题")
	if err := tt.Hover("Ayu"); err != nil {
		t.Fatal(err)
	}
	for range 7 {
		tt.Key(0, ui.KeyDown)
		tt.Advance(100 * time.Millisecond)
	}
	check("#111827", "Catppuccin", true)
	if !tt.Focused("Lobster") || readConfig().DarkTheme != d.Appearance.DefaultDark {
		t.Fatal("scrolling lost focus or saved a preview")
	}
	tt.SetDark(false)
	check("#EFF1F5", "Catppuccin", false)
	tt.SetDark(true)
	check("#1B1B1E", "Catppuccin", false)
}

func TestReadThemeColors(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("themeColors") })
	valid := d.Appearance.Mode(false).ThemeColors
	bad := valid
	bad.Ink = "#xyz"
	if err := preferences.Set("themeColors", map[int]d.ThemeColors{0: valid, 1: bad, -1: valid}); err != nil {
		t.Fatal(err)
	}
	if got := readThemeColors().Peek(); len(got) != 1 || got[0] != valid {
		t.Fatal(got)
	}
}

func TestColorPreviewAndSaveOnClose(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("themeColors") })
	w, tt := launch(t, ":memory:")
	var editor *ui.Context
	window := ui.NewTester(func() {
		editor = ui.Current()
		w.bindAppearance()
	}, 600, 400)
	defer window.Close()
	click(t, tt, "设置")
	click(t, tt, "外观")
	click(t, tt, "强调色")
	if err := tt.Click("紫色"); err != nil {
		t.Fatal(err)
	}
	window.Frame()
	if editor.Theme().Accent != s.Hex("#A855F7") || editor.Theme().Accent != w.mainContext.Theme().Accent {
		t.Fatal("open windows did not preview the selected color")
	}
	if len(readThemeColors().Peek()) != 0 {
		t.Fatal("a picker update immediately wrote preferences")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Key(0, ui.KeyEscape)
	if w.showSettings.Peek() || readThemeColors().Peek()[w.prefs.Peek().LightTheme].Accent != "#A855F7" {
		t.Fatal("closing settings lost the last edit")
	}
}

func TestAdvancedFonts(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() {
		preferences.Delete("workspace")
		preferences.Delete("editor")
	})
	w, tt := launch(t, ":memory:")
	var other *ui.Context
	var weight s.Weight
	window := ui.NewTester(func() {
		other = ui.Current()
		w.bindAppearance()
		ui.Effect(func() { weight = w.interfaceWeight() })
	}, 600, 400)
	defer window.Close()
	defaultFont := other.Theme().Font
	if weight != 430 {
		t.Fatal("unexpected default interface weight", weight)
	}
	var family string
	for _, f := range ui.FontFamilies() {
		if f.Name != defaultFont {
			family = f.Name
			break
		}
	}
	if family == "" {
		t.Skip("requires an installed alternative font")
	}

	click(t, tt, "设置")
	click(t, tt, "外观")
	click(t, tt, "高级")
	tt.Advance(time.Second)
	if tt.HasExactText("代码字体") {
		t.Fatal("unexpected code font setting")
	}
	if tt.HasExactText("半透明侧栏") {
		t.Fatal("unexpected sidebar transparency setting")
	}
	checkFont := func(label, want string) {
		t.Helper()
		if field, ok := tt.AccessByRole(ui.RoleComboBox, label); !ok || field.Value != want {
			t.Fatalf("%s got %q, want %q", label, field.Value, want)
		}
	}
	choose := func(label, name string) {
		t.Helper()
		click(t, tt, label)
		tt.Type(name)
		tt.Key(0, ui.KeyEnter)
		tt.Advance(250 * time.Millisecond)
		checkFont(label, name)
	}
	choose("界面字体", family)
	click(t, tt, "界面字重")
	click(t, tt, "细体")
	window.Frame()
	if readConfig().UIWeight != "light" || weight != s.Light {
		t.Fatal("light weight did not reach the other window")
	}
	click(t, tt, "界面字重")
	click(t, tt, "半粗")
	choose("正文字体", family)
	window.Frame()
	p := readConfig()
	if p.UIFont != family || p.UIWeight != "semibold" || other.Theme().Font != family || weight != s.Semibold {
		t.Fatal("interface typography not saved and applied to another window")
	}
	tt.SetDark(true)
	if w.mainContext.Theme().Font != family {
		t.Fatal("switching color mode changed the interface font")
	}
	if err := editor.SetBodyFont(""); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	checkFont("正文字体", "默认字体")
	click(t, tt, "重置界面字体")
	window.Frame()
	if other.Theme().Font != defaultFont || readConfig().UIFont != "" {
		t.Fatal("interface font did not reset")
	}
	if len(tt.Untracked())+len(tt.OwnedWrites()) != 0 {
		t.Fatal(tt.Untracked(), tt.OwnedWrites())
	}
}
