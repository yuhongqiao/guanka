package files

import (
	"bytes"
	"context"
	"image"
	"image/color"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
)

// Limit full-size decodes even when several ledgers open at the same time.
var thumbnailSlots = make(chan struct{}, 2)

// Thumbnail derives a small JPEG from an already authorized, content-addressed file.
func Thumbnail(ctx context.Context, f *os.File) ([]byte, error) {
	cache := f.Name() + ".thumb.jpg"
	if data, err := os.ReadFile(cache); err == nil {
		return data, nil
	}
	select {
	case thumbnailSlots <- struct{}{}:
		defer func() { <-thumbnailSlots }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	cfg, _, err := image.DecodeConfig(f)
	if err != nil {
		return nil, err
	}
	if cfg.Width < 1 || cfg.Height < 1 || cfg.Width > 16_000_000/cfg.Height {
		return nil, ErrTooLarge
	}
	if _, err = f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	src, _, err := image.Decode(f)
	if err != nil {
		return nil, err
	}
	w, h := cfg.Width, cfg.Height
	longest := max(w, h, 192)
	dst := image.NewRGBA(image.Rect(0, 0, max(1, w*192/longest), max(1, h*192/longest)))
	dw, dh := dst.Bounds().Dx(), dst.Bounds().Dy()
	for y := 0; y < dh; y++ {
		for x := 0; x < dw; x++ {
			// Sample pixel centers, compositing transparent screenshots over white.
			r, g, b, a := src.At((2*x+1)*w/(2*dw), (2*y+1)*h/(2*dh)).RGBA()
			white := 0xffff - a
			dst.SetRGBA(x, y, color.RGBA{R: uint8((r + white) >> 8), G: uint8((g + white) >> 8), B: uint8((b + white) >> 8), A: 255})
		}
	}
	var buf bytes.Buffer
	if err = jpeg.Encode(&buf, dst, &jpeg.Options{Quality: 85}); err != nil {
		return nil, err
	}
	// A read-only data directory can still serve previews.
	if tmp, err := os.CreateTemp(filepath.Dir(cache), "thumb-*"); err == nil {
		defer os.Remove(tmp.Name())
		_, writeErr := tmp.Write(buf.Bytes())
		if tmp.Close() == nil && writeErr == nil {
			_ = os.Rename(tmp.Name(), cache)
		}
	}
	return buf.Bytes(), nil
}
