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
	"encoding/binary"
	"errors"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"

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
// proportion to the pixel count, so concurrent decodes share a memory budget (T-72): each
// image is weighted by an upper bound of what decoding and scaling it allocates (estimate),
// and an image whose weight alone exceeds the budget is rejected instead of waiting forever.
type Processor struct {
	budget *semaphore.Weighted
	limit  int64
}

// DefaultDecodeBudget is the default memory budget of concurrent decodes (PHOTO_DECODE_MEMORY_MB).
const DefaultDecodeBudget = 256 << 20

// NewProcessor returns a processor with the given memory budget in bytes (the default when
// budget is not positive).
func NewProcessor(budget int64) *Processor {
	if budget <= 0 {
		budget = DefaultDecodeBudget
	}
	return &Processor{budget: semaphore.NewWeighted(budget), limit: budget}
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
	weight, err := estimate(data, contentType, cfg)
	if err != nil {
		return Processed{}, err
	}
	if weight > p.limit {
		return Processed{}, ErrRejected
	}
	large, kept, err := p.decodeScaled(ctx, data, contentType, cfg, weight)
	if err != nil {
		return Processed{}, err
	}
	// The part of the budget that covers the large variant, the smaller variants and the encoded
	// files is held until encoding is done.
	defer p.budget.Release(kept)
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

// decodeScaled decodes within the memory budget and returns the upright largest variant. When the
// decoded source is no longer needed, the budget is released except for kept bytes (twice the
// large variant), which the caller releases after encoding.
func (p *Processor) decodeScaled(ctx context.Context, data []byte, contentType string, cfg image.Config, weight int64) (*image.RGBA, int64, error) {
	if err := p.budget.Acquire(ctx, weight); err != nil {
		return nil, 0, err
	}
	lw, lh := fit(cfg.Width, cfg.Height, Variants[0].LongSide)
	kept := min(2*int64(lw)*int64(lh)*4, weight)
	large, err := decodeLarge(data, contentType, cfg)
	if err != nil {
		p.budget.Release(weight)
		return nil, 0, err
	}
	p.budget.Release(weight - kept)
	return large, kept, nil
}

func decodeLarge(data []byte, contentType string, cfg image.Config) (*image.RGBA, error) {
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

// estimate returns an upper bound of the bytes that decoding and scaling the image to the large
// variant allocate (T-72): the decoded pixels as the Go decoders store them, the large variant and
// its upright copy, and the resampler's row buffers. Headers the estimate cannot read are rejected.
func estimate(data []byte, contentType string, cfg image.Config) (int64, error) {
	w, h := int64(cfg.Width), int64(cfg.Height)
	var decoded int64
	switch contentType {
	case TypeJPEG:
		info, ok := parseJPEG(data)
		if !ok {
			return 0, ErrRejected
		}
		decoded = info.decodeBytes(w, h)
	case TypePNG:
		b, ok := pngBytes(data, w, h)
		if !ok {
			return 0, ErrRejected
		}
		decoded = b
	case TypeWebP:
		b, ok := webpBytes(data, w, h)
		if !ok {
			return 0, ErrRejected
		}
		decoded = b
	default:
		return 0, ErrUnsupported
	}
	lw, lh := fit(cfg.Width, cfg.Height, Variants[0].LongSide)
	large := int64(lw) * int64(lh) * 4
	rows := w*4 + int64(lw)*4*4*3 // one source row, one horizontal and two vertical accumulator rows
	const slack = 1 << 20         // decoder tables, Huffman state, zlib window, small buffers
	return decoded + 2*large + rows + slack, nil
}

// pngBytes bounds what image/png allocates. The PNG standard puts IHDR first; image/png also
// skips unknown chunks before it, which this check refuses, so the IHDR read here is always the
// one the decoder uses. Paletted images take 1 byte per pixel, 16-bit ones 8 (RGBA64, or NRGBA64
// with transparency), everything else at most 4 (NRGBA when a tRNS chunk adds transparency to
// grey or RGB). Interlaced images are decoded pass by pass and merged: at most twice the image.
func pngBytes(data []byte, w, h int64) (int64, bool) {
	if len(data) < 33 || string(data[12:16]) != "IHDR" {
		return 0, false
	}
	depth, colorType, interlace := data[24], data[25], data[28]
	bpp := int64(4)
	switch {
	case depth == 16:
		bpp = 8
	case colorType == 3:
		bpp = 1
	}
	b := w * h * bpp
	if interlace != 0 {
		b *= 2
	}
	return b, true
}

// Per Huffman group, image/webp's VP8L decoder (x/image v0.48.0, decodeHuffmanGroups) allocates
// five trees of about 56 KiB in all; there is at most one group per 4×4 block of the entropy
// image, and in practice no more than vp8lMaxGroups (T-72, from the security review).
const (
	vp8lGroupBytes = 56 << 10
	vp8lMaxGroups  = 2600
)

// webpBytes bounds what image/webp allocates. It walks the RIFF chunks like the decoder (bounded)
// up to the image data: plain lossy ("VP8 ") is YCbCr 4:2:0 in whole macroblocks; an ALPH chunk
// adds an alpha plane, and a losslessly compressed one (or a lossless "VP8L" image) the VP8L
// decoder's ARGB buffers (8 bytes per pixel with the color-indexing copy) and Huffman groups.
func webpBytes(data []byte, w, h int64) (int64, bool) {
	pw, ph := (w+15)&^15, (h+15)&^15
	huffman := min(((w+3)/4)*((h+3)/4), vp8lMaxGroups) * vp8lGroupBytes
	var alpha, alphaLossless bool
	n := int64(len(data))
	for i, chunks := int64(12), 0; i+8 <= n && chunks < 64; chunks++ {
		fcc := string(data[i : i+4])
		size := int64(binary.LittleEndian.Uint32(data[i+4 : i+8]))
		if i+8+size > n {
			return 0, false
		}
		switch fcc {
		case "VP8 ":
			b := 2 * pw * ph
			if alpha {
				b += w * h
			}
			if alphaLossless {
				b += 8*w*h + huffman
			}
			return b, true
		case "VP8L":
			return 8*pw*ph + huffman, true
		case "ALPH":
			alpha = true
			alphaLossless = size > 0 && data[i+8]&0x03 == 1
		}
		i += 8 + size + size&1
	}
	return 0, false
}

// jpegInfo is what the memory estimate needs from a JPEG header.
type jpegInfo struct {
	progressive bool
	comps       [][3]byte // id, horizontal and vertical sampling factor
}

// parseJPEG reads the markers up to the first scan. It reports false for malformed headers
// and for more than one frame header (which the decoder rejects as well).
func parseJPEG(data []byte) (jpegInfo, bool) {
	var info jpegInfo
	frames := 0
	for i := 2; i+4 <= len(data); {
		if data[i] != 0xFF {
			return info, false
		}
		m := data[i+1]
		switch {
		case m == 0xFF: // fill byte
			i++
			continue
		case m == 0xD8 || m == 0x01 || (m >= 0xD0 && m <= 0xD7):
			i += 2
			continue
		case m == 0xD9 || m == 0xDA: // end of image, start of scan
			return info, frames == 1
		}
		n := int(data[i+2])<<8 | int(data[i+3])
		if n < 2 || i+2+n > len(data) {
			return info, false
		}
		if m == 0xC0 || m == 0xC1 || m == 0xC2 {
			frames++
			if !info.frame(data[i+4:i+2+n], m == 0xC2) {
				return info, false
			}
		}
		i += 2 + n
	}
	return info, false
}

// frame reads a frame header (SOF0, SOF1 or SOF2).
func (j *jpegInfo) frame(seg []byte, progressive bool) bool {
	if len(seg) < 6 {
		return false
	}
	nc := int(seg[5])
	if nc < 1 || nc > 4 || len(seg) < 6+3*nc {
		return false
	}
	j.progressive = progressive
	j.comps = j.comps[:0]
	for c := 0; c < nc; c++ {
		f := seg[6+3*c : 9+3*c]
		hs, vs := f[1]>>4, f[1]&0x0F
		if hs < 1 || hs > 4 || vs < 1 || vs > 4 {
			return false
		}
		j.comps = append(j.comps, [3]byte{f[0], hs, vs})
	}
	return true
}

// decodeBytes bounds what image/jpeg allocates for a w×h image: the component planes (counted as
// if every component had the largest sampling factors, which also covers the decoder's 4:4:4
// fallback for unusual subsampling), 256 bytes of coefficients per 8×8 block of each component
// for a progressive image, and a conversion image of 4 bytes per pixel for 3 components (RGB
// JPEGs become RGBA; whether the decoder treats one as RGB depends on markers that may follow the
// frame header, so it is always counted) and 4 components (CMYK).
func (j jpegInfo) decodeBytes(w, h int64) int64 {
	hmax, vmax := int64(1), int64(1)
	if len(j.comps) > 1 {
		for _, c := range j.comps {
			hmax, vmax = max(hmax, int64(c[1])), max(vmax, int64(c[2]))
		}
	}
	mxx := (w + 8*hmax - 1) / (8 * hmax)
	myy := (h + 8*vmax - 1) / (8 * vmax)
	nc := int64(len(j.comps))
	total := nc * 64 * mxx * hmax * myy * vmax
	if j.progressive {
		var blocks int64
		for _, c := range j.comps {
			hs, vs := int64(c[1]), int64(c[2])
			if nc == 1 {
				hs, vs = 1, 1
			}
			blocks += mxx * myy * hs * vs
		}
		total += 256 * blocks
	}
	if nc >= 3 {
		total += 4 * w * h
	}
	return total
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

// scale returns src on a white RGBA canvas (transparent pixels become white, as in JPEG) at the
// fitted size.
func scale(src image.Image, longSide int) *image.RGBA {
	b := src.Bounds()
	w, h := fit(b.Dx(), b.Dy(), longSide)
	return resample(src, w, h)
}

// span is how one source row or column is shared between at most two destination rows or
// columns (i and i+1) when shrinking.
type span struct {
	i      int
	w0, w1 float32
}

// spans maps n source cells onto m ≤ n destination cells by area, and returns the total weight
// each destination cell receives (1 up to rounding).
func spans(n, m int) ([]span, []float32) {
	out := make([]span, n)
	totals := make([]float32, m)
	f := float64(m) / float64(n)
	for s := 0; s < n; s++ {
		start, end := float64(s)*f, float64(s+1)*f
		i := min(int(start), m-1)
		sp := span{i: i}
		if end <= float64(i+1) || i == m-1 {
			sp.w0 = float32(min(end, float64(m)) - start)
		} else {
			sp.w0 = float32(float64(i+1) - start)
			sp.w1 = float32(end - float64(i+1))
		}
		totals[i] += sp.w0
		if sp.w1 > 0 {
			totals[i+1] += sp.w1
		}
		out[s] = sp
	}
	return out, totals
}

// resample shrinks src to dw×dh (never larger than src) by area averaging, one source row at a
// time: besides the result it needs only a source row and three accumulator rows, so its memory
// use is small and known in advance (T-72), unlike a kernel scaler's full intermediate image.
// The result is composited over white.
func resample(src image.Image, dw, dh int) *image.RGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	dst := image.NewRGBA(image.Rect(0, 0, dw, dh))
	if dw == sw && dh == sh {
		draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
		draw.Draw(dst, dst.Bounds(), src, b.Min, draw.Over)
		return dst
	}
	cols, colW := spans(sw, dw)
	rows, rowW := spans(sh, dh)
	row := image.NewRGBA(image.Rect(0, 0, sw, 1))
	hrow := make([]float32, dw*4)
	acc := [2][]float32{make([]float32, dw*4), make([]float32, dw*4)}
	next := 0 // the first destination row not written yet
	for y := 0; y < sh; y++ {
		r := rows[y]
		for ; next < r.i; next++ {
			flushRow(dst, acc[next&1], next, rowW[next], colW)
		}
		draw.Draw(row, row.Bounds(), src, image.Pt(b.Min.X, b.Min.Y+y), draw.Src)
		addRow(hrow, row.Pix, cols)
		a0 := acc[r.i&1]
		for k, v := range hrow {
			a0[k] += v * r.w0
		}
		if r.w1 > 0 {
			a1 := acc[(r.i+1)&1]
			for k, v := range hrow {
				a1[k] += v * r.w1
			}
		}
	}
	for ; next < dh; next++ {
		flushRow(dst, acc[next&1], next, rowW[next], colW)
	}
	return dst
}

// addRow averages one premultiplied RGBA source row horizontally into hrow.
func addRow(hrow []float32, px []uint8, cols []span) {
	clear(hrow)
	for x, c := range cols {
		p := px[4*x : 4*x+4 : 4*x+4]
		v0, v1, v2, v3 := float32(p[0]), float32(p[1]), float32(p[2]), float32(p[3])
		d := hrow[4*c.i : 4*c.i+4 : 4*c.i+4]
		d[0] += v0 * c.w0
		d[1] += v1 * c.w0
		d[2] += v2 * c.w0
		d[3] += v3 * c.w0
		if c.w1 > 0 {
			e := hrow[4*c.i+4 : 4*c.i+8 : 4*c.i+8]
			e[0] += v0 * c.w1
			e[1] += v1 * c.w1
			e[2] += v2 * c.w1
			e[3] += v3 * c.w1
		}
	}
}

// flushRow writes destination row y from its accumulator (premultiplied color over white) and
// clears the accumulator for reuse.
func flushRow(dst *image.RGBA, a []float32, y int, rowWeight float32, colW []float32) {
	o := dst.PixOffset(0, y)
	for x := range colW {
		k := 1 / (rowWeight * colW[x])
		r, g, bl, al := a[4*x]*k, a[4*x+1]*k, a[4*x+2]*k, a[4*x+3]*k
		dst.Pix[o+4*x] = clamp8(r + 255 - al)
		dst.Pix[o+4*x+1] = clamp8(g + 255 - al)
		dst.Pix[o+4*x+2] = clamp8(bl + 255 - al)
		dst.Pix[o+4*x+3] = 255
	}
	clear(a)
}

func clamp8(v float32) uint8 {
	switch {
	case v <= 0:
		return 0
	case v >= 255:
		return 255
	}
	return uint8(v + 0.5)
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
