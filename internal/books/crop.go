package books

import (
	"context"
	"fmt"
	"image"
	"math"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	d "github.com/MaLuns/faro/internal/design"
	"github.com/MaLuns/faro/internal/filedialog"
	"github.com/MaLuns/faro/internal/library"
	"github.com/MaLuns/faro/locales"
)

func coverChooser(apply func(library.Cover)) func() {
	path := ui.NewSignal("")
	cropDialog(path, apply)
	return func() {
		filedialog.Open(locales.BooksChooseCover(), locales.Images(), []string{"png", "jpg", "jpeg", "webp"}, func(name string, err error) {
			if notify(err, "") {
				path.Set(name)
			}
		})
	}
}

type cropPreview struct {
	source *library.CoverImage
	bitmap *ui.Bitmap
	err    error
}

func cropDialog(path *ui.Signal[string], apply func(library.Cover)) {
	ui.DialogFor(path, func(name string, panel ui.Element) {
		close := func() { path.Set("") }
		loaded := ui.NewAsync[struct{}](nil, func(ctx context.Context, _ struct{}) (*cropPreview, error) {
			src, err := library.OpenCoverImage(name)
			if err != nil {
				return &cropPreview{err: err}, nil
			}
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return &cropPreview{source: src, bitmap: ui.NewBitmap(src.Preview())}, nil
		})
		zoom := ui.NewSignal(1.0)
		offset := ui.NewSignal(ui.Point{})
		busy := ui.NewSignal(false)
		win := ui.Current().Size()
		height := func() float32 { return max(162, min(480, win.Get().Height*.7-68)) }
		modal(panel, locales.BooksCropCover, 488, close, func() {
			ui.Loading(func() {
				ui.Column().Style(s.Height(height), s.Align(s.Center), s.Justify(s.Center)).Children(func() { ui.Spinner() })
			}, func() {
				ui.DynamicOn(loaded.Get, func(photo *cropPreview) {
					if photo.err != nil {
						ui.Text(photo.err.Error()).Style(caption, s.TextColor(d.Danger))
						return
					}
					ui.Column().IgnoreInput(busy).Style(s.Gap(12), s.NoShrink(true)).Children(func() {
						ui.Row().Style(s.Height(18)).Children(func() {
							ui.Text(locales.BooksCropHint).Style(caption, s.Grow(1))
							ui.Text("2:3").Style(caption, s.FontWeight(500))
						})
						cropCanvas(photo, zoom, offset, height)
					})
				})
			})
		}, func() {
			ui.DynamicOn(loaded.Get, func(photo *cropPreview) {
				if photo.err == nil {
					selection := ui.NewMemo(func() image.Rectangle {
						return cropRegion(photo.source.Size(), zoom.Get(), offset.Get())
					})
					cropOutput(photo.source, selection, busy, func(cover library.Cover) {
						close()
						apply(cover)
					})
				}
			})
			ui.Spacer()
			ui.Show(busy.Get, func() { ui.Spinner() })
			ui.Button(locales.Cancel).Style(d.Button, medium).OnClick(close)
			ui.Show(func() bool { return loaded.Get().err == nil }, func() {
				ui.Button(locales.BooksUseCover).Style(d.PrimaryButton, medium, s.Disabled(s.Opacity(.6))).Disabled(busy).OnClick(func() { busy.Set(true) })
			})
		})
	})
}

type cropResult struct {
	selection image.Rectangle
	cover     library.Cover
	err       error
}

// Encode once after the crop settles. Confirming waits for the latest selection.
func cropOutput(src *library.CoverImage, selection ui.Reader[image.Rectangle], busy *ui.Signal[bool], apply func(library.Cover)) {
	var encoder sync.Mutex
	result := ui.NewAsync(selection.Get, func(ctx context.Context, rect image.Rectangle) (*cropResult, error) {
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(250 * time.Millisecond):
		}
		encoder.Lock()
		defer encoder.Unlock()
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		cover, err := src.Crop(rect)
		return &cropResult{rect, cover, err}, nil
	})
	current := func() *cropResult {
		v := result.Get()
		if v.selection != selection.Get() {
			return nil
		}
		return v
	}
	ui.Text(func() string {
		width := min(library.MaxCoverWidth, selection.Get().Dx())
		return fmt.Sprintf("%d × %d px", width, width*3/2)
	}).Style(caption, s.SingleLine(true))
	ui.Loading(func() { ui.Text("…").Style(caption) }, func() {
		ui.Text(func() string {
			v := current()
			if v == nil || v.err != nil {
				return "…"
			}
			return "·  " + coverSize(v.cover.PendingSize())
		}).Style(caption, s.SingleLine(true))
	})
	ui.Watch(func() *cropResult {
		if !busy.Get() {
			return nil
		}
		return current()
	}, func(v, _ *cropResult) {
		if v == nil {
			return
		}
		if notify(v.err, "") {
			apply(v.cover)
		} else {
			busy.Set(false)
		}
	})
}

func coverSize(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprintf("%d B", n)
	case n < 1_000_000:
		return fmt.Sprintf("%.0f KB", float64(n)/1000)
	default:
		return fmt.Sprintf("%.2f MB", float64(n)/1_000_000)
	}
}

const maxCropZoom = 5

// Use a whole number of 2×3 units so the pixels shown in the frame and
// those sent to the encoder agree even when the source has odd dimensions.
func cropRegion(size image.Point, zoom float64, offset ui.Point) image.Rectangle {
	units := max(1, int(math.Round(float64(min(size.X/2, size.Y/3))/zoom)))
	width, height := 2*units, 3*units
	origin := func(space int, delta float32) int {
		return min(space, max(0, int(math.Round(float64(space)/2+float64(delta)))))
	}
	x, y := origin(size.X-width, offset.X), origin(size.Y-height, offset.Y)
	return image.Rect(x, y, x+width, y+height)
}

func cropFrame(r ui.Rect) ui.Rect {
	unit := min((r.W-32)/2, (r.H-32)/3)
	return ui.Rect{X: r.X + (r.W-2*unit)/2, Y: r.Y + (r.H-3*unit)/2, W: 2 * unit, H: 3 * unit}
}

func cropCanvas(photo *cropPreview, zoom *ui.Signal[float64], offset *ui.Signal[ui.Point], height func() float32) {
	size := photo.source.Size()
	area := ui.Box().Label(locales.BooksCropArea).Role(ui.RoleImage).Focusable().Style(
		s.Width(s.Fill), s.Height(height), s.NoShrink(true), s.Overflow(s.Clip), s.Radius(8),
		s.Background(s.Hex("#212225")), s.Cursor(s.CursorGrab), s.Pressed(s.Cursor(s.CursorGrabbing)))
	region := ui.NewMemo(func() image.Rectangle { return cropRegion(size, zoom.Get(), offset.Get()) })
	ui.Watch(region.Get, func(r, _ image.Rectangle) { area.Repaint() })
	var start, origin ui.Point
	center := func(r image.Rectangle) ui.Point {
		return ui.Point{X: float32(r.Min.X+r.Max.X-size.X) / 2, Y: float32(r.Min.Y+r.Max.Y-size.Y) / 2}
	}
	adjust := func(x, y float32, factor float64) {
		before := region.Peek()
		z := min(maxCropZoom, max(1, zoom.Peek()*factor))
		after := cropRegion(size, z, ui.Point{})
		bounds := area.Bounds()
		frame := cropFrame(bounds)
		delta := float32(before.Dx()-after.Dx()) / frame.W
		pos := center(before)
		pos.X += (x - bounds.W/2) * delta
		pos.Y += (y - bounds.H/2) * delta
		zoom.Set(z)
		offset.Set(center(cropRegion(size, z, pos)))
	}
	area.OnPointer(func(e ui.PointerEvent) {
		if e.Button != 0 {
			return
		}
		switch e.Kind {
		case ui.PointerPress:
			start, origin = e.Window, center(region.Peek())
			area.Repaint()
		case ui.PointerMove:
			scale := float32(region.Peek().Dx()) / cropFrame(area.Bounds()).W
			offset.Set(ui.Point{X: origin.X - (e.Window.X-start.X)*scale, Y: origin.Y - (e.Window.Y-start.Y)*scale})
		case ui.PointerRelease:
			offset.Set(center(region.Peek()))
			area.Repaint()
		}
	}).OnScroll(func(e ui.ScrollEvent) bool {
		adjust(e.X, e.Y, math.Exp(-float64(e.DY)*.002))
		return true
	}).OnPinch(func(e ui.Pinch) {
		adjust(e.X, e.Y, float64(e.Scale))
	}).OnKey(func(e ui.KeyEvent) bool {
		pos := center(region.Peek())
		switch e.Key {
		case ui.KeyLeft:
			pos.X++
		case ui.KeyRight:
			pos.X--
		case ui.KeyUp:
			pos.Y++
		case ui.KeyDown:
			pos.Y--
		default:
			return false
		}
		offset.Set(pos)
		return true
	}).Draw(func(p *ui.Painter, r ui.Rect) {
		frame, selected := cropFrame(r), region.Peek()
		scale := frame.W / float32(selected.Dx())
		dst := ui.Rect{X: frame.X - float32(selected.Min.X)*scale, Y: frame.Y - float32(selected.Min.Y)*scale, W: float32(size.X) * scale, H: float32(size.Y) * scale}
		p.Clip(r, 8, func() {
			p.Fill(frame, s.Hex("#FFFFFF"), 0)
			p.Image(photo.bitmap, dst, ui.FillBox)
			shade := s.RGBA(0, 0, 0, .6)
			p.Fill(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: frame.Y - r.Y}, shade, 0)
			p.Fill(ui.Rect{X: r.X, Y: frame.Y + frame.H, W: r.W, H: frame.Y - r.Y}, shade, 0)
			p.Fill(ui.Rect{X: r.X, Y: frame.Y, W: frame.X - r.X, H: frame.H}, shade, 0)
			p.Fill(ui.Rect{X: frame.X + frame.W, Y: frame.Y, W: frame.X - r.X, H: frame.H}, shade, 0)
		})
		white := s.Hex("#FFFFFF")
		p.Border(frame, white.Alpha(.9), 1, 0)
		if p.Pressed() {
			for i := float32(1); i <= 2; i++ {
				x, y := frame.X+i*frame.W/3, frame.Y+i*frame.H/3
				p.Line(x, frame.Y, x, frame.Y+frame.H, 1, white.Alpha(.5))
				p.Line(frame.X, y, frame.X+frame.W, y, 1, white.Alpha(.5))
			}
		}
	})
}
