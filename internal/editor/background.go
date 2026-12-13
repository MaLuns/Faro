package editor

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"image"
	"io"
	"math"
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"

	"github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/locales"
)

type backgroundImage struct {
	path   string
	bitmap *ui.Bitmap
}

const maxBackgroundSide = 4096

// All writing windows use the same preference. Share the current image on
// the UI thread so applying an import never reads or decodes it again.
var currentBackground backgroundImage

// Keep a managed copy. A chosen desktop file can move or become
// inaccessible without removing the author's writing background.
func importBackground(path string) (backgroundImage, error) {
	f, err := os.Open(path)
	if err != nil {
		return backgroundImage{}, err
	}
	defer f.Close()
	const maxBytes = 25 << 20
	data, err := io.ReadAll(io.LimitReader(f, maxBytes+1))
	if err != nil {
		return backgroundImage{}, err
	}
	if len(data) > maxBytes {
		return backgroundImage{}, errors.New(locales.EditorImageTooLarge())
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return backgroundImage{}, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width > 50_000_000/cfg.Height {
		return backgroundImage{}, errors.New(locales.EditorResolutionTooHigh())
	}
	bitmap, err := ui.DecodeBitmapScaled(data, maxBackgroundSide)
	if err != nil {
		return backgroundImage{}, err
	}
	root, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return backgroundImage{}, err
	}
	dir := filepath.Join(root, "backgrounds")
	if err := os.MkdirAll(dir, 0700); err != nil {
		return backgroundImage{}, err
	}
	dest := filepath.Join(dir, fmt.Sprintf("%x.%s", sha256.Sum256(data), format))
	if err := os.WriteFile(dest, data, 0600); err != nil {
		return backgroundImage{}, err
	}
	return backgroundImage{dest, bitmap}, nil
}

func pageBitmap(path func() string) ui.Reader[*ui.Bitmap] {
	bitmap := ui.NewSignal[*ui.Bitmap](nil)
	ui.Watch(path, func(name, _ string) {
		if name == "" {
			currentBackground = backgroundImage{}
		}
		if name == currentBackground.path {
			bitmap.Set(currentBackground.bitmap)
			return
		}
		// Only a previously saved background needs loading. The watch
		// disposes this request if the user changes or removes the picture.
		saved := ui.NewAsync[struct{}](nil, func(context.Context, struct{}) (*ui.Bitmap, error) {
			data, err := os.ReadFile(name)
			if err != nil {
				return nil, nil
			}
			img, _ := ui.DecodeBitmapScaled(data, maxBackgroundSide)
			return img, nil
		})
		ui.Watch(saved.Get, func(img, _ *ui.Bitmap) {
			if img != nil {
				currentBackground = backgroundImage{name, img}
			}
			bitmap.Set(img)
		})
	})
	return bitmap
}

func (o settings) toneColor() s.Color {
	switch o.Tone {
	case "soft":
		return design.Raised
	case "canvas":
		theme := ui.Current().Theme()
		return theme.Background.Alpha(.74).Over(theme.Surface)
	default:
		return design.Surface
	}
}

// PageBackground paints the document's paper first, then one wallpaper
// across the entire writing window. Both sit behind the controls.
func PageBackground(paper s.Attr) {
	options := ui.NewMemo(func() settings {
		preferenceChanges.Get()
		return readSettings()
	})
	bitmap := pageBitmap(func() string { return options.Get().Image })
	ui.Box().IgnoreInput(true).AccessHidden(true).Style(paper, s.Background(func() s.Color {
		return options.Get().toneColor()
	}))
	ui.DynamicOn(bitmap.Get, func(img *ui.Bitmap) {
		if img != nil {
			wallpaper(img, options)
		}
	})
}

func wallpaper(img *ui.Bitmap, options ui.Reader[settings]) {
	// Clip after blurring so the filter can sample past the page edges.
	fill := s.Of(s.Position(s.Absolute), s.Insets(0))
	type placement struct {
		fit      string
		position int
	}
	ui.DynamicOn(func() placement {
		o := options.Get()
		return placement{o.Fit, o.ImagePosition}
	}, func(place placement) {
		x, y := float32(place.position%3)/2, float32(place.position/3)/2
		ui.Box().IgnoreInput(true).AccessHidden(true).Style(fill, s.Overflow(s.Clip)).Children(func() {
			ui.Box().Style(fill, s.Opacity(func() float64 { return options.Get().ImageOpacity }),
				s.Blur(func() float64 { return options.Get().ImageBlur })).Draw(func(p *ui.Painter, r ui.Rect) {
				// MyGo's Gaussian samples out to three standard deviations.
				pad := 3 * float32(options.Peek().ImageBlur)
				if place.fit == "tile" {
					tiledWallpaper(p, r, img, x, y, pad)
					return
				}
				fittedWallpaper(p, r, img, place.fit, x, y, pad)
			})
		})
	})
}

func fittedWallpaper(p *ui.Painter, r ui.Rect, img *ui.Bitmap, fit string, x, y, pad float32) {
	if r.Empty() {
		return
	}
	w, h := img.Size()
	sx, sy := r.W/float32(w), r.H/float32(h)
	scale := max(sx, sy)
	if fit == "contain" {
		scale = min(sx, sy)
	}
	// Fit to the original page. Extend only sides that reach its edge,
	// keeping any intentional gaps in contain mode. ImageRegion clamps
	// samples beyond the bitmap to its outermost pixels.
	axis := func(span, pixels, align float32) (start, length, source float32) {
		gap := span - pixels*scale
		offset := gap * align
		start, end := -pad, span+pad
		if offset*p.Scale() >= .5 {
			start = offset
		}
		if (gap-offset)*p.Scale() >= .5 {
			end = offset + pixels*scale
		}
		return start, end - start, (start - offset) / scale
	}
	left, width, u := axis(r.W, float32(w), x)
	top, height, v := axis(r.H, float32(h), y)
	p.ImageRegion(img, ui.Rect{X: u, Y: v, W: width / scale, H: height / scale},
		ui.Rect{X: r.X + left, Y: r.Y + top, W: width, H: height})
}

func tiledWallpaper(p *ui.Painter, r ui.Rect, img *ui.Bitmap, x, y, pad float32) {
	w, h := img.Size()
	tw, th := float32(max(16, w)), float32(max(16, h))
	// Keep the anchor fixed as more tiles enter the blur's sampling area.
	start := func(span, tile, position float32) float32 {
		offset := (span - tile) * position
		return offset - tile*float32(math.Ceil(float64((offset+pad)/tile)))
	}
	x0, y0 := r.X+start(r.W, tw, x), r.Y+start(r.H, th, y)
	for y := y0; y < r.Y+r.H+pad; y += th {
		for x := x0; x < r.X+r.W+pad; x += tw {
			p.Image(img, ui.Rect{X: x, Y: y, W: tw, H: th}, ui.FillBox)
		}
	}
}

func (o settings) guides(scroll *ui.ScrollState) {
	if !o.Guides {
		return
	}
	window := ui.Current().Size()
	guide := ui.Box().Style(s.Position(s.Absolute), s.Insets(0))
	ui.Watch(scroll.Y, func(float32, float32) { guide.Repaint() })
	ui.Watch(window.Get, func(ui.Size, ui.Size) { guide.Repaint() })
	guide.Draw(func(p *ui.Painter, r ui.Rect) {
		step := float32(o.FontSize * o.LineHeight)
		ink := design.Border.Alpha(float32(o.GuideOpacity))
		top, bottom := float32(24), float32(80)
		left := r.X + max(0, (r.W-float32(o.Width+2*o.Padding))/2)
		if window.Peek().Width <= 900 {
			left = r.X
			top, bottom = 20, 72
		}
		right := 2*r.X + r.W - left
		phase := float32(math.Mod(float64(ui.Untrack(scroll.Y)), float64(step)))
		for y := r.Y + top + step - phase; y < r.Y+r.H-bottom; y += step {
			switch o.GuideStyle {
			case "dashed", "dotted":
				width := float32(6)
				if o.GuideStyle == "dotted" {
					width = 1
				}
				for x := left; x < right; x += width + 4 {
					p.Line(x, y, min(x+width, right), y, 1, ink)
				}
			case "wavy", "sketch":
				freq := .5
				if o.GuideStyle == "sketch" {
					freq = .05
				}
				offset := func(x float32) float32 { return float32(math.Sin(float64(x-left) * freq)) }
				for x := left; x < right; x += 3 {
					p.Line(x, y+offset(x), x+3, y+offset(x+3), 1, ink)
				}
			default:
				p.Line(left, y, right, y, 1, ink)
				if o.GuideStyle == "double" {
					p.Line(left, y+2, right, y+2, 1, ink)
				}
			}
		}
	})
}
