package service

import (
	"bytes"
	"encoding/binary"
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

// ProcessedImage holds the untouched original bytes, an optional EXIF-normalized JPEG for scanning, and its thumbnail.
type ProcessedImage struct {
	OriginalBytes  []byte
	ScanBytes      []byte
	ThumbnailBytes []byte
	ContentType    string
	Extension      string
	Width          int
	Height         int
}

// ImageProcessor validates, EXIF-orients, preserves originals, and thumbnails uploaded images.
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

// Process validates raw bytes, keeps original bytes untouched, generates an EXIF-normalized JPEG
// for face scanning only when EXIF orientation != 1, and generates a thumbnail.
func (p *ImageProcessor) Process(raw []byte) (*ProcessedImage, error) {
	if len(raw) == 0 {
		return nil, fmt.Errorf("%w: empty file", ErrUnsupportedMedia)
	}
	if int64(len(raw)) > p.maxFileSizeBytes {
		return nil, fmt.Errorf("%w: file exceeds max size limit", ErrUnsupportedMedia)
	}

	mime := http.DetectContentType(raw)
	var ext string
	switch mime {
	case "image/jpeg":
		ext = ".jpg"
	case "image/png":
		ext = ".png"
	case "image/webp":
		ext = ".webp"
	default:
		return nil, fmt.Errorf("%w: unsupported content type %s", ErrUnsupportedMedia, mime)
	}

	img, err := imaging.Decode(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%w: decode failed: %v", ErrUnsupportedMedia, err)
	}

	orient := 1
	if mime == "image/jpeg" {
		orient = readJPEGEXIFOrientation(raw)
	}
	img = applyOrientation(img, orient)

	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return nil, fmt.Errorf("%w: invalid image dimensions", ErrUnsupportedMedia)
	}

	var scanBytes []byte
	if orient != 1 {
		var scanBuf bytes.Buffer
		if err := jpeg.Encode(&scanBuf, img, &jpeg.Options{Quality: 90}); err != nil {
			return nil, fmt.Errorf("encode scan jpeg failed: %w", err)
		}
		scanBytes = scanBuf.Bytes()
	}

	thumbImg := resizeMaxEdge(img, p.thumbMaxEdge)
	var thumbBuf bytes.Buffer
	if err := jpeg.Encode(&thumbBuf, thumbImg, &jpeg.Options{Quality: 82}); err != nil {
		return nil, fmt.Errorf("encode thumbnail jpeg failed: %w", err)
	}

	return &ProcessedImage{
		OriginalBytes:  raw,
		ScanBytes:      scanBytes,
		ThumbnailBytes: thumbBuf.Bytes(),
		ContentType:    mime,
		Extension:      ext,
		Width:          w,
		Height:         h,
	}, nil
}

// readJPEGEXIFOrientation parses the EXIF APP1 orientation tag (0x0112) from a JPEG buffer.
// Returns 1 when not a JPEG, when no Exif orientation tag is present, or when malformed.
func readJPEGEXIFOrientation(raw []byte) int {
	if len(raw) < 4 || raw[0] != 0xFF || raw[1] != 0xD8 {
		return 1
	}

	offset := 2
	for offset < len(raw) {
		for offset < len(raw) && raw[offset] == 0xFF {
			offset++
		}
		if offset >= len(raw) {
			return 1
		}
		marker := raw[offset]
		offset++

		// Stop at EOI or SOS (start of entropy-coded image data).
		if marker == 0xD9 || marker == 0xDA {
			return 1
		}
		// Standalone markers without a length field (RST0..RST7, SOI, TEM).
		if (marker >= 0xD0 && marker <= 0xD8) || marker == 0x01 {
			continue
		}
		if offset+2 > len(raw) {
			return 1
		}
		segLen := int(binary.BigEndian.Uint16(raw[offset : offset+2]))
		if segLen < 2 || offset+segLen > len(raw) {
			return 1
		}
		payloadStart := offset + 2
		payloadEnd := offset + segLen

		if marker == 0xE1 && payloadEnd-payloadStart >= 14 &&
			string(raw[payloadStart:payloadStart+6]) == "Exif\x00\x00" {
			return parseTIFFOrientation(raw[payloadStart+6 : payloadEnd])
		}

		offset = payloadEnd
	}
	return 1
}

func parseTIFFOrientation(tiff []byte) int {
	if len(tiff) < 8 {
		return 1
	}
	var bo binary.ByteOrder
	switch string(tiff[:2]) {
	case "II":
		bo = binary.LittleEndian
	case "MM":
		bo = binary.BigEndian
	default:
		return 1
	}
	if bo.Uint16(tiff[2:4]) != 42 {
		return 1
	}
	ifdOffset := int(bo.Uint32(tiff[4:8]))
	if ifdOffset < 8 || ifdOffset+2 > len(tiff) {
		return 1
	}
	numEntries := int(bo.Uint16(tiff[ifdOffset : ifdOffset+2]))
	entriesStart := ifdOffset + 2
	for i := 0; i < numEntries; i++ {
		pos := entriesStart + i*12
		if pos+12 > len(tiff) {
			return 1
		}
		tag := bo.Uint16(tiff[pos : pos+2])
		if tag == 0x0112 {
			val := bo.Uint16(tiff[pos+8 : pos+10])
			if val >= 1 && val <= 8 {
				return int(val)
			}
			return 1
		}
	}
	return 1
}

func applyOrientation(img image.Image, orient int) image.Image {
	switch orient {
	case 2:
		return imaging.FlipH(img)
	case 3:
		return imaging.Rotate180(img)
	case 4:
		return imaging.FlipV(img)
	case 5:
		return imaging.Transpose(img)
	case 6:
		return imaging.Rotate270(img)
	case 7:
		return imaging.Transverse(img)
	case 8:
		return imaging.Rotate90(img)
	default:
		return img
	}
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
