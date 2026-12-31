package service

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/jpeg"
	_ "image/png"
	"net/http"

	"github.com/disintegration/imaging"
	_ "golang.org/x/image/webp"
)

// ErrUnsupportedMedia is returned for invalid image types or sizes.
var ErrUnsupportedMedia = errors.New("unsupported image")

// ProcessedImage holds EXIF-oriented normalized image bytes and its thumbnail.
type ProcessedImage struct {
	NormalizedBytes []byte
	ThumbnailBytes  []byte
	ContentType     string
	Extension       string
	Width           int
	Height          int
}

// ImageProcessor validates, EXIF-orients, normalizes, and thumbnails uploaded images.
type ImageProcessor struct {
	maxFileSizeBytes int64
	thumbMaxEdge     int
}

// NewImageProcessor constructs an ImageProcessor.
func NewImageProcessor(maxFileSizeBytes int64, thumbMaxEdge int) *ImageProcessor {
	return &ImageProcessor{
		maxFileSizeBytes: maxFileSizeBytes,
		thumbMaxEdge:     thumbMaxEdge,
	}
}

// Process validates raw bytes, applies EXIF auto-orientation, re-encodes cleanly, and generates a thumbnail.
func (p *ImageProcessor) Process(raw []byte) (*ProcessedImage, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrUnsupportedMedia)
	}
	if int64(len(raw)) > p.maxFileSizeBytes {
		return nil, fmt.Errorf("%w: file exceeds max size limit", ErrUnsupportedMedia)
	}

	mime := http.DetectContentType(raw)
	switch mime {
	case "image/jpeg", "image/png", "image/webp":
	default:
		return nil, fmt.Errorf("%w: unsupported content type %s", ErrUnsupportedMedia, mime)
	}

	// Decode with AutoOrientation(true) so pixel buffer matches upright orientation BEFORE saving & scanning.
	img, err := imaging.Decode(bytes.NewReader(raw), imaging.AutoOrientation(true))
	if err != nil {
		return nil, fmt.Errorf("%w: decode failed: %v", ErrUnsupportedMedia, err)
	}

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: invalid image dimensions", ErrUnsupportedMedia)
	}

	var normBuf bytes.Buffer
	if err := jpeg.Encode(&normBuf, img, &jpeg.Options{Quality: 90}); err != nil {
		return nil, fmt.Errorf("encode normalized jpeg failed: %w", err)
	}

	thumbImg := resizeMaxEdge(img, p.thumbMaxEdge)
	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: 82}); err != nil {
		return nil, fmt.Errorf("encode thumbnail jpeg failed: %w", err)
	}

	return &ProcessedImage{
		NormalizedBytes: normBuf.Bytes(),
		ThumbnailBytes:  thumbBuf.Bytes(),
		ContentType:     "image/jpeg",
		Extension:       ".jpg",
		Width:           w,
		Height:          h,
	}, nil
}

func resizeMaxEdge(img image.Image, maxEdge int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxEdge <= 0 || (w <= maxEdge && h <= maxEdge) {
		return img
	}
	if w >= h {
		return imaging.Resize(img, maxEdge, 0, imaging.Lanczos)
	}
	return imaging.Resize(img, 0, maxEdge, imaging.Lanczos)
}
