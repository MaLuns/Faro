package editor

import (
	"image"
	"image/color"
	"image/draw"
	"testing"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func TestPageBitmapReusesImport(t *testing.T) {
	path := ui.NewSignal("")
	var bitmap ui.Reader[*ui.Bitmap]
	tt := ui.NewTester(func() {
		bitmap = pageBitmap(path.Get)
	}, 100, 100)
	defer tt.Close()
	t.Cleanup(func() { currentBackground = backgroundImage{} })

	// The import has already decoded the image. Even the first frame
	// should use that exact bitmap without needing a file on disk.
	img := ui.NewBitmap(image.NewGray(image.Rect(0, 0, 24, 24)))
	currentBackground = backgroundImage{"selected.png", img}
	path.Set(currentBackground.path)
	tt.Frame()
	if bitmap.Peek() != img {
		t.Fatal("the page did not use the decoded import")
	}
}

func TestWallpaperPosition(t *testing.T) {
	red, green, blue := color.RGBA{R: 255, A: 255}, color.RGBA{G: 255, A: 255}, color.RGBA{B: 255, A: 255}
	black := color.RGBA{A: 255}
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	draw.Draw(src, src.Bounds(), image.NewUniform(blue), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 0, 16, 8), image.NewUniform(red), image.Point{}, draw.Src)
	draw.Draw(src, image.Rect(0, 8, 16, 16), image.NewUniform(green), image.Point{}, draw.Src)
	img := ui.NewBitmap(src)

	check := func(fit string, position int, w, h float32, a, b image.Point, first, second color.RGBA) {
		t.Helper()
		o := defaults()
		o.Fit, o.ImagePosition, o.ImageOpacity = fit, position, 1
		tt := ui.NewTester(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#000000"))).Children(func() { wallpaper(img, ui.NewSignal(o)) })
		}, w, h)
		defer tt.Close()
		frame := tt.Image()
		if x, y := frame.RGBAAt(a.X, a.Y), frame.RGBAAt(b.X, b.Y); x != first || y != second {
			t.Errorf("%s at %d: got %v and %v, want %v and %v", fit, position, x, y, first, second)
		}
	}
	// The square crops horizontally in cover and leaves room vertically in contain.
	left, right := image.Pt(4, 4), image.Pt(12, 4)
	check("cover", 3, 16, 16, left, right, red, red)
	check("cover", 4, 16, 16, left, right, red, blue)
	check("cover", 5, 16, 16, left, right, blue, blue)
	top, bottom := image.Pt(4, 4), image.Pt(4, 20)
	check("contain", 1, 32, 32, top, bottom, red, black)
	check("contain", 4, 32, 32, top, bottom, black, green)
	check("contain", 7, 32, 32, top, bottom, black, red)
	// A tile and a half on each axis exposes both the anchor and the repeat.
	a, b := image.Pt(12, 2), image.Pt(20, 20)
	check("tile", 0, 48, 24, a, b, red, blue)
	check("tile", 4, 48, 24, a, b, green, red)
	check("tile", 8, 48, 24, a, b, blue, green)
}

func TestWallpaperBlur(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 32, 32))
	draw.Draw(src, image.Rect(0, 0, 16, 32), image.White, image.Point{}, draw.Src)
	img := ui.NewBitmap(src)

	// Sample the black side of the image's center edge, or the seam at
	// x=48 where the next tile starts with white.
	for fit, x := range map[string]int{"cover": 34, "contain": 34, "tile": 45} {
		o := defaults()
		o.Fit, o.ImageOpacity = fit, 1
		options := ui.NewSignal(o)
		tt := ui.NewTester(func() { wallpaper(img, options) }, 64, 32)
		defer tt.Close()
		sample := func(blur float64) uint8 {
			o.ImageBlur = blur
			options.Set(o)
			tt.Frame()
			return tt.Image().RGBAAt(x, 16).R
		}
		sharp, soft, blurred := sample(o.ImageBlur), sample(2), sample(5)
		if sharp != 0 || soft <= sharp || blurred <= soft || sample(0) != sharp {
			t.Errorf("%s edge with default, 2px, 5px blur: %d, %d, %d", fit, sharp, soft, blurred)
		}
	}
}

func TestWallpaperBlurEdges(t *testing.T) {
	// A uniform dark picture over light paper must stay uniform up to
	// the last pixel, even when the blur extends beyond the page.
	img := ui.NewBitmap(image.NewGray(image.Rect(0, 0, 39, 31)))
	for _, fit := range []string{"cover", "contain", "tile"} {
		t.Run(fit, func(t *testing.T) {
			o := defaults()
			o.Fit, o.ImagePosition, o.ImageOpacity, o.ImageBlur = fit, 8, .8, maxImageBlur
			tt := ui.NewTester(func() {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Hex("#ffffff"))).Children(func() {
					wallpaper(img, ui.NewSignal(o))
				})
			}, 195, 155)
			defer tt.Close()
			for _, scale := range []float32{1, 2} {
				tt.SetScale(scale)
				frame := tt.Image()
				x, y := frame.Bounds().Max.X-1, frame.Bounds().Max.Y-1
				for _, pt := range []image.Point{{0, 0}, {x, 0}, {0, y}, {x, y}, {x / 2, 0}, {x, y / 2}, {x / 2, y}, {0, y / 2}} {
					if c := frame.RGBAAt(pt.X, pt.Y); c.R < 50 || c.R > 52 {
						t.Errorf("%gx at %v: got %v, want 80%% black over white", scale, pt, c)
						break
					}
				}
			}
		})
	}
}
