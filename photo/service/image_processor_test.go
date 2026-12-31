package service

import (
	"bytes"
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

func TestImageProcessor_Process(t *testing.T) {
	proc := NewImageProcessor(1024*1024, 400)
	jpegBytes := makeJPEG(t, 800, 600)
	portraitPNG := makePNG(t, 300, 900)

	tests := []struct {
		name      string
		raw       []byte
		maxSize   int64
		wantErr   error
		wantW     int
		wantH     int
		wantThumb int
	}{
		{name: "landscape jpeg downscaled thumb", raw: jpegBytes, wantW: 800, wantH: 600, wantThumb: 400},
		{name: "portrait png downscaled thumb", raw: portraitPNG, wantW: 300, wantH: 900, wantThumb: 400},
		{name: "small jpeg keeps thumb size", raw: makeJPEG(t, 200, 150), wantW: 200, wantH: 150, wantThumb: 200},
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
			assert.Equal(t, "image/jpeg", out.ContentType)
			assert.NotEmpty(t, out.NormalizedBytes)
			thumbCfg, _, err := image.DecodeConfig(bytes.NewReader(out.ThumbnailBytes))
			require.NoError(t, err)
			assert.LessOrEqual(t, thumbCfg.Width, tc.wantThumb)
			assert.LessOrEqual(t, thumbCfg.Height, tc.wantThumb)
		})
	}
}
