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
	"image/jpeg"
	"image/png"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"
)

// testImage is w×h blue with a red block in the top-left quarter.
func testImage(w, h int) *image.RGBA {
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.RGBA{0, 0, 255, 255}
			if x < w/4 && y < h/4 {
				c = color.RGBA{255, 0, 0, 255}
			}
			img.Set(x, y, c)
		}
	}
	return img
}

func encodeJPEG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 95}); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func encodePNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withExif inserts an APP1 EXIF segment (big-endian TIFF, IFD0 with the orientation tag and an
// ImageDescription that stands in for private metadata such as GPS) after the JPEG's SOI marker.
func withExif(jpg []byte, orientation uint16, secret string) []byte {
	desc := append([]byte(secret), 0)
	tiff := []byte("MM\x00\x2a\x00\x00\x00\x08")
	entries := uint16(2)
	ifd := make([]byte, 2+int(entries)*12+4)
	binary.BigEndian.PutUint16(ifd[0:], entries)
	// 0x010E ImageDescription, ASCII, value after the IFD.
	e := ifd[2:]
	binary.BigEndian.PutUint16(e[0:], 0x010E)
	binary.BigEndian.PutUint16(e[2:], 2)
	binary.BigEndian.PutUint32(e[4:], uint32(len(desc)))  // #nosec G115 -- small test fixture
	binary.BigEndian.PutUint32(e[8:], uint32(8+len(ifd))) // #nosec G115 -- small test fixture
	// 0x0112 Orientation, SHORT, count 1.
	e = ifd[14:]
	binary.BigEndian.PutUint16(e[0:], 0x0112)
	binary.BigEndian.PutUint16(e[2:], 3)
	binary.BigEndian.PutUint32(e[4:], 1)
	binary.BigEndian.PutUint16(e[8:], orientation)
	tiff = append(append(tiff, ifd...), desc...)
	payload := append([]byte("Exif\x00\x00"), tiff...)
	seg := []byte{0xFF, 0xE1, 0, 0}
	binary.BigEndian.PutUint16(seg[2:], uint16(len(payload)+2)) // #nosec G115 -- small test fixture
	seg = append(seg, payload...)
	out := append([]byte{}, jpg[:2]...)
	out = append(out, seg...)
	return append(out, jpg[2:]...)
}

// pngWithSize returns a valid small PNG whose header claims w×h (decompression-bomb shape).
func pngWithSize(t *testing.T, w, h uint32) []byte {
	t.Helper()
	b := encodePNG(t, testImage(4, 4))
	// Signature (8), IHDR length (4), "IHDR" (4), width, height ...
	binary.BigEndian.PutUint32(b[16:], w)
	binary.BigEndian.PutUint32(b[20:], h)
	binary.BigEndian.PutUint32(b[29:], crc32.ChecksumIEEE(b[12:29]))
	return b
}

// webp1x1 is a 1×1 lossless WebP image.
var webp1x1 = []byte{
	0x52, 0x49, 0x46, 0x46, 0x1a, 0x00, 0x00, 0x00, 0x57, 0x45, 0x42, 0x50, 0x56, 0x50, 0x38, 0x4c,
	0x0d, 0x00, 0x00, 0x00, 0x2f, 0x00, 0x00, 0x00, 0x10, 0x07, 0x10, 0x11, 0x11, 0x88, 0x88, 0xfe, 0x07, 0x00,
}

func decodeVariant(t *testing.T, b []byte) image.Image {
	t.Helper()
	if Sniff(b) != TypeJPEG {
		t.Fatal("variant is not a JPEG")
	}
	img, err := jpeg.Decode(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	return img
}

func TestSniff(t *testing.T) {
	cases := map[string][]byte{
		TypeJPEG: encodeJPEG(t, testImage(8, 8)),
		TypePNG:  encodePNG(t, testImage(8, 8)),
		TypeWebP: webp1x1,
		"":       []byte("GIF89a\x01\x00\x01\x00"),
	}
	for want, b := range cases {
		if got := Sniff(b); got != want {
			t.Errorf("Sniff = %q, want %q", got, want)
		}
	}
	if Sniff(nil) != "" || Sniff([]byte{0xFF, 0xD8}) != "" {
		t.Error("short input sniffed as an image")
	}
}

func TestProcessSizesAndFormats(t *testing.T) {
	p := NewProcessor(0)
	ctx := context.Background()
	out, err := p.Process(ctx, encodePNG(t, testImage(3000, 1000)), TypePNG)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]int{"large": {2048, 683}, "medium": {1080, 360}, "thumb": {400, 133}}
	for name, size := range want {
		b := decodeVariant(t, out.Files[name]).Bounds()
		if b.Dx() != size[0] || b.Dy() != size[1] {
			t.Errorf("%s = %dx%d, want %dx%d", name, b.Dx(), b.Dy(), size[0], size[1])
		}
	}
	if out.Width != 2048 || out.Height != 683 || out.ContentType != TypePNG || out.Size() <= 0 {
		t.Errorf("result %+v", out)
	}
	// Small images are never upscaled.
	small, err := p.Process(ctx, encodeJPEG(t, testImage(300, 200)), TypeJPEG)
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range Variants {
		if b := decodeVariant(t, small.Files[v.Name]).Bounds(); b.Dx() != 300 || b.Dy() != 200 {
			t.Errorf("%s of a small image = %v", v.Name, b)
		}
	}
	webp, err := p.Process(ctx, webp1x1, TypeWebP)
	if err != nil {
		t.Fatalf("webp: %v", err)
	}
	if webp.Width != 1 || webp.Height != 1 {
		t.Errorf("webp size %dx%d", webp.Width, webp.Height)
	}
}

func TestProcessOrientsAndStripsMetadata(t *testing.T) {
	src := encodeJPEG(t, testImage(64, 32))
	in := withExif(src, 6, "SECRET-GPS-47.4979N")
	if exifOrientation(in) != 6 {
		t.Fatalf("orientation = %d", exifOrientation(in))
	}
	out, err := NewProcessor(0).Process(context.Background(), in, TypeJPEG)
	if err != nil {
		t.Fatal(err)
	}
	if out.Width != 32 || out.Height != 64 {
		t.Fatalf("upright size %dx%d, want 32x64", out.Width, out.Height)
	}
	for name, b := range out.Files {
		if bytes.Contains(b, []byte("Exif")) || bytes.Contains(b, []byte("SECRET")) {
			t.Errorf("%s keeps metadata", name)
		}
	}
	// Turned 90° clockwise, the red top-left block is now at the top right.
	img := decodeVariant(t, out.Files["large"])
	r, _, bl, _ := img.At(28, 3).RGBA()
	if r < 0xa000 || bl > 0x6000 {
		t.Errorf("top right is not red: r=%x b=%x", r, bl)
	}
	r, _, _, _ = img.At(3, 3).RGBA()
	if r > 0x6000 {
		t.Errorf("top left is still red: r=%x", r)
	}
}

func TestOrientAllValues(t *testing.T) {
	src := image.NewRGBA(image.Rect(0, 0, 3, 2))
	src.Set(0, 0, color.RGBA{255, 0, 0, 255}) // marker at the top-left
	// Where the marker ends up for each orientation (in the upright image).
	want := map[int]image.Point{1: {0, 0}, 2: {2, 0}, 3: {2, 1}, 4: {0, 1}, 5: {0, 0}, 6: {1, 0}, 7: {1, 2}, 8: {0, 2}}
	for o, at := range want {
		dst := orient(src, o)
		if o >= 5 && (dst.Bounds().Dx() != 2 || dst.Bounds().Dy() != 3) {
			t.Errorf("orientation %d: size %v", o, dst.Bounds())
		}
		if r, _, _, _ := dst.At(at.X, at.Y).RGBA(); r != 0xffff {
			t.Errorf("orientation %d: marker not at %v", o, at)
		}
	}
}

func TestProcessRejects(t *testing.T) {
	p := NewProcessor(0)
	ctx := context.Background()
	cases := []struct {
		name string
		data []byte
		ct   string
		want error
	}{
		{"over 40 megapixels", pngWithSize(t, 8000, 6000), TypePNG, ErrRejected},
		{"side over 20000 px", pngWithSize(t, 20001, 10), TypePNG, ErrRejected},
		{"decompression bomb header", pngWithSize(t, 100000, 100000), TypePNG, ErrRejected},
		{"truncated JPEG", encodeJPEG(t, testImage(64, 64))[:200], TypeJPEG, ErrRejected},
		{"garbage after JPEG magic", append([]byte{0xFF, 0xD8, 0xFF}, bytes.Repeat([]byte{0x42}, 100)...), TypeJPEG, ErrRejected},
		{"type mismatch", encodePNG(t, testImage(8, 8)), TypeJPEG, ErrUnsupported},
		{"GIF", []byte("GIF89a\x01\x00\x01\x00\x00\x00\x00"), "image/gif", ErrUnsupported},
	}
	for _, c := range cases {
		if _, err := p.Process(ctx, c.data, c.ct); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", c.name, err, c.want)
		}
	}
}

func TestExifOrientationHostileInput(t *testing.T) {
	base := withExif(encodeJPEG(t, testImage(8, 8)), 3, "x")
	if exifOrientation(base) != 3 {
		t.Fatal("orientation not read")
	}
	for _, v := range []uint16{0, 9, 0xFFFF} {
		if got := exifOrientation(withExif(encodeJPEG(t, testImage(8, 8)), v, "x")); got != 1 {
			t.Errorf("orientation %d read as %d", v, got)
		}
	}
	// Truncations and random corruption never panic and give 1..8.
	rng := xorshift(0x9E3779B97F4A7C15)
	for i := 0; i < len(base); i++ {
		if o := exifOrientation(base[:i]); o < 1 || o > 8 {
			t.Fatalf("truncated at %d: %d", i, o)
		}
	}
	for i := 0; i < 2000; i++ {
		b := append([]byte{}, base...)
		for k := 0; k < 4; k++ {
			b[2+rng.intN(len(b)-2)] = byte(rng.intN(256)) // #nosec G115 -- intN(256) fits a byte
		}
		if o := exifOrientation(b); o < 1 || o > 8 {
			t.Fatalf("corrupted: %d", o)
		}
	}
}

func TestDecide(t *testing.T) {
	cases := []struct {
		likes, dislikes int
		want            string
	}{
		{0, 0, StateTrial}, {4, 0, StateTrial}, {3, 2, StateApproved}, {2, 3, StateDeclined},
		{5, 0, StateApproved}, {0, 5, StateDeclined}, {6, 4, StateApproved}, {5, 4, StateDeclined},
	}
	for _, c := range cases {
		if got := decide(c.likes, c.dislikes); got != c.want {
			t.Errorf("decide(%d, %d) = %s, want %s", c.likes, c.dislikes, got, c.want)
		}
	}
	if exposure(9) != 20 || exposure(10) != 40 {
		t.Error("exposure")
	}
}

func TestWilsonAndRank(t *testing.T) {
	if wilsonLower(0, 0) != 0 {
		t.Error("no votes")
	}
	// More votes with the same ratio rank higher; a better ratio ranks higher.
	if !(wilsonLower(40, 10) > wilsonLower(4, 1)) || !(wilsonLower(9, 1) > wilsonLower(6, 4)) {
		t.Error("wilson ordering")
	}
	if w := wilsonLower(100, 0); w <= 0.9 || w >= 1 {
		t.Errorf("wilson(100,0) = %f", w)
	}
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	a, b := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	votes := rankOf(20, 2, 640, 480, now.AddDate(0, 0, -60), now, a)
	fresh := rankOf(3, 2, 2048, 1536, now, now, b)
	if !votes.better(fresh) {
		t.Error("votes must come first")
	}
	sharp := rankOf(0, 0, 2048, 1536, now.AddDate(0, 0, -30), now, a)
	blurry := rankOf(0, 0, 400, 300, now, now, b)
	if !sharp.better(blurry) {
		t.Error("resolution must come before freshness")
	}
	big1 := rankOf(0, 0, 2048, 1536, now.AddDate(0, 0, -30), now, a)
	big2 := rankOf(0, 0, 1200, 1100, now, now, b)
	if !big2.better(big1) {
		t.Error("at 1080 px and above, the fresher photo wins")
	}
}

func TestInSample(t *testing.T) {
	photo := uuid.Must(uuid.NewV7())
	in := 0
	const n = 20000
	for i := 0; i < n; i++ {
		v := uuid.New()
		got := InSample(v, photo, 20)
		if got != InSample(v, photo, 20) {
			t.Fatal("not stable")
		}
		if got && !InSample(v, photo, 40) {
			t.Fatal("the 20 % sample must be inside the 40 % sample")
		}
		if got {
			in++
		}
	}
	if share := float64(in) / n; share < 0.18 || share > 0.22 {
		t.Errorf("share %.3f, want about 0.20", share)
	}
	if InSample(uuid.Nil, photo, 100) {
		t.Error("anonymous viewers are never sampled")
	}
}

func TestStore(t *testing.T) {
	s, err := OpenStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	d, p := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	files := map[string][]byte{"large": []byte("L"), "medium": []byte("M"), "thumb": []byte("T")}
	if err := s.Save(d, p, files); err != nil {
		t.Fatal(err)
	}
	f, err := s.Open(d, p, "medium")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "M" {
		t.Errorf("read %q", b)
	}
	if _, err := s.Open(d, p, "../../etc/passwd"); err == nil {
		t.Error("unknown variant opened")
	}
	if err := s.Save(d, p, map[string][]byte{"../x": nil}); err == nil {
		t.Error("unknown variant saved")
	}
	if err := s.Remove(d, p, "large"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(d, p, "thumb"); err == nil {
		t.Error("thumb kept")
	}
	if _, err := s.Open(d, p, "large"); err != nil {
		t.Error("evidence removed")
	}
	if err := s.Remove(d, p); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Open(d, p, "large"); err == nil {
		t.Error("large kept")
	}
	if _, err := OpenStore(""); err == nil {
		t.Error("empty DATA_DIR accepted")
	}
}

// xorshift is a tiny deterministic generator for test corruption (no math/rand: Semgrep forbids it everywhere).
type xorshift uint64

func (x *xorshift) intN(n int) int {
	*x ^= *x << 13
	*x ^= *x >> 7
	*x ^= *x << 17
	return int(uint64(*x) % uint64(n)) // #nosec G115 -- n > 0 and the result is below n
}
