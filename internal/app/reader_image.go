package app

import (
	"crypto/sha256"
	"encoding/hex"
	"image"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// ReaderImage returns a smaller transfer copy for large, opaque reader pages.
func (a *App) ReaderImage(original string) string {
	switch strings.ToLower(filepath.Ext(original)) {
	case ".jpg", ".jpeg", ".png", ".webp":
	default:
		return original
	}
	file, err := os.Open(original)
	if err != nil {
		return original
	}
	defer file.Close()
	stat, err := file.Stat()
	if err != nil || stat.Size() < 450<<10 || stat.Size() > 25<<20 {
		return original
	}
	hash := sha256.New()
	if _, err := io.Copy(hash, file); err != nil {
		return original
	}
	key := hex.EncodeToString(hash.Sum(nil))
	dir := filepath.Join(a.cacheDir, "reader", key[:2])
	target := filepath.Join(dir, key+".jpg")
	if st, err := os.Stat(target); err == nil {
		return readerImageChoice(original, target, stat.Size(), st.Size())
	}
	value, _, _ := a.flight.Do("reader:"+key, func() (any, error) {
		if st, err := os.Stat(target); err == nil {
			return readerImageChoice(original, target, stat.Size(), st.Size()), nil
		}
		select {
		case a.readerSlots <- struct{}{}:
			defer func() { <-a.readerSlots }()
		default:
			return original, nil
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return original, nil
		}
		cfg, _, err := image.DecodeConfig(file)
		if err != nil || cfg.Width <= 0 || cfg.Height <= 0 ||
			int64(cfg.Width)*int64(cfg.Height) > 24_000_000 {
			return original, nil
		}
		if _, err := file.Seek(0, io.SeekStart); err != nil {
			return original, nil
		}
		page, _, err := image.Decode(file)
		if err != nil {
			return original, nil
		}
		if opaque, ok := page.(interface{ Opaque() bool }); ok && !opaque.Opaque() {
			return original, nil
		}
		width := min(cfg.Width, 1600)
		height := max(1, cfg.Height*width/cfg.Width)
		if width < cfg.Width {
			dst := image.NewRGBA(image.Rect(0, 0, width, height))
			draw.ApproxBiLinear.Scale(dst, dst.Bounds(), page, page.Bounds(), draw.Src, nil)
			page = dst
		}
		if err := os.MkdirAll(dir, 0755); err != nil {
			return original, nil
		}
		tmp, err := os.CreateTemp(dir, ".page-*")
		if err != nil {
			return original, nil
		}
		defer os.Remove(tmp.Name())
		encodeErr := jpeg.Encode(tmp, page, &jpeg.Options{Quality: 85})
		closeErr := tmp.Close()
		st, err := os.Stat(tmp.Name())
		if encodeErr != nil || closeErr != nil || err != nil {
			return original, nil
		}
		if err := os.Rename(tmp.Name(), target); err != nil {
			return original, nil
		}
		return readerImageChoice(original, target, stat.Size(), st.Size()), nil
	})
	return value.(string)
}

func readerImageChoice(original, target string, originalSize, targetSize int64) string {
	if targetSize < originalSize*85/100 {
		return target
	}
	return original
}
