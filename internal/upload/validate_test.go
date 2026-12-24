package upload

import (
	"bytes"
	"errors"
	"image"
	"image/png"
	"strings"
	"testing"
)

func TestValidateSniffsRewindsAndChecksImageDimensions(t *testing.T) {
	var content bytes.Buffer
	if err := png.Encode(&content, image.NewRGBA(image.Rect(0, 0, 2, 3))); err != nil {
		t.Fatal(err)
	}
	reader := bytes.NewReader(content.Bytes())
	info, err := Validate(reader)
	if err != nil {
		t.Fatal(err)
	}
	if info.ContentType != "image/png" || info.Extension != ".png" || info.Width != 2 || info.Height != 3 {
		t.Fatalf("image info = %#v", info)
	}
	if reader.Len() != content.Len() {
		t.Fatal("image reader was not rewound after validation")
	}
	if _, err := Validate(bytes.NewReader([]byte("not an image"))); !errors.Is(err, ErrUnsupportedType) {
		t.Fatalf("text file error = %v, want ErrUnsupportedType", err)
	}
}

func TestNewKeyUsesRandomNameAndVerifiedExtension(t *testing.T) {
	info := Image{ContentType: "image/png", Extension: ".attacker"}
	first, err := NewKey(info)
	if err != nil {
		t.Fatal(err)
	}
	second, err := NewKey(info)
	if err != nil {
		t.Fatal(err)
	}
	if first == second || !strings.HasPrefix(first, "dishes/"+first[7:9]+"/") ||
		!strings.HasSuffix(first, ".png") {
		t.Fatalf("generated keys are invalid or reused: %q, %q", first, second)
	}
}
