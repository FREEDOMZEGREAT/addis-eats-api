package upload

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestValidateSniffsPNGAndRewindsReader(t *testing.T) {
	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}

	info, err := Validate(bytes.NewReader(encoded.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "image/png" || info.Extension != ".png" || info.Width != 2 || info.Height != 3 {
		t.Fatalf("image info = %#v", info)
	}
}

func TestValidateRejectsSpoofedContentAndOversizedDimensions(t *testing.T) {
	if _, err := Validate(bytes.NewReader([]byte("not an image"))); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("text file error = %v, want ErrUnsupportedType", err)
	}

	var encoded bytes.Buffer
	if err := png.Encode(&encoded, image.NewRGBA(image.Rect(0, 0, MaxImageDimension+1, 1))); err != nil {
		t.Fatal(err)
	}
	if _, err := Validate(bytes.NewReader(encoded.Bytes())); !errors.Is(err, ErrImageTooLarge) {
		t.Fatalf("oversized image error = %v, want ErrImageTooLarge", err)
	}
}

func TestNewKeyUsesRandomShardedNameAndWhitelistedExtension(t *testing.T) {
	imageInfo := Image{ContentType: "image/jpeg", Extension: ".attacker-controlled"}
	first, err := NewKey(imageInfo)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewKey(imageInfo)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || len(first) != len("dishes/ab/")+32+len(".jpg") ||
		!strings.HasPrefix(first, "dishes/"+first[7:9]+"/") {
		t.Fatalf("generated keys are malformed or reused: %q, %q", first, second)
	}
	if !strings.HasSuffix(first, ".jpg") {
		t.Fatalf("generated key extension does not match verified type: %q", first)
	}
	if _, err := NewKey(Image{ContentType: "application/octet-stream"}); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("unsupported type key error = %v, want ErrUnsupportedType", err)
	}
}
