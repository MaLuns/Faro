package workspace

import (
	"errors"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/editor"
	"github.com/MaLuns/faro/locales"
)

func TestShortcutSettings(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace"); mygo.App.SetPath(mygo.PathUserData, "") })
	w, tt := launch(t, ":memory:")
	tt.Key(ui.Cmd, ui.KeySlash)
	tt.Advance(time.Second)
	for _, group := range []string{"全局快捷键", "内置快捷键", "编辑器快捷键", "编辑基础命令"} {
		if !tt.HasExactText(group) {
			t.Fatal(group, tt.Texts())
		}
	}
	for _, hint := range []string{
		"点击快捷键，按下新的组合键即可更改。", "后台也可用", "仅在 " + AppName + " 窗口内生效",
		"仅在作品编辑器内生效", "仅在正文或查找框内生效",
		locales.ShortcutRecentHint(), locales.EditorFindHint(),
	} {
		if tt.HasExactText(hint) {
			t.Errorf("unexpected shortcut description %q", hint)
		}
	}
	search := func(q string) {
		t.Helper()
		if err := tt.Focus("搜索快捷键"); err != nil {
			t.Fatal(err)
		}
		tt.Key(ui.Cmd, ui.KeyA)
		tt.Type(q)
		tt.Advance(time.Second)
	}
	search("行内代码")
	if !tt.HasText("没有匹配的快捷键") {
		t.Fatal(tt.Texts())
	}
	search("锁定应用")
	if !tt.HasText("没有匹配的快捷键") {
		t.Fatal("disabled lock appeared in shortcut search")
	}
	search("替换正文")
	if tt.HasText("全局快捷键") || !tt.HasText("检索与替换") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "检索与替换快捷键")
	tt.Key(ui.Cmd, ui.KeyC)
	tt.Key(ui.Cmd|ui.Shift, ui.KeyE)
	if w.prefs.Peek().EditorKeys != editor.DefaultShortcuts() {
		t.Fatal("system or global shortcut accepted")
	}
	tt.Key(ui.Cmd|ui.Shift, ui.KeyK)
	if got := readConfig().EditorKeys[1]; got.Key != ui.KeyK || got.Mods != ui.Cmd|ui.Shift {
		t.Fatal(got, tt.Texts())
	}
	search("Shift+K")
	if !tt.HasText("检索与替换") || tt.HasText("粗体") {
		t.Fatal(tt.Texts())
	}
	click(t, tt, "清除检索与替换")
	if !readConfig().EditorKeys[1].IsZero() || !tt.HasText("没有匹配的快捷键") {
		t.Fatal(tt.Texts())
	}
	search("检索与替换")
	click(t, tt, "检索与替换快捷键")
	tt.Key(ui.Cmd|ui.Shift, ui.KeyL)
	if p := readConfig(); p.EditorKeys[1] != defaults[lockShortcut] || !p.AppKeys[lockShortcut].IsZero() {
		t.Fatal("disabled lock reserved its key")
	}
	click(t, tt, "重置检索与替换")
	if readConfig().EditorKeys != editor.DefaultShortcuts() {
		t.Fatal(readConfig())
	}
	click(t, tt, "清除检索与替换")
	search("最近编辑作品")
	click(t, tt, "清除打开最近编辑作品")
	if !readConfig().AppKeys[recentShortcut].IsZero() {
		t.Fatal(readConfig())
	}
	click(t, tt, "全部重置")
	if p := readConfig(); p.AppKeys != defaults || p.EditorKeys != editor.DefaultShortcuts() || w.prefs.Peek() != p {
		t.Fatal(p)
	}
	if len(tt.OwnedWrites())+len(tt.Untracked()) > 0 {
		t.Fatal(tt.OwnedWrites(), tt.Untracked())
	}
}

func TestAppShortcutWhileWriting(t *testing.T) {
	w, tt := outlineBook(t)
	p := w.prefs.Peek()
	p.AppKeys[settingsShortcut] = ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyK}
	w.prefs.Set(p)
	tt.Frame()
	tt.Type("山海")
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyK)
	if !w.showSettings.Peek() || tt.HasText("链接地址") {
		t.Fatal("editor took the app's settings shortcut")
	}
}

func TestShortcutScopeFilter(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	before := w.prefs.Peek()
	click(t, tt, "设置")
	click(t, tt, "快捷键")
	check := func(selected string, global, local bool) {
		t.Helper()
		if !tt.Checked(selected) || tt.HasExactText("打开最近编辑作品") != global || tt.HasExactText("全局快捷键") != global {
			t.Fatalf("incorrect global commands in %s", selected)
		}
		for _, label := range []string{"打开设置", "检索与替换", "编辑基础命令"} {
			if tt.HasExactText(label) != local {
				t.Fatalf("unexpected visibility of %s in %s", label, selected)
			}
		}
	}
	check("全部", true, true)
	click(t, tt, "全局")
	check("全局", true, false)
	click(t, tt, "内置")
	check("内置", false, true)
	if err := tt.Focus("搜索快捷键"); err != nil {
		t.Fatal(err)
	}
	tt.Type("最近编辑作品")
	if !tt.HasExactText("没有匹配的快捷键") {
		t.Fatal("search escaped the selected scope")
	}
	click(t, tt, "全部")
	check("全部", true, false)
	if w.prefs.Peek() != before || len(tt.OwnedWrites())+len(tt.Untracked()) > 0 {
		t.Fatal("filtering changed shortcut settings", tt.OwnedWrites(), tt.Untracked())
	}
}

func TestLockShortcutFollowsAppLock(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	w, tt := launch(t, ":memory:")
	reg := w.globals
	click(t, tt, "设置")
	check := func(enabled bool) {
		t.Helper()
		click(t, tt, "快捷键")
		if tt.HasExactText("立即锁定应用") != enabled || reg.IsRegistered(defaults[lockShortcut].Accelerator()) != enabled {
			t.Fatal("lock shortcut availability did not follow the app lock", enabled)
		}
		if !reg.IsRegistered(defaults[recentShortcut].Accelerator()) {
			t.Fatal("lost recent book shortcut")
		}
		click(t, tt, "通用设置")
	}
	check(false)
	click(t, tt, "启用应用锁")
	tt.Type("test")
	click(t, tt, "启用")
	check(true)
	click(t, tt, "启用应用锁")
	tt.Type("test")
	click(t, tt, "确认关闭")
	check(false)
	click(t, tt, "启用应用锁")
	check(true)
}

func TestShortcutProtection(t *testing.T) {
	p := config{AppKeys: defaults, EditorKeys: editor.DefaultShortcuts()}
	for i, a := range shortcutActions {
		if err := p.validateShortcut(i, a.defaultKey); err != nil {
			t.Fatal(a.label(), err)
		}
		for _, key := range []ui.Key{ui.KeyC, ui.KeyV, ui.KeyX, ui.KeyA, ui.KeyW} {
			if p.validateShortcut(i, ui.KeyShortcut{Mods: ui.Cmd | ui.Shift, Key: key}) == nil {
				t.Fatal(a.label(), key)
			}
		}
		for _, k := range []ui.KeyShortcut{{Mods: ui.Cmd, Key: ui.KeyO}, {Mods: ui.Cmd, Key: ui.KeyN}, {Mods: ui.Cmd | ui.Alt, Key: ui.KeyF}, {Key: ui.KeyT}} {
			if p.validateShortcut(i, k) == nil {
				t.Fatal(a.label(), k)
			}
		}
		if (p.validateShortcut(i, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyY}) == nil) != a.history {
			t.Fatal(a.label())
		}
		if (p.validateShortcut(i, ui.KeyShortcut{Key: ui.KeyF5}) == nil) != (a.group == 3) {
			t.Fatal(a.label())
		}
	}
	if p.validateShortcut(0, ui.KeyShortcut{Mods: ui.Cmd, Key: ui.KeyB}) == nil {
		t.Fatal("global command shadows bold")
	}
}

type testRegistry struct {
	keys    map[string]bool
	blocked string
}

func (r testRegistry) IsRegistered(k string) bool { return r.keys[k] }
func (r testRegistry) UnregisterAll()             { clear(r.keys) }
func (r testRegistry) Unregister(k string)        { delete(r.keys, k) }
func (r testRegistry) Register(k string, _ func()) error {
	if k == r.blocked || r.keys[k] {
		return errors.New("already in use")
	}
	r.keys[k] = true
	return nil
}

func TestUnavailableShortcutWarning(t *testing.T) {
	w := Workspace{prefs: ui.NewSignal(config{AppKeys: defaults}), globals: testRegistry{}}
	tt := ui.NewTester(func() {
		w.shortcutRow(recentShortcut, defaults[recentShortcut])
	}, 800, 120)
	defer tt.Close()
	if !tt.HasExactText(locales.ShortcutUnavailable()) {
		t.Fatal("missing global shortcut registration warning", tt.Texts())
	}
}

func TestShortcutRegistrationRollback(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	t.Cleanup(func() { preferences.Delete("workspace"); mygo.App.SetPath(mygo.PathUserData, "") })
	p := readConfig()
	r := &testRegistry{keys: map[string]bool{}}
	w := Workspace{prefs: ui.NewSignal(p), lockEnabled: ui.NewSignal(true), globals: r}
	for _, k := range p.AppKeys[:globalCount] {
		r.keys[k.Accelerator()] = true
	}
	next := p
	next.AppKeys[recentShortcut].Key = ui.KeyM
	next.AppKeys[lockShortcut].Key = ui.KeyN
	r.blocked = next.AppKeys[lockShortcut].Accelerator()
	if w.applyShortcuts(next) == nil || w.prefs.Peek() != p || readConfig() != p || len(r.keys) != globalCount {
		t.Fatal("partial update on conflict", r)
	}
	for _, k := range p.AppKeys[:globalCount] {
		if !r.IsRegistered(k.Accelerator()) {
			t.Fatal("lost old binding", k)
		}
	}
	r.blocked = ""
	if err := w.applyShortcuts(next); err != nil {
		t.Fatal(err)
	}
	if w.prefs.Peek() != next || readConfig() != next || len(r.keys) != globalCount {
		t.Fatal("wrong saved shortcuts", r)
	}
	for _, k := range next.AppKeys[:globalCount] {
		if !r.IsRegistered(k.Accelerator()) {
			t.Fatal("missing binding", k)
		}
	}
}

func TestGlobalCommandsPausedDuringShortcutInput(t *testing.T) {
	p := config{AppKeys: defaults}
	reg := testRegistry{keys: map[string]bool{}}
	w := Workspace{prefs: ui.NewSignal(p), lockEnabled: ui.NewSignal(true), globals: reg}
	w.syncGlobals(false)
	if len(reg.keys) != globalCount {
		t.Fatal(reg.keys)
	}
	w.syncGlobals(true)
	if len(reg.keys) != 0 {
		t.Fatal("global action can still intercept shortcut input")
	}
	w.syncGlobals(false)
	for _, k := range p.AppKeys[:globalCount] {
		if !reg.IsRegistered(k.Accelerator()) {
			t.Fatal("not restored", k)
		}
	}
}
