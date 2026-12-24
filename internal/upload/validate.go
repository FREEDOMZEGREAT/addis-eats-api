package upload

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"

	_ "golang.org/x/image/webp"
)

const MaxImageDimension = 4000

var ErrUnsupportedType = errors.New("unsupported image type")
var ErrInvalidImage = errors.New("invalid image")
var ErrImageTooLarge = errors.New("image dimensions exceed limit")

type Image struct {
	ContentType string
	Extension   string
	Width       int
	Height      int
}

var supportedTypes = map[string]string{
	"image/jpeg": ".jpg",
	"image/png":  ".png",
	"image/webp": ".webp",
}

func Validate(file io.ReadSeeker) (Image, error) {
	var imageInfo Image
	header := make([]byte, 512)
	n, err := file.Read(header)
	if err != nil && !errors.Is(err, io.EOF) {
		return imageInfo, fmt.Errorf("read image header: %w", err)
	}
	contentType := http.DetectContentType(header[:n])
	extension, ok := supportedTypes[contentType]
	if !ok {
		return imageInfo, ErrUnsupportedType
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return imageInfo, fmt.Errorf("rewind image after sniffing: %w", err)
	}

	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return imageInfo, ErrInvalidImage
	}
	if _, err := file.Seek(0, io.SeekStart); err != nil {
		return imageInfo, fmt.Errorf("rewind image after dimension check: %w", err)
	}
	if config.Width < 1 || config.Height < 1 ||
		config.Width > MaxImageDimension || config.Height > MaxImageDimension {
		return imageInfo, ErrImageTooLarge
	}
	return Image{
		ContentType: contentType,
		Extension:   extension,
		Width:       config.Width,
		Height:      config.Height,
	}, nil
}

func NewKey(image Image) (string, error) {
	extension, ok := supportedTypes[image.ContentType]
	if !ok {
		return "", ErrUnsupportedType
	}
	var id [16]byte
	if _, err := rand.Read(id[:]); err != nil {
		return "", fmt.Errorf("generate image key: %w", err)
	}
	name := hex.EncodeToString(id[:])
	return "dishes/" + name[:2] + "/" + name + extension, nil
}
