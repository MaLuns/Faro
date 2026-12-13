package workspace

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/preferences"
	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/library"
)

func TestWallpaperSpansWriter(t *testing.T) {
	dir := t.TempDir()
	mygo.App.SetPath(mygo.PathUserData, dir)
	t.Cleanup(func() { preferences.Delete("editor") })

	// A stripe at x=170..260 on the 1200×800 page straddles the sidebar
	// divider. Fitting the image separately in either pane moves the stripe.
	src := image.NewRGBA(image.Rect(0, 0, 120, 80))
	draw.Draw(src, image.Rect(17, 0, 26, 80), image.NewUniform(color.RGBA{R: 255, A: 255}), image.Point{}, draw.Src)
	path := filepath.Join(dir, "stripe.png")
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, src); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, pngData.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	if err := preferences.Set("editor", map[string]any{"Image": path, "ImageOpacity": .8}); err != nil {
		t.Fatal(err)
	}
	w, tt := launchEmbedded(t, ":memory:")
	b, err := library.CreateBook(w.db, library.NewBook("纸船"))
	if err != nil {
		t.Fatal(err)
	}
	if err := w.open(b, 0); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Advance(300 * time.Millisecond)
	check := func(tt *ui.Tester, visible bool) {
		t.Helper()
		tabs := findBox(t, tt, "打开的正文")
		status := findBox(t, tt, "写作状态栏")
		frame := tt.Image()
		for area, pt := range map[string]image.Point{
			"title":   {220, 4},
			"sidebar": {190, 400},
			"tabs":    {220, int(tabs.Y) + 4},
			"body":    {220, 400},
			"status":  {220, int(status.Y) + 4},
		} {
			c := frame.RGBAAt(pt.X, pt.Y)
			if (int(c.R)-int(c.G) > 100) != visible {
				t.Errorf("%s at %v: got %v, want stripe visible=%t", area, pt, c, visible)
			}
		}
	}
	check(tt, true)
	// The stripe shows through the sidebar tabs, less so on the selected one.
	marks := findBox(t, tt, "标记")
	tint := func() int {
		c := tt.Image().RGBAAt(int(marks.Center().X), int(marks.Y)+4)
		return int(c.R) - int(c.G)
	}
	idle := tint()
	click(t, tt, "标记")
	if active := tint(); idle < 30 || idle > 150 || active > idle/2 {
		t.Errorf("unexpected wallpaper tint on sidebar tabs: idle %d, selected %d", idle, active)
	}
	click(t, tt, "章节")
	click(t, tt, "关闭第1章")
	check(tt, true)
	m := w.current.Peek()
	detached := ui.NewTester(func() { m.writer(nil) }, 1200, 800)
	defer detached.Close()
	check(detached, true)
	click(t, tt, "编辑器自定义")
	click(t, tt, "背景与辅助线")
	blur, ok := tt.AccessByRole(ui.RoleSlider, "高斯模糊")
	if !ok {
		t.Fatal("missing blur slider for imported wallpaper")
	}
	// Blurring the stripe spreads red into the area just outside it.
	edge := func() int {
		detached.Frame()
		c := detached.Image().RGBAAt(160, 400)
		return int(c.R) - int(c.G)
	}
	sharp := edge()
	tt.ClickAt(blur.Bounds.Center())
	if edge() <= sharp+20 {
		t.Fatal("blur did not reach the other window")
	}
	click(t, tt, "重置高斯模糊")
	if edge() != sharp {
		t.Fatal("reset did not restore the sharp image")
	}
	// The first opacity step should tint the stripe without changing
	// the underlying colors through the transparent parts of the image.
	opacity, ok := tt.AccessByRole(ui.RoleSlider, "图片强度")
	if !ok {
		t.Fatal("missing opacity slider for imported wallpaper")
	}
	tt.ClickAt(ui.Point{X: opacity.Bounds.X + 1, Y: opacity.Bounds.Center().Y})
	detached.Frame()
	zero := detached.Image()
	tt.Key(0, ui.KeyRight)
	detached.Frame()
	faint := detached.Image()
	for _, pt := range []image.Point{{150, 4}, {150, 400}, {280, 400}} {
		if got, want := faint.RGBAAt(pt.X, pt.Y), zero.RGBAAt(pt.X, pt.Y); got != want {
			t.Errorf("background at %v changed from %v to %v at 5%% opacity", pt, want, got)
		}
	}
	// The red stripe should reduce green by 5% on both sides of the divider.
	for _, x := range []int{190, 220} {
		want := int(zero.RGBAAt(x, 400).G) * 95 / 100
		if got := int(faint.RGBAAt(x, 400).G); got < want-1 || got > want+1 {
			t.Errorf("stripe at x=%d: got green %d, want about %d at 5%% opacity", x, got, want)
		}
	}
	click(t, tt, "移除")
	if tt.HasText("高斯模糊") {
		t.Fatal("blur control still visible after removing wallpaper")
	}
	check(tt, false)
	detached.Frame()
	check(detached, false)
}
