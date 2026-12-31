package service

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func makeJPEG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			img.Set(x, y, color.RGBA{R: 100, G: 150, B: 200, A: 255})
		}
	}
	var buf bytes.Buffer
	require.NoError(t, jpeg.Encode(&buf, img, &jpeg.Options{Quality: 80}))
	return buf.Bytes()
}

func makePNG(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, img))
	return buf.Bytes()
}

func makeWebP(t *testing.T) []byte {
	t.Helper()
	// 1x1 lossless VP8L WebP image.
	data, err := base64.StdEncoding.DecodeString("UklGRh4AAABXRUJQVlA4TBEAAAAvAAAAAAfQ//73v/+BiOh/AAA=")
	require.NoError(t, err)
	return data
}

func injectJPEGEXIF(t *testing.T, jpegBytes []byte, orient uint16, bo binary.ByteOrder, prependXMP bool) []byte {
	t.Helper()
	require.True(t, len(jpegBytes) >= 2 && jpegBytes[0] == 0xFF && jpegBytes[1] == 0xD8)

	tiff := make([]byte, 26)
	if bo == binary.LittleEndian {
		copy(tiff[0:2], "II")
	} else {
		copy(tiff[0:2], "MM")
	}
	bo.PutUint16(tiff[2:4], 42)
	bo.PutUint32(tiff[4:8], 8)
	bo.PutUint16(tiff[8:10], 1)
	bo.PutUint16(tiff[10:12], 0x0112)
	bo.PutUint16(tiff[12:14], 3)
	bo.PutUint32(tiff[14:18], 1)
	bo.PutUint16(tiff[18:20], orient)

	var out bytes.Buffer
	out.Write(jpegBytes[:2])

	if prependXMP {
		xmpPayload := []byte("http://ns.adobe.com/xap/1.0/\x00<xmp/>")
		out.Write([]byte{0xFF, 0xE1})
		_ = binary.Write(&out, binary.BigEndian, uint16(2+len(xmpPayload)))
		out.Write(xmpPayload)
	}

	exifPayload := append([]byte("Exif\x00\x00"), tiff...)
	out.Write([]byte{0xFF, 0xE1})
	_ = binary.Write(&out, binary.BigEndian, uint16(2+len(exifPayload)))
	out.Write(exifPayload)
	out.Write(jpegBytes[2:])
	return out.Bytes()
}

func TestImageProcessor_Process(t *testing.T) {
	proc := NewImageProcessor(1024*1024, 400)
	jpegBytes := makeJPEG(t, 800, 600)
	portraitPNG := makePNG(t, 300, 900)
	webpBytes := makeWebP(t)
	orient1LE := injectJPEGEXIF(t, jpegBytes, 1, binary.LittleEndian, false)
	orient1BEWithXMP := injectJPEGEXIF(t, jpegBytes, 1, binary.BigEndian, true)
	orient6JPEG := injectJPEGEXIF(t, makeJPEG(t, 800, 400), 6, binary.BigEndian, false)

	tests := []struct {
		name      string
		raw       []byte
		maxSize   int64
		wantErr   error
		wantW     int
		wantH     int
		wantMIME  string
		wantExt   string
		wantScan  bool
		wantThumb int
		thumbW    int
		thumbH    int
	}{
		{name: "landscape jpeg no exif preserves original", raw: jpegBytes, wantW: 800, wantH: 600, wantMIME: "image/jpeg", wantExt: ".jpg", wantScan: false, wantThumb: 400},
		{name: "jpeg exif orient 1 LE skips scan copy", raw: orient1LE, wantW: 800, wantH: 600, wantMIME: "image/jpeg", wantExt: ".jpg", wantScan: false, wantThumb: 400},
		{name: "jpeg exif orient 1 BE after XMP skips scan copy", raw: orient1BEWithXMP, wantW: 800, wantH: 600, wantMIME: "image/jpeg", wantExt: ".jpg", wantScan: false, wantThumb: 400},
		{name: "jpeg exif orient 6 creates rotated scan copy", raw: orient6JPEG, wantW: 400, wantH: 800, wantMIME: "image/jpeg", wantExt: ".jpg", wantScan: true, wantThumb: 400, thumbW: 200, thumbH: 400},
		{name: "portrait png preserves original", raw: portraitPNG, wantW: 300, wantH: 900, wantMIME: "image/png", wantExt: ".png", wantScan: false, wantThumb: 400},
		{name: "webp preserves original", raw: webpBytes, wantW: 1, wantH: 1, wantMIME: "image/webp", wantExt: ".webp", wantScan: false, wantThumb: 400},
		{name: "small jpeg keeps thumb size", raw: makeJPEG(t, 200, 150), wantW: 200, wantH: 150, wantMIME: "image/jpeg", wantExt: ".jpg", wantScan: false, wantThumb: 200},
		{name: "empty file", raw: nil, wantErr: ErrUnsupportedMedia},
		{name: "oversized file", raw: jpegBytes, maxSize: 10, wantErr: ErrUnsupportedMedia},
		{name: "unsupported mime", raw: []byte("plain text file"), wantErr: ErrUnsupportedMedia},
		{name: "corrupt jpeg magic bytes", raw: []byte{0xFF, 0xD8, 0xFF, 0x00, 0x01}, wantErr: ErrUnsupportedMedia},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			p := proc
			if tc.maxSize > 0 {
				p = NewImageProcessor(tc.maxSize, 400)
			}
			out, err := p.Process(tc.raw)
			if tc.wantErr != nil {
				require.ErrorIs(t, err, tc.wantErr)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tc.wantW, out.Width)
			assert.Equal(t, tc.wantH, out.Height)
			assert.Equal(t, tc.wantMIME, out.ContentType)
			assert.Equal(t, tc.wantExt, out.Extension)
			assert.Equal(t, tc.raw, out.OriginalBytes)
			if tc.wantScan {
				require.NotEmpty(t, out.ScanBytes)
				scanCfg, _, err := image.DecodeConfig(bytes.NewReader(out.ScanBytes))
				require.NoError(t, err)
				assert.Equal(t, tc.wantW, scanCfg.Width)
				assert.Equal(t, tc.wantH, scanCfg.Height)
				assert.Equal(t, 1, readJPEGEXIFOrientation(out.ScanBytes))
			} else {
				assert.Nil(t, out.ScanBytes)
			}
			thumbCfg, _, err := image.DecodeConfig(bytes.NewReader(out.ThumbnailBytes))
			require.NoError(t, err)
			assert.LessOrEqual(t, thumbCfg.Width, tc.wantThumb)
			assert.LessOrEqual(t, thumbCfg.Height, tc.wantThumb)
			if tc.thumbW > 0 {
				assert.Equal(t, tc.thumbW, thumbCfg.Width)
			}
			if tc.thumbH > 0 {
				assert.Equal(t, tc.thumbH, thumbCfg.Height)
			}
		})
	}
}

func TestReadJPEGEXIFOrientation_EdgeCases(t *testing.T) {
	baseJPEG := makeJPEG(t, 4, 4)

	tests := []struct {
		name string
		raw  []byte
		want int
	}{
		{name: "empty bytes", raw: nil, want: 1},
		{name: "non-jpeg", raw: []byte{0x89, 'P', 'N', 'G'}, want: 1},
		{name: "truncated after SOI", raw: []byte{0xFF, 0xD8, 0xFF}, want: 1},
		{name: "EOI marker", raw: []byte{0xFF, 0xD8, 0xFF, 0xD9}, want: 1},
		{name: "SOS marker", raw: []byte{0xFF, 0xD8, 0xFF, 0xDA, 0x00, 0x02}, want: 1},
		{name: "standalone RST0 then EOI", raw: []byte{0xFF, 0xD8, 0xFF, 0xD0, 0xFF, 0xD9}, want: 1},
		{name: "truncated segment length", raw: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00}, want: 1},
		{name: "invalid segment length", raw: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x01}, want: 1},
		{name: "bad tiff byte order", raw: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10, 'E', 'x', 'i', 'f', 0, 0, 'X', 'X', 0, 42, 0, 0, 0, 8}, want: 1},
		{name: "bad tiff magic", raw: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 43, 0, 0, 0, 8}, want: 1},
		{name: "bad ifd offset", raw: []byte{0xFF, 0xD8, 0xFF, 0xE1, 0x00, 0x10, 'E', 'x', 'i', 'f', 0, 0, 'M', 'M', 0, 42, 0, 0, 0, 99}, want: 1},
		{name: "invalid orientation value 9", raw: injectJPEGEXIF(t, baseJPEG, 9, binary.LittleEndian, false), want: 1},
		{name: "orientation 2", raw: injectJPEGEXIF(t, baseJPEG, 2, binary.LittleEndian, false), want: 2},
		{name: "orientation 3", raw: injectJPEGEXIF(t, baseJPEG, 3, binary.BigEndian, false), want: 3},
		{name: "orientation 4", raw: injectJPEGEXIF(t, baseJPEG, 4, binary.LittleEndian, false), want: 4},
		{name: "orientation 5", raw: injectJPEGEXIF(t, baseJPEG, 5, binary.BigEndian, false), want: 5},
		{name: "orientation 6", raw: injectJPEGEXIF(t, baseJPEG, 6, binary.LittleEndian, false), want: 6},
		{name: "orientation 7", raw: injectJPEGEXIF(t, baseJPEG, 7, binary.BigEndian, false), want: 7},
		{name: "orientation 8", raw: injectJPEGEXIF(t, baseJPEG, 8, binary.LittleEndian, false), want: 8},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			assert.Equal(t, tc.want, readJPEGEXIFOrientation(tc.raw))
		})
	}

	// Ensure applyOrientation handles all orientations 1..8 cleanly.
	rectImg := image.NewRGBA(image.Rect(0, 0, 10, 6))
	for _, tc := range []struct {
		orient int
		wantW  int
		wantH  int
	}{
		{1, 10, 6}, {2, 10, 6}, {3, 10, 6}, {4, 10, 6},
		{5, 6, 10}, {6, 6, 10}, {7, 6, 10}, {8, 6, 10},
	} {
		out := applyOrientation(rectImg, tc.orient)
		assert.Equal(t, tc.wantW, out.Bounds().Dx(), "orient %d width", tc.orient)
		assert.Equal(t, tc.wantH, out.Bounds().Dy(), "orient %d height", tc.orient)
	}
}
