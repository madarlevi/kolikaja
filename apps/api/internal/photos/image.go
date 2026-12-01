// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

// Package photos implements user photos of meals (docs/DECISIONS.md T-71): direct upload,
// processing into metadata-free JPEG variants stored in the data volume, serving them after the
// membership check, community review (trial, votes, approval), the bad-photo streak with its
// automatic upload block, and the per-viewer cover of a meal.
package photos

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"

	"golang.org/x/image/draw"
	"golang.org/x/image/webp"
	"golang.org/x/sync/semaphore"
)

// Content types accepted for upload (checked by magic bytes, never by the client's declaration).
const (
	TypeJPEG = "image/jpeg"
	TypePNG  = "image/png"
	TypeWebP = "image/webp"
)

// Limits of the pipeline (contract createPhotoUpload; database checks of migration 0010).
const (
	maxPixels   = 40_000_000
	maxSide     = 20_000
	jpegQuality = 82
)

// Variant is a stored size: the longest edge in pixels (never upscaled).
type Variant struct {
	Name     string
	LongSide int
}

// Variants in the order they are produced (each from the previous one).
var Variants = []Variant{{"large", 2048}, {"medium", 1080}, {"thumb", 400}}

// ValidVariant reports whether name is a stored variant.
func ValidVariant(name string) bool {
	for _, v := range Variants {
		if v.Name == name {
			return true
		}
	}
	return false
}

var (
	// ErrUnsupported: the bytes are not a JPEG, PNG or WebP image.
	ErrUnsupported = errors.New("photos: unsupported image type")
	// ErrRejected: unreadable, malformed or too large (pixels) image.
	ErrRejected = errors.New("photos: image rejected")
)

// Sniff returns the content type from the magic bytes, or "".
func Sniff(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF:
		return TypeJPEG
	case len(b) >= 8 && bytes.Equal(b[:8], []byte{0x89, 'P', 'N', 'G', '\r', '\n', 0x1A, '\n'}):
		return TypePNG
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return TypeWebP
	}
	return ""
}

// Processed is the result of the pipeline.
type Processed struct {
	ContentType string
	// Width and Height of the large variant (upright).
	Width, Height int
	// Files are the encoded JPEG variants by name.
	Files map[string][]byte
}

// Size returns the total stored size.
func (p Processed) Size() int64 {
	var n int64
	for _, b := range p.Files {
		n += int64(len(b))
	}
	return n
}

// Processor decodes, orients, scales and re-encodes images. Decoding needs memory in
// proportion to the pixel count, so concurrent decodes share a memory budget: a 40-megapixel
// 8-bit image takes half of it, a 16-bit PNG of that size all of it.
type Processor struct {
	budget *semaphore.Weighted
	limit  int64
}

const decodeBudget = 2 * maxPixels * 4

// NewProcessor returns a processor with the default memory budget.
func NewProcessor() *Processor {
	return &Processor{budget: semaphore.NewWeighted(decodeBudget), limit: decodeBudget}
}

func decodeConfig(data []byte, contentType string) (image.Config, error) {
	r := bytes.NewReader(data)
	switch contentType {
	case TypeJPEG:
		return jpeg.DecodeConfig(r)
	case TypePNG:
		return png.DecodeConfig(r)
	case TypeWebP:
		return webp.DecodeConfig(r)
	}
	return image.Config{}, ErrUnsupported
}

func decode(data []byte, contentType string) (image.Image, error) {
	r := bytes.NewReader(data)
	switch contentType {
	case TypeJPEG:
		return jpeg.Decode(r)
	case TypePNG:
		return png.Decode(r)
	case TypeWebP:
		return webp.Decode(r)
	}
	return nil, ErrUnsupported
}

// bytesPerPixel estimates the decoded size per pixel.
func bytesPerPixel(m color.Model) int64 {
	switch m {
	case color.RGBA64Model, color.NRGBA64Model:
		return 8
	case color.Gray16Model:
		return 2
	}
	return 4
}

// Process checks and converts data (already sniffed as contentType). The header is read first,
// so oversized images are rejected before any pixel is decoded (decompression bombs).
func (p *Processor) Process(ctx context.Context, data []byte, contentType string) (Processed, error) {
	if Sniff(data) != contentType || contentType == "" {
		return Processed{}, ErrUnsupported
	}
	cfg, err := decodeConfig(data, contentType)
	if err != nil {
		return Processed{}, ErrRejected
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > maxSide || cfg.Height > maxSide ||
		int64(cfg.Width)*int64(cfg.Height) > maxPixels {
		return Processed{}, ErrRejected
	}
	weight := int64(cfg.Width) * int64(cfg.Height) * bytesPerPixel(cfg.ColorModel)
	if weight > p.limit {
		weight = p.limit
	}
	large, err := p.decodeScaled(ctx, data, contentType, cfg, weight)
	if err != nil {
		return Processed{}, err
	}
	out := Processed{ContentType: contentType, Width: large.Bounds().Dx(), Height: large.Bounds().Dy(), Files: map[string][]byte{}}
	img := large
	for i, v := range Variants {
		if i > 0 {
			img = scale(img, v.LongSide)
		}
		var buf bytes.Buffer
		// Encoding writes only the pixels: no EXIF, GPS, XMP or ICC data survive.
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
			return Processed{}, err
		}
		out.Files[v.Name] = buf.Bytes()
	}
	return out, nil
}

// decodeScaled decodes within the memory budget and returns the upright largest variant; the
// decoded source is released (with its share of the budget) before the smaller variants are made.
func (p *Processor) decodeScaled(ctx context.Context, data []byte, contentType string, cfg image.Config, weight int64) (*image.RGBA, error) {
	if err := p.budget.Acquire(ctx, weight); err != nil {
		return nil, err
	}
	defer p.budget.Release(weight)
	src, err := decode(data, contentType)
	if err != nil {
		return nil, ErrRejected
	}
	if b := src.Bounds(); b.Dx() != cfg.Width || b.Dy() != cfg.Height {
		return nil, ErrRejected
	}
	orientation := 1
	if contentType == TypeJPEG {
		orientation = exifOrientation(data)
	}
	return orient(scale(src, Variants[0].LongSide), orientation), nil
}

// fit returns the size of a w×h image scaled to longSide on its longest edge (never larger).
func fit(w, h, longSide int) (int, int) {
	if w <= longSide && h <= longSide {
		return w, h
	}
	if w >= h {
		nh := (h*longSide + w/2) / w
		return longSide, max(nh, 1)
	}
	nw := (w*longSide + h/2) / h
	return max(nw, 1), longSide
}

// scale draws src onto a white RGBA canvas (transparent pixels become white, as in JPEG) at
// the fitted size, with the Catmull-Rom filter when it shrinks.
func scale(src image.Image, longSide int) *image.RGBA {
	b := src.Bounds()
	w, h := fit(b.Dx(), b.Dy(), longSide)
	dst := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	if w == b.Dx() && h == b.Dy() {
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
		return dst
	}
	draw.CatmullRom.Scale(dst, dst.Bounds(), src, b, draw.Over, nil)
	return dst
}

// orient applies an EXIF orientation (1–8) so that the image is upright.
func orient(src *image.RGBA, o int) *image.RGBA {
	if o < 2 || o > 8 {
		return src
	}
	w, h := src.Bounds().Dx(), src.Bounds().Dy()
	dw, dh := w, h
	if o >= 5 {
		dw, dh = h, w
	}
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			var dx, dy int
			switch o {
			case 2: // mirrored horizontally
				dx, dy = w-1-x, y
			case 3: // rotated 180°
				dx, dy = w-1-x, h-1-y
			case 4: // mirrored vertically
				dx, dy = x, h-1-y
			case 5: // transposed
				dx, dy = y, x
			case 6: // needs a 90° clockwise turn
				dx, dy = h-1-y, x
			case 7: // transversed
				dx, dy = h-1-y, w-1-x
			case 8: // needs a 90° counter-clockwise turn
				dx, dy = y, w-1-x
			}
			si := src.PixOffset(x+src.Rect.Min.X, y+src.Rect.Min.Y)
			di := dst.PixOffset(dx, dy)
			copy(dst.Pix[di:di+4], src.Pix[si:si+4])
		}
	}
	return dst
}
