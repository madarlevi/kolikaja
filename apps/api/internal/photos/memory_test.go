// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 madarlevi

package photos

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/color"
	"image/color/palette"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The testdata JPEGs are synthetic gradients (2400×1600) saved as progressive JPEGs with Pillow,
// one YCbCr 4:4:4 and one CMYK: the formats with the largest decoder allocations per pixel.
func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name)) // #nosec G304 -- fixed fixture names of this test
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// xImageWebP reads a WebP test file of the golang.org/x/image module (BSD-3-Clause, part of the
// module download), so no third-party file is copied into this repository. It returns nil (and
// the WebP cases are skipped) when the module directory is not available.
func xImageWebP(t *testing.T, name string) []byte {
	t.Helper()
	out, err := exec.CommandContext(t.Context(), "go", "list", "-m", "-f", "{{.Dir}}", "golang.org/x/image").Output() // #nosec G204 -- constant arguments
	if err != nil || strings.TrimSpace(string(out)) == "" {
		t.Logf("golang.org/x/image module directory not available: %v", err)
		return nil
	}
	b, err := os.ReadFile(filepath.Join(strings.TrimSpace(string(out)), "testdata", name)) // #nosec G304 -- fixed names in the module cache
	if err != nil {
		t.Logf("x/image test file %s not available: %v", name, err)
		return nil
	}
	return b
}

func encodePNGImage(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodeJPEGImage(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// rgbIDs renames the three components of a Go-encoded JPEG to 'R', 'G', 'B' in the frame and
// scan headers, which makes image/jpeg treat the image as RGB (and convert it to RGBA).
func rgbIDs(t *testing.T, b []byte) []byte {
	t.Helper()
	out := bytes.Clone(b)
	ids := map[byte]byte{1: 'R', 2: 'G', 3: 'B'}
	for i := 2; i+4 <= len(out); {
		m := out[i+1]
		n := int(out[i+2])<<8 | int(out[i+3])
		switch m {
		case 0xC0:
			for c := 0; c < 3; c++ {
				out[i+4+6+3*c] = ids[out[i+4+6+3*c]]
			}
		case 0xDA:
			for c := 0; c < int(out[i+4]); c++ {
				out[i+5+2*c] = ids[out[i+5+2*c]]
			}
			return out
		}
		i += 2 + n
	}
	t.Fatal("no scan header")
	return nil
}

// withAdobe inserts an APP14 "Adobe" segment with the given color transform after SOI.
func withAdobe(b []byte, transform byte) []byte {
	seg := []byte{0xFF, 0xEE, 0x00, 0x0E, 'A', 'd', 'o', 'b', 'e', 0, 100, 0, 0, 0, 0, transform}
	return append(append(append([]byte{}, b[:2]...), seg...), b[2:]...)
}

func pngChunk(typ string, data []byte) []byte {
	var b bytes.Buffer
	_ = binary.Write(&b, binary.BigEndian, uint32(len(data))) // #nosec G115 -- small test data
	b.WriteString(typ)
	b.Write(data)
	crc := crc32.NewIEEE()
	_, _ = crc.Write([]byte(typ))
	_, _ = crc.Write(data)
	_ = binary.Write(&b, binary.BigEndian, crc.Sum32())
	return b.Bytes()
}

// pngHeader is a PNG signature and IHDR (no image data: enough for DecodeConfig and the estimate).
func pngHeader(w, h uint32, depth, colorType, interlace byte, before ...[]byte) []byte {
	ihdr := make([]byte, 13)
	binary.BigEndian.PutUint32(ihdr[0:], w)
	binary.BigEndian.PutUint32(ihdr[4:], h)
	ihdr[8], ihdr[9], ihdr[12] = depth, colorType, interlace
	out := []byte("\x89PNG\r\n\x1a\n")
	for _, c := range before {
		out = append(out, c...)
	}
	out = append(out, pngChunk("IHDR", ihdr)...)
	if colorType == 3 {
		// For paletted images image/png reads on to the image data (a tRNS chunk may follow PLTE).
		out = append(out, pngChunk("PLTE", []byte{0, 0, 0, 255, 255, 255})...)
		out = append(out, pngChunk("IDAT", nil)...)
	}
	return out
}

// TestDecodeMemoryWithinEstimate checks that the memory weight of an image is an upper bound of
// what decoding and scaling it allocate (T-72). TotalAlloc counts every allocation, so it is at
// least the peak heap growth. The test is not parallel, so no other test allocates meanwhile.
func TestDecodeMemoryWithinEstimate(t *testing.T) {
	gray := image.NewGray(image.Rect(0, 0, 1800, 1200))
	for i := range gray.Pix {
		gray.Pix[i] = uint8(i * 7)
	}
	paletted := image.NewPaletted(image.Rect(0, 0, 1800, 1200), palette.Plan9)
	for i := range paletted.Pix {
		paletted.Pix[i] = uint8(i / 3)
	}
	deep := image.NewNRGBA64(image.Rect(0, 0, 1200, 900))
	for i := range deep.Pix {
		deep.Pix[i] = uint8(i * 13)
	}
	ycc := encodeJPEGImage(t, testImage(1600, 1200))
	cases := []struct {
		name string
		data []byte
		ct   string
	}{
		{"progressive YCbCr 4:4:4", readFixture(t, "progressive444.jpg"), TypeJPEG},
		{"progressive CMYK", readFixture(t, "progressive-cmyk.jpg"), TypeJPEG},
		{"baseline JPEG", encodeJPEG(t, testImage(3000, 2000)), TypeJPEG},
		{"grey JPEG", encodeJPEGImage(t, gray), TypeJPEG},
		{"RGB component ids", rgbIDs(t, ycc), TypeJPEG},
		{"Adobe transform 0", withAdobe(ycc, 0), TypeJPEG},
		{"PNG", encodePNG(t, testImage(2500, 1500)), TypePNG},
		{"grey PNG", encodePNGImage(t, gray), TypePNG},
		{"paletted PNG", encodePNGImage(t, paletted), TypePNG},
		{"16-bit PNG", encodePNGImage(t, deep), TypePNG},
		{"WebP lossy", xImageWebP(t, "yellow_rose.lossy.webp"), TypeWebP},
		{"WebP lossy with alpha", xImageWebP(t, "yellow_rose.lossy-with-alpha.webp"), TypeWebP},
		{"WebP lossless", xImageWebP(t, "yellow_rose.lossless.webp"), TypeWebP},
		{"WebP lossless with alpha", xImageWebP(t, "gopher-doc.with-alpha.lossless.webp"), TypeWebP},
		{"WebP lossless, large", xImageWebP(t, "blue-purple-pink-large.lossless.webp"), TypeWebP},
	}
	for _, c := range cases {
		if c.data == nil {
			t.Logf("%s: skipped", c.name)
			continue
		}
		cfg, err := decodeConfig(c.data, c.ct)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		weight, err := estimate(c.data, c.ct, cfg)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var before, after runtime.MemStats
		runtime.GC()
		runtime.ReadMemStats(&before)
		img, err := decodeLarge(c.data, c.ct, cfg)
		runtime.ReadMemStats(&after)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		runtime.KeepAlive(img)
		alloc, est := float64(after.TotalAlloc-before.TotalAlloc), float64(weight)
		t.Logf("%s (%dx%d): allocated %.1f MiB, estimated %.1f MiB", c.name, cfg.Width, cfg.Height, alloc/(1<<20), est/(1<<20))
		if alloc > est {
			t.Errorf("%s: allocated %.0f bytes, more than the estimate %.0f", c.name, alloc, est)
		}
	}
}

func TestEstimateHeaders(t *testing.T) {
	const w, h = 1000, 800
	cfgOf := func(data []byte) image.Config {
		t.Helper()
		cfg, err := png.DecodeConfig(bytes.NewReader(data))
		if err != nil {
			t.Fatal(err)
		}
		return cfg
	}
	base := func(bpp int64) int64 {
		lw, lh := fit(w, h, Variants[0].LongSide)
		return w*h*bpp + 2*int64(lw)*int64(lh)*4 + w*4 + int64(lw)*48 + 1<<20
	}
	for name, c := range map[string]struct {
		data []byte
		want int64
	}{
		"8-bit RGBA":              {pngHeader(w, h, 8, 6, 0), base(4)},
		"16-bit RGB, interlaced":  {pngHeader(w, h, 16, 2, 1), base(16)},
		"paletted":                {pngHeader(w, h, 8, 3, 0), base(1)},
		"1-bit grey (tRNS-proof)": {pngHeader(w, h, 1, 0, 0), base(4)},
	} {
		got, err := estimate(c.data, TypePNG, cfgOf(c.data))
		if err != nil || got != c.want {
			t.Errorf("%s: %d, %v; want %d", name, got, err, c.want)
		}
	}
	// image/png skips unknown chunks before IHDR; the estimate refuses such files (IHDR first).
	odd := pngHeader(w, h, 16, 2, 1, pngChunk("abCd", bytes.Repeat([]byte{1}, 9)))
	if _, err := estimate(odd, TypePNG, cfgOf(odd)); !errors.Is(err, ErrRejected) {
		t.Errorf("chunk before IHDR: %v", err)
	}
	if _, err := NewProcessor(0).Process(context.Background(), odd, TypePNG); !errors.Is(err, ErrRejected) {
		t.Errorf("chunk before IHDR, Process: %v", err)
	}
	// JPEG: three components always count the RGBA conversion; the progressive term is added.
	// Go encodes YCbCr as 4:2:0: a 64×64 image has 64 Y blocks and 16 each of Cb and Cr; the
	// planes are counted as if all were 4:4:4.
	ycc := encodeJPEGImage(t, testImage(64, 64))
	info, _ := parseJPEG(ycc)
	if got, want := info.decodeBytes(64, 64), int64(3*64*64+4*64*64); got != want {
		t.Errorf("baseline 64×64: %d, want %d", got, want)
	}
	info.progressive = true
	if got, want := info.decodeBytes(64, 64), int64(3*64*64+4*64*64+256*96); got != want {
		t.Errorf("progressive: %d, want %d", got, want)
	}
	// WebP: the Huffman groups of VP8L data are counted whatever the pixel count (capped).
	lossless := xImageWebP(t, "yellow_rose.lossless.webp")
	if lossless == nil {
		return
	}
	cfg, err := decodeConfig(lossless, TypeWebP)
	if err != nil {
		t.Fatal(err)
	}
	got, _ := webpBytes(lossless, int64(cfg.Width), int64(cfg.Height))
	groups := min(int64((cfg.Width+3)/4)*int64((cfg.Height+3)/4), vp8lMaxGroups)
	if got < groups*vp8lGroupBytes {
		t.Errorf("lossless WebP: %d, below the Huffman groups %d", got, groups*vp8lGroupBytes)
	}
	if _, ok := webpBytes(append(bytes.Clone(lossless[:12]), "VP8L\xff\xff\xff\x7f"...), 10, 10); ok {
		t.Error("chunk larger than the file accepted")
	}
}

func TestProcessRejectsOverBudget(t *testing.T) {
	// A progressive CMYK image of 3.8 megapixels needs about 100 MiB, more than this whole budget:
	// it is refused at once instead of waiting for budget that can never be free.
	p := NewProcessor(64 << 20)
	if _, err := p.Process(context.Background(), readFixture(t, "progressive-cmyk.jpg"), TypeJPEG); !errors.Is(err, ErrRejected) {
		t.Fatalf("err = %v, want ErrRejected", err)
	}
	// The same budget is enough for an ordinary photo, and all of it is free again afterwards.
	if _, err := p.Process(context.Background(), encodeJPEG(t, testImage(1600, 1200)), TypeJPEG); err != nil {
		t.Fatal(err)
	}
	if !p.budget.TryAcquire(64 << 20) {
		t.Error("budget not fully released after processing")
	}
}

func TestResampleAveragesByArea(t *testing.T) {
	// A 4×2 image of two color halves shrinks to 2×1 with each half kept.
	src := image.NewRGBA(image.Rect(0, 0, 4, 2))
	for y := 0; y < 2; y++ {
		for x := 0; x < 4; x++ {
			c := color.RGBA{200, 0, 0, 255}
			if x >= 2 {
				c = color.RGBA{0, 0, 100, 255}
			}
			src.SetRGBA(x, y, c)
		}
	}
	dst := resample(src, 2, 1)
	if got := dst.RGBAAt(0, 0); got != (color.RGBA{200, 0, 0, 255}) {
		t.Errorf("left = %v", got)
	}
	if got := dst.RGBAAt(1, 0); got != (color.RGBA{0, 0, 100, 255}) {
		t.Errorf("right = %v", got)
	}
	// 3 → 2 columns: the middle column is shared half and half.
	odd := image.NewRGBA(image.Rect(0, 0, 3, 1))
	odd.SetRGBA(0, 0, color.RGBA{0, 0, 0, 255})
	odd.SetRGBA(1, 0, color.RGBA{90, 90, 90, 255})
	odd.SetRGBA(2, 0, color.RGBA{180, 180, 180, 255})
	two := resample(odd, 2, 1)
	if l, r := two.RGBAAt(0, 0).R, two.RGBAAt(1, 0).R; l != 30 || r != 150 {
		t.Errorf("3→2 = %d, %d; want 30, 150", l, r)
	}
	// Transparent pixels become white, half-transparent ones a mix with white.
	trans := image.NewNRGBA(image.Rect(0, 0, 2, 2))
	trans.SetNRGBA(0, 0, color.NRGBA{0, 0, 0, 128})
	one := resample(trans, 1, 1).RGBAAt(0, 0)
	if one.A != 255 || one.R < 220 || one.R > 228 {
		t.Errorf("transparency over white = %v", one)
	}
}

func TestScaleEdgeSizes(t *testing.T) {
	for _, c := range []struct{ w, h, ww, wh int }{
		{1, 5000, 1, 2048},
		{5000, 1, 2048, 1},
		{2048, 2048, 2048, 2048},
		{2049, 1, 2048, 1},
		{1, 1, 1, 1},
		{4097, 3, 2048, 1},
	} {
		src := image.NewGray(image.Rect(0, 0, c.w, c.h))
		for i := range src.Pix {
			src.Pix[i] = 200
		}
		dst := scale(src, 2048)
		b := dst.Bounds()
		if b.Dx() != c.ww || b.Dy() != c.wh {
			t.Errorf("%dx%d → %v, want %dx%d", c.w, c.h, b, c.ww, c.wh)
			continue
		}
		if p := dst.RGBAAt(b.Dx()-1, b.Dy()-1); p.R != 200 || p.A != 255 {
			t.Errorf("%dx%d: last pixel %v", c.w, c.h, p)
		}
	}
}

func TestParseJPEGRejectsMalformedHeaders(t *testing.T) {
	good := encodeJPEG(t, testImage(16, 16))
	if _, ok := parseJPEG(good); !ok {
		t.Fatal("valid JPEG rejected")
	}
	for name, b := range map[string][]byte{
		"no frame":       {0xFF, 0xD8, 0xFF, 0xDA, 0x00, 0x02},
		"bad length":     {0xFF, 0xD8, 0xFF, 0xC0, 0x00, 0x01},
		"truncated":      good[:20],
		"not a marker":   {0xFF, 0xD8, 0x00, 0x00, 0x00, 0x00},
		"zero sampling":  {0xFF, 0xD8, 0xFF, 0xC0, 0x00, 0x0B, 8, 0, 8, 0, 8, 1, 1, 0x00, 0, 0xFF, 0xDA},
		"two components": {0xFF, 0xD8, 0xFF, 0xC0, 0x00, 0x08, 8, 0, 8, 0, 8, 2, 0xFF, 0xDA},
	} {
		if _, ok := parseJPEG(b); ok {
			t.Errorf("%s: accepted", name)
		}
	}
}
