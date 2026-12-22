package proxy

import (
	"bytes"
	"encoding/base64"
	"fmt"
	stdimage "image"
	"image/jpeg"
	"image/png"
	"log"
	"math"
	"strings"

	"golang.org/x/image/draw"
)

const (
	// maxImageEditInputEdge caps the decoded edge length of image edit references.
	// The upstream image tool rejects extremely large inputs with
	// invalid_image_file ("Invalid input image file"); a 750x13695 product detail
	// screenshot hits that. 2048 matches the high-detail prompt image budget used
	// by the official Codex client, and is accepted by the upstream.
	maxImageEditInputEdge = 2048
	// maxImageEditInputPixels guards against decompression bombs: images above
	// this decoded size are left untouched instead of being fully loaded.
	maxImageEditInputPixels = 64_000_000
)

// normalizeImageEditInputImages downscales data-URL reference images whose
// width or height exceeds maxImageEditInputEdge. Everything else (HTTP URLs,
// small images, undecodable payloads) is returned unchanged so the upstream
// stays the authority for those. When hasMask is true the images are kept as
// they are because a mask must match the first image's dimensions.
func normalizeImageEditInputImages(images []string, hasMask bool) []string {
	if len(images) == 0 || hasMask {
		return images
	}
	out := make([]string, len(images))
	copy(out, images)
	for i, imageURL := range images {
		if scaled, ok := shrinkImageEditInputDataURL(imageURL); ok {
			out[i] = scaled
		}
	}
	return out
}

// shrinkImageEditInputDataURL returns a scaled data URL and true when the image
// was larger than maxImageEditInputEdge. Any decoding failure returns false and
// leaves the original input alone.
func shrinkImageEditInputDataURL(imageURL string) (string, bool) {
	if !strings.HasPrefix(strings.ToLower(imageURL), "data:") {
		return imageURL, false
	}
	comma := strings.IndexByte(imageURL, ',')
	if comma < 0 {
		return imageURL, false
	}
	if !strings.Contains(strings.ToLower(imageURL[:comma]), ";base64") {
		return imageURL, false
	}
	data, err := decodeImageDataURLBase64(imageURL[comma+1:])
	if err != nil || len(data) == 0 {
		return imageURL, false
	}
	cfg, _, err := stdimage.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return imageURL, false
	}
	if cfg.Width <= maxImageEditInputEdge && cfg.Height <= maxImageEditInputEdge {
		return imageURL, false
	}
	if int64(cfg.Width)*int64(cfg.Height) > maxImageEditInputPixels {
		log.Printf("[images] reference image %dx%d exceeds the resize pixel guard; leaving unchanged", cfg.Width, cfg.Height)
		return imageURL, false
	}
	scaled, mime, err := resizeImageEditInput(data)
	if err != nil {
		log.Printf("[images] failed to downscale reference image %dx%d: %v", cfg.Width, cfg.Height, err)
		return imageURL, false
	}
	log.Printf("[images] downscaled oversized reference image %dx%d -> %s (%d bytes)", cfg.Width, cfg.Height, mime, len(scaled))
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(scaled), true
}

func decodeImageDataURLBase64(payload string) ([]byte, error) {
	data, err := base64.StdEncoding.DecodeString(payload)
	if err != nil {
		data, err = base64.RawStdEncoding.DecodeString(strings.TrimRight(payload, "="))
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}

// resizeImageEditInput scales the image so its longest edge is at most
// maxImageEditInputEdge, preserving the aspect ratio. JPEG stays JPEG (quality
// 90); PNG/WebP/GIF become PNG so any alpha channel is kept.
func resizeImageEditInput(data []byte) ([]byte, string, error) {
	img, format, err := stdimage.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, "", err
	}
	bounds := img.Bounds()
	srcW, srcH := bounds.Dx(), bounds.Dy()
	if srcW <= 0 || srcH <= 0 {
		return nil, "", fmt.Errorf("invalid image dimensions %dx%d", srcW, srcH)
	}
	longest := srcW
	if srcH > longest {
		longest = srcH
	}
	scale := float64(maxImageEditInputEdge) / float64(longest)
	dstW := int(math.Round(float64(srcW) * scale))
	dstH := int(math.Round(float64(srcH) * scale))
	if dstW < 1 {
		dstW = 1
	}
	if dstH < 1 {
		dstH = 1
	}
	dst := stdimage.NewRGBA(stdimage.Rect(0, 0, dstW, dstH))
	draw.CatmullRom.Scale(dst, dst.Bounds(), img, bounds, draw.Src, nil)

	var buf bytes.Buffer
	if format == "jpeg" {
		if err := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 90}); err != nil {
			return nil, "", err
		}
		return buf.Bytes(), "image/jpeg", nil
	}
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&buf, dst); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), "image/png", nil
}
