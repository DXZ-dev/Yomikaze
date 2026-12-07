package app

import (
	"crypto/sha256"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Keep image conversions from competing with the reader during a cold browse.
var thumbnailWorkers = make(chan struct{}, 2)

func (a *App) CoverThumbnail(original string) string {
	file, err := os.Open(original)
	if err != nil {
		return original
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() < 32<<10 || info.Size() > 16<<20 {
		return original
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("v1:%s:%d:%d", original, info.Size(), info.ModTime().UnixNano())))
	target := filepath.Join(a.cacheDir, fmt.Sprintf("thumb-%x.jpg", key))
	if _, err := os.Stat(target); err == nil {
		return target
	}
	select {
	case thumbnailWorkers <- struct{}{}:
		defer func() { <-thumbnailWorkers }()
	default:
		return original
	}
	size, _, err := image.DecodeConfig(file)
	if err != nil || size.Width < 1 || size.Height < 1 || size.Width > 4096 || size.Height > 4096 {
		return original
	}
	width, height := size.Width, size.Height
	switch {
	case width*480 > height*320 && width > 320:
		width, height = 320, max(1, height*320/width)
	case height > 480:
		width, height = max(1, width*480/height), 480
	default:
		return original
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return original
	}
	src, _, err := image.Decode(file)
	if err != nil {
		return original
	}
	dst := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.ApproxBiLinear.Scale(dst, dst.Bounds(), src, src.Bounds(), draw.Over, nil)
	tmp, err := os.CreateTemp(a.cacheDir, ".thumb-")
	if err != nil {
		return original
	}
	defer os.Remove(tmp.Name())
	encodeErr := jpeg.Encode(tmp, dst, &jpeg.Options{Quality: 82})
	closeErr := tmp.Close()
	if encodeErr != nil || closeErr != nil {
		return original
	}
	result, err := os.Stat(tmp.Name())
	if err != nil || result.Size() >= info.Size() || os.Rename(tmp.Name(), target) != nil {
		return original
	}
	return target
}
