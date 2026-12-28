package qrcode

import (
	"crypto/sha256"
	"fmt"
	"image/color"
	"strings"
	"testing"
)

func TestAssetSymbolMatchesReference(t *testing.T) {
	const labelURL = "https://register.example.org/assets/SBSC-DGY-001"
	const want = "0b16f87768c2a953bf2bdbee669154d765f672b6e197ddee5fb3743bcb5f47c6"
	img, err := Image(labelURL)
	if err != nil {
		t.Fatal(err)
	}
	// This reference was produced independently using Python qrcode with
	// version 6, byte mode, level L, mask 0, five pixels per module and
	// the four-module quiet zone.
	bitmap := make([]byte, 0, img.Bounds().Dx()*img.Bounds().Dy())
	for y := 0; y < img.Bounds().Dy(); y++ {
		for x := 0; x < img.Bounds().Dx(); x++ {
			grey := color.GrayModel.Convert(img.At(x, y)).(color.Gray)
			bitmap = append(bitmap, grey.Y)
		}
	}
	if got := fmt.Sprintf("%x", sha256.Sum256(bitmap)); got != want {
		t.Errorf("QR bitmap %s, want %s", got, want)
	}
}

func TestAssetSymbolCapacity(t *testing.T) {
	if _, err := Image(strings.Repeat("x", capacity)); err != nil {
		t.Fatal(err)
	}
	if _, err := Image(strings.Repeat("x", capacity+1)); err == nil {
		t.Fatal("an over-capacity URL was accepted")
	}
}
