package service

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

func TestHandboardImageChecksBytesNotFilename(t *testing.T) {
	var b bytes.Buffer
	if err := png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 8, 8))); err != nil {
		t.Fatal(err)
	}
	if kind, err := ValidateHandboardImage(b.Bytes()); err != nil || kind != "image/png" {
		t.Fatal(kind, err)
	}
	for _, data := range [][]byte{[]byte(`<svg onload="alert(1)"></svg>`), b.Bytes()[:32], make([]byte, MaxHandboardPhotoBytes+1)} {
		if _, err := ValidateHandboardImage(data); err == nil {
			t.Fatal("invalid image accepted")
		}
	}
}
