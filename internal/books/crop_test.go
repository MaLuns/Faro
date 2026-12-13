package books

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

	"github.com/egoist/mygo/ui"

	"github.com/MaLuns/faro/internal/library"
)

func TestCropDialog(t *testing.T) {
	// The initial 80×120 crop has a blue strip above green. Dragging the
	// image right by the frame width should reveal the red left third.
	red := color.RGBA{R: 255, A: 255}
	green := color.RGBA{G: 255, A: 255}
	blue := color.RGBA{B: 255, A: 255}
	src := image.NewRGBA(image.Rect(0, 0, 240, 120))
	draw.Draw(src, src.Bounds(), image.NewUniform(green), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(80, 0, 160, 30), image.NewUniform(blue), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 0, 80, 120), image.NewUniform(red), image.Point{}, draw.Src)
	var original bytes.Buffer
	check(t, png.Encode(&original, src))
	file := filepath.Join(t.TempDir(), "封面.png")
	check(t, os.WriteFile(file, original.Bytes(), 0600))

	path := ui.NewSignal("")
	var saved library.Cover
	tt := ui.NewTester(func() {
		ui.Dialog(ui.NewSignal(true), func(panel ui.Element) {
			bookForm(panel, library.Book{}, func() {}, func(library.Book) error { return nil })
			cropDialog(path, func(photo library.Cover) { saved = photo })
		})
	}, 850, 720)
	t.Cleanup(tt.Close)
	tt.Advance(300 * time.Millisecond)
	tt.Type("未保存的书名")
	open := func() ui.Rect {
		t.Helper()
		path.Set(file)
		waitForCover(t, tt, func() bool { _, ok := tt.Find("封面裁剪区域"); return ok })
		tt.Advance(300 * time.Millisecond)
		expect(t, tt, "裁剪封面", "使用封面")
		return cropFrame(controlBox(t, tt, "封面裁剪区域"))
	}
	for _, escape := range []bool{false, true} {
		open()
		if escape {
			tt.Key(0, ui.KeyEscape)
			tt.Advance(300 * time.Millisecond)
		} else {
			click(t, tt, "取消")
		}
		if path.Peek() != "" || !saved.Empty() {
			t.Fatal("cancel applied a cover or left the crop dialog open")
		}
		if title, ok := tt.AccessByRole(ui.RoleTextField, "作品名称"); !ok || title.Value != "未保存的书名" {
			t.Fatal("canceling the crop lost the unsaved book form")
		}
	}

	frame := open()
	for _, label := range []string{"放大", "缩小", "封面缩放", "100%", "重置", "图片压缩", "无损压缩", "小体积 JPEG"} {
		if tt.HasExactText(label) {
			t.Fatalf("unexpected crop control %q", label)
		}
	}
	center := frame.Center()
	checkPreview := func(want color.RGBA) {
		t.Helper()
		if got := tt.Image().RGBAAt(int(center.X), int(frame.Y+frame.H/6)); got != want {
			t.Fatalf("crop preview = %v, want %v", got, want)
		}
	}
	checkPreview(blue)
	tt.Wheel(center, 0, -400, false, 0)
	checkPreview(green)
	tt.Wheel(center, 0, 400, false, 0)
	checkPreview(blue)
	// Confirm immediately after a drag. The previous crop already has an
	// encoded size, but only the new selection should be applied.
	waitForCover(t, tt, func() bool { return tt.HasText("·  ") })
	tt.Drag(center, ui.Point{X: center.X + frame.W, Y: center.Y})
	checkPreview(red)
	click(t, tt, "使用封面")
	waitForCover(t, tt, func() bool { return path.Peek() == "" && !saved.Empty() })
	data, err := saved.Bytes()
	check(t, err)
	crop, format, err := image.Decode(bytes.NewReader(data))
	check(t, err)
	pixel := color.RGBAModel.Convert(crop.At(40, 60)).(color.RGBA)
	if format != "jpeg" || crop.Bounds().Size() != image.Pt(80, 120) || pixel.R < 250 || pixel.G > 5 || pixel.B > 5 {
		t.Fatalf("saved crop differs from preview: %s, %v, %v", format, crop.Bounds(), pixel)
	}
	got, err := os.ReadFile(file)
	check(t, err)
	if !bytes.Equal(got, original.Bytes()) {
		t.Fatal("cropping changed the source file")
	}
}

func TestCropDialogCancelWhileProcessing(t *testing.T) {
	path := ui.NewSignal(filepath.Join(t.TempDir(), "cover.png"))
	var encoded bytes.Buffer
	check(t, png.Encode(&encoded, image.NewGray(image.Rect(0, 0, 31, 43))))
	check(t, os.WriteFile(path.Peek(), encoded.Bytes(), 0600))
	tt := ui.NewTester(func() {
		cropDialog(path, func(library.Cover) { t.Fatal("applied a canceled crop") })
	}, 760, 520)
	t.Cleanup(tt.Close)
	waitForCover(t, tt, func() bool { return tt.HasText("28 × 42 px") })
	tt.Advance(300 * time.Millisecond)
	click(t, tt, "使用封面")
	click(t, tt, "取消")
	if path.Peek() != "" {
		t.Fatal("failed to cancel a pending crop")
	}
}
