package workspace

import (
	"math"
	"testing"

	"github.com/egoist/mygo"

	"github.com/MaLuns/faro/locales"
)

func TestSettingsAlignment(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	_, tt := launch(t, ":memory:")
	click(t, tt, "设置")
	click(t, tt, "外观")
	heading := findBox(t, tt, "视觉风格")
	label := findBox(t, tt, "颜色模式")
	hint := findBox(t, tt, locales.SettingsColorModeHint())
	for _, page := range []struct{ tab, heading, label, hint string }{
		{"通用设置", "基础", "界面语言", locales.SettingsLanguageHint()},
		{"快捷键", "全局快捷键", locales.OpenRecent(), ""},
		{"关于", "应用信息", locales.AppDescription(), locales.AppFeatures()},
	} {
		click(t, tt, page.tab)
		title := findBox(t, tt, page.heading)
		name := findBox(t, tt, page.label)
		if title.X != heading.X || title.H != heading.H || name.X != label.X {
			t.Errorf("%s heading and label (%v, %v) differ from Appearance (%v, %v)", page.tab, title, name, heading, label)
		}
		if page.hint == "" {
			key := findBox(t, tt, locales.ShortcutLabel(page.label))
			if math.Abs(float64(key.Center().Y-name.Center().Y)) > 0.5 {
				t.Errorf("shortcut and command are not centered on the same line: %v, %v", key, name)
			}
			continue
		}
		description := findBox(t, tt, page.hint)
		offset := (description.Y - name.Y) - (hint.Y - label.Y)
		if description.X != hint.X || math.Abs(float64(offset)) > 0.5 {
			t.Errorf("%s layout (%v, %v, %v) differs from Appearance (%v, %v, %v)", page.tab, title, name, description, heading, label, hint)
		}
	}
}
