package library

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func coverSource(t *testing.T, data []byte) *CoverImage {
	t.Helper()
	path := filepath.Join(t.TempDir(), "source")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	src, err := OpenCoverImage(path)
	if err != nil {
		t.Fatal(err)
	}
	return src
}

func croppedBytes(t *testing.T, src *CoverImage, rect image.Rectangle) []byte {
	t.Helper()
	cover, err := src.Crop(rect)
	if err != nil {
		t.Fatal(err)
	}
	data, err := cover.Bytes()
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestCoverSourceRejectsTinyOrIncompleteImage(t *testing.T) {
	path := filepath.Join(t.TempDir(), "cover.png")
	for _, tc := range []struct {
		width, height int
		truncated     bool
	}{{1, 4, false}, {4, 2, false}, {20, 30, true}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rect(0, 0, tc.width, tc.height))); err != nil {
			t.Fatal(err)
		}
		if tc.truncated {
			buf.Truncate(buf.Len() - 10)
		}
		if err := os.WriteFile(path, buf.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := OpenCoverImage(path); err == nil {
			t.Fatalf("accepted invalid source %+v", tc)
		}
	}
}

func TestCoverCropPixelsAndTransparency(t *testing.T) {
	src := image.NewNRGBA(image.Rect(0, 0, 140, 150))
	rect := image.Rect(7, 3, 103, 147)
	ink := color.NRGBA{R: 80, G: 33, B: 41, A: 139}
	draw.Draw(src, image.Rect(0, 0, 16, 16).Add(rect.Min), image.NewUniform(ink), image.Point{}, draw.Src)
	var buf bytes.Buffer
	if err := png.Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	photo := coverSource(t, buf.Bytes())
	for _, r := range []image.Rectangle{{}, src.Bounds(), rect.Add(image.Pt(-8, 0))} {
		if _, err := photo.Crop(r); err == nil {
			t.Fatalf("accepted invalid crop %v", r)
		}
	}
	data := croppedBytes(t, photo, rect)
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Size() != rect.Size() {
		t.Fatalf("expected a JPEG of the selected size: %v", err)
	}
	// The translucent square should start at the crop origin, blended on white.
	pixel := color.RGBAModel.Convert(img.At(2, 2)).(color.RGBA)
	if pixel.R < 156 || pixel.R > 164 || pixel.G < 130 || pixel.G > 138 || pixel.B < 134 || pixel.B > 142 {
		t.Fatalf("unexpected color at the crop origin: %v", pixel)
	}
	r, g, b, _ := img.At(48, 72).RGBA()
	if min(r, g, b) < 65000 {
		t.Fatal("JPEG did not composite transparency on white")
	}
}

func TestCoverCropFromFullResolution(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 1800, 2700))
	var buf bytes.Buffer
	if err := (&png.Encoder{CompressionLevel: png.NoCompression}).Encode(&buf, src); err != nil {
		t.Fatal(err)
	}
	photo := coverSource(t, buf.Bytes())
	if size := photo.Preview().Bounds().Size(); size != image.Pt(933, 1400) || photo.Size() != src.Bounds().Size() {
		t.Fatalf("preview %v, original %v", size, photo.Size())
	}
	data := croppedBytes(t, photo, src.Bounds())
	cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != 1600 || cfg.Height != 2400 || len(data) >= buf.Len() {
		t.Fatalf("unexpected result: %v, %d bytes, %v", cfg, len(data), err)
	}
}

func TestCoverJPEGOrientationAndOriginalReuse(t *testing.T) {
	src := image.NewGray(image.Rect(0, 0, 64, 96))
	for i := range src.Pix {
		src.Pix[i] = byte(i * i >> 5)
	}
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, src, &jpeg.Options{Quality: 10}); err != nil {
		t.Fatal(err)
	}
	photo := coverSource(t, buf.Bytes())
	if data := croppedBytes(t, photo, src.Bounds()); !bytes.Equal(data, buf.Bytes()) {
		t.Fatal("replaced a smaller JPEG when the selection did not change")
	}
	// Insert a JPEG APP1 block with just the EXIF Orientation tag (90° clockwise).
	data := []byte("\xff\xd8\xff\xe1\x00\x22Exif\x00\x00MM\x00\x2a\x00\x00\x00\x08" +
		"\x00\x01\x01\x12\x00\x03\x00\x00\x00\x01\x00\x06\x00\x00\x00\x00\x00\x00")
	photo = coverSource(t, append(data, buf.Bytes()[2:]...))
	if photo.Size() != image.Pt(96, 64) {
		t.Fatalf("wrong orientation: %v", photo.Size())
	}
	croppedBytes(t, photo, image.Rect(56, 0, 96, 60))
}

func TestStoredCoverRequiresProcessedSize(t *testing.T) {
	for _, size := range []image.Point{{MaxCoverWidth + 1, 30}, {20, maxCoverHeight + 1}} {
		var buf bytes.Buffer
		if err := png.Encode(&buf, image.NewGray(image.Rectangle{Max: size})); err != nil {
			t.Fatal(err)
		}
		if _, err := NewCover(buf.Bytes()); err == nil {
			t.Fatalf("accepted an oversized stored cover %v", size)
		}
	}
}
