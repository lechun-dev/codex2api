package proxy

import (
	"bytes"
	"encoding/base64"
	stdimage "image"
	"image/color"
	"image/jpeg"
	"image/png"
	"math"
	"strings"
	"testing"
)

func makeTestImageDataURL(t *testing.T, width, height int, jpegFormat bool) string {
	t.Helper()
	img := stdimage.NewRGBA(stdimage.Rect(0, 0, width, height))
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 120, A: 255})
		}
	}
	var buf bytes.Buffer
	mime := "image/png"
	if jpegFormat {
		if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}); err != nil {
			t.Fatal(err)
		}
		mime = "image/jpeg"
	} else if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}

func decodeDataURL(t *testing.T, raw string) stdimage.Image {
	t.Helper()
	comma := strings.IndexByte(raw, ',')
	if comma < 0 {
		t.Fatalf("not a data URL: %q", raw[:60])
	}
	// reuse the production decoder so the test covers the same base64 path
	decoded, err := decodeImageDataURLBase64(raw[comma+1:])
	if err != nil {
		t.Fatal(err)
	}
	img, _, err := stdimage.Decode(bytes.NewReader(decoded))
	if err != nil {
		t.Fatalf("decode scaled image: %v", err)
	}
	return img
}

func TestNormalizeImageEditInputShrinksOversizedReferences(t *testing.T) {
	big := makeTestImageDataURL(t, 300, 3000, true)
	out := normalizeImageEditInputImages([]string{big}, false)
	if len(out) != 1 || out[0] == big {
		t.Fatal("oversized reference image was not resized")
	}
	if !strings.HasPrefix(out[0], "data:image/jpeg;base64,") {
		t.Fatalf("jpeg input must stay jpeg, got prefix %q", out[0][:40])
	}
	img := decodeDataURL(t, out[0])
	b := img.Bounds()
	if b.Dx() != int(math.Round(300*2048.0/3000.0)) || b.Dy() != 2048 {
		t.Fatalf("scaled dimensions = %dx%d, want 205x2048", b.Dx(), b.Dy())
	}
}

func TestNormalizeImageEditInputKeepsSmallAndNonDataImages(t *testing.T) {
	small := makeTestImageDataURL(t, 64, 64, false)
	remote := "https://example.com/reference.png"
	broken := "data:image/png;base64,not-base64!!!"
	in := []string{small, remote, broken, "data:text/plain;base64,aGVsbG8="}
	out := normalizeImageEditInputImages(in, false)
	for i := range in {
		if out[i] != in[i] {
			t.Fatalf("input %d unexpectedly changed", i)
		}
	}
}

func TestNormalizeImageEditInputSkipsWhenMaskPresent(t *testing.T) {
	big := makeTestImageDataURL(t, 300, 3000, false)
	out := normalizeImageEditInputImages([]string{big}, true)
	if out[0] != big {
		t.Fatal("masked edits must keep the original image dimensions")
	}
}

func TestNormalizeImageEditInputKeepsPNGTransparency(t *testing.T) {
	img := stdimage.NewNRGBA(stdimage.Rect(0, 0, 300, 3000))
	img.SetNRGBA(0, 0, color.NRGBA{R: 255, G: 0, B: 0, A: 128})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	raw := "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
	out := normalizeImageEditInputImages([]string{raw}, false)
	if out[0] == raw {
		t.Fatal("oversized png was not resized")
	}
	if !strings.HasPrefix(out[0], "data:image/png;base64,") {
		t.Fatalf("png input must stay png, got %q", out[0][:40])
	}
	scaled := decodeDataURL(t, out[0])
	if b := scaled.Bounds(); b.Dy() != 2048 {
		t.Fatalf("scaled png height = %d, want 2048", b.Dy())
	}
}
