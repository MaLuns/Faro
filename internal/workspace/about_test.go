package workspace

import (
	"testing"

	"github.com/egoist/mygo"
)

func TestAboutShowsProductAndBuild(t *testing.T) {
	mygo.App.SetPath(mygo.PathUserData, t.TempDir())
	version := mygo.App.Version()
	t.Cleanup(func() { mygo.App.SetVersion(version) })
	mygo.App.SetVersion("2.3.4-beta.1")

	_, tt := launch(t, ":memory:")
	click(t, tt, "设置")
	if !tt.HasExactText("本机数据") || !tt.HasText("本机文件未加密") {
		t.Fatalf("missing local data guidance in general settings: %q", tt.Texts())
	}
	findBox(t, tt, "打开数据目录")
	click(t, tt, "关于")
	if !tt.HasExactText(AppName) || !tt.HasText("版本 2.3.4-beta.1") || !tt.HasText("长篇创作") {
		t.Fatalf("missing product identity or build version: %q", tt.Texts())
	}
	for _, old := range []string{"作品保存在本机", "用户协议", "隐私政策", "图标许可", "本机数据", "打开数据目录"} {
		if tt.HasExactText(old) {
			t.Errorf("obsolete item %q still shown", old)
		}
	}
	click(t, tt, "关闭设置")
}
