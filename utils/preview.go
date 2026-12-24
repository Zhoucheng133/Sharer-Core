package utils

import (
	"bytes"
	"image"
	_ "image/gif"
	"image/jpeg"
	"image/png"
	"io"
	"net/http"
	"os"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

var decoders = make(chan struct{}, 2)

func thumbnail(file *os.File) ([]byte, string) {
	const width = 150
	cfg, format, err := image.DecodeConfig(file)
	if err != nil || cfg.Width <= width || cfg.Height <= 0 || cfg.Width > 32000000/cfg.Height {
		return nil, ""
	}
	if _, err = file.Seek(0, io.SeekStart); err != nil {
		return nil, ""
	}
	decoders <- struct{}{}
	defer func() { <-decoders }()
	img, _, err := image.Decode(file)
	if err != nil {
		return nil, ""
	}
	thumb := image.NewRGBA(image.Rect(0, 0, width, max(1, cfg.Height*width/cfg.Width)))
	draw.CatmullRom.Scale(thumb, thumb.Bounds(), img, img.Bounds(), draw.Src, nil)
	var buf bytes.Buffer
	if format == "jpeg" {
		err = jpeg.Encode(&buf, thumb, &jpeg.Options{Quality: 82})
	} else {
		err = png.Encode(&buf, thumb)
	}
	if err != nil {
		return nil, ""
	}
	return buf.Bytes(), http.DetectContentType(buf.Bytes())
}
