package library

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/draw"

	"github.com/disintegration/imaging"

	"github.com/MaLuns/faro/locales"
)

const (
	MaxCoverWidth  = 1600
	maxCoverHeight = MaxCoverWidth * 3 / 2
)

type coverPixels interface {
	image.Image
	SubImage(image.Rectangle) image.Image
}

// CoverImage keeps the upright original for the lifetime of the crop dialog.
// The preview and the saved crop use the same coordinates, even for phone photos.
type CoverImage struct {
	pixels   coverPixels
	original []byte
}

func OpenCoverImage(path string) (*CoverImage, error) {
	data, err := readImage(path)
	if err != nil {
		return nil, err
	}
	_, format, err := coverConfig(data)
	if err != nil {
		return nil, err
	}
	src, err := imaging.Decode(bytes.NewReader(data), imaging.AutoOrientation(format == "jpeg"))
	if err != nil {
		return nil, err
	}
	pixels, ok := src.(coverPixels)
	if !ok {
		return nil, errors.New(locales.LibraryCoverType())
	}
	size := pixels.Bounds().Size()
	if size.X < 2 || size.Y < 3 {
		return nil, errors.New(locales.LibraryCoverTooSmall())
	}
	c := &CoverImage{pixels: pixels}
	// imaging produces NRGBA when it rotates or mirrors a JPEG for EXIF.
	_, reoriented := pixels.(*image.NRGBA)
	if format == "jpeg" && !reoriented && size.X <= MaxCoverWidth && size.X*3 == size.Y*2 {
		c.original = data
	}
	return c, nil
}

func (c *CoverImage) Size() image.Point { return c.pixels.Bounds().Size() }

func (c *CoverImage) Preview() image.Image {
	if max(c.Size().X, c.Size().Y) <= 1400 {
		return c.pixels
	}
	return imaging.Fit(c.pixels, 1400, 1400, imaging.Linear)
}

// Crop takes a 2:3 selection in original pixels. Resample only once, from
// the full-resolution selection, and never enlarge a small image.
func (c *CoverImage) Crop(rect image.Rectangle) (Cover, error) {
	if rect.Empty() || !rect.In(c.pixels.Bounds()) || rect.Dx()*3 != rect.Dy()*2 {
		return Cover{}, errors.New(locales.LibraryInvalidCoverCrop())
	}
	data, err := encodeCover(c.pixels.SubImage(rect))
	if err != nil {
		return Cover{}, err
	}
	if c.original != nil && rect == c.pixels.Bounds() && len(c.original) <= len(data) {
		data = c.original
	}
	return NewCover(data)
}

func encodeCover(src image.Image) ([]byte, error) {
	if src.Bounds().Dx() > MaxCoverWidth || src.Bounds().Dy() > maxCoverHeight {
		src = imaging.Fit(src, MaxCoverWidth, maxCoverHeight, imaging.Lanczos)
	}
	// Match the white background in the crop preview for transparent pixels.
	page := imaging.New(src.Bounds().Dx(), src.Bounds().Dy(), color.White)
	draw.Draw(page, page.Bounds(), src, src.Bounds().Min, draw.Over)
	var out bytes.Buffer
	err := imaging.Encode(&out, page, imaging.JPEG, imaging.JPEGQuality(90))
	return out.Bytes(), err
}
