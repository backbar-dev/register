package web

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"net/http"
	"slices"
	"strings"
	"testing"
)

func TestReadPhotoFormats(t *testing.T) {
	bounds := image.Rect(0, 0, 8, 6)
	for _, tc := range []struct {
		name  string
		image image.Image
	}{
		{"JPEG", image.NewRGBA(bounds)},
		{"grayscale PNG", image.NewGray(bounds)},
		{"indexed PNG", image.NewPaletted(bounds, color.Palette{color.Black, color.Transparent})},
		{"PNG with alpha", image.NewNRGBA(bounds)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var src bytes.Buffer
			var err error
			if tc.name == "JPEG" {
				err = jpeg.Encode(&src, tc.image, nil)
			} else {
				err = png.Encode(&src, tc.image)
			}
			if err != nil {
				t.Fatal(err)
			}
			photo, err := readPhoto(parsedPhoto(t, src.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			decoded, err := jpeg.Decode(bytes.NewReader(photo))
			if err != nil {
				t.Fatal(err)
			}
			if got := decoded.Bounds(); got != bounds {
				t.Errorf("processed photo bounds %v, want %v", got, bounds)
			}
		})
	}
}

func TestReadPhotoAcceptsJPEGWithProgressiveThumbnailMarker(t *testing.T) {
	src := photoJPEGWithThumbnail(t, 0xc0, 0xc2)
	if photo, err := readPhoto(parsedPhoto(t, src)); len(photo) == 0 || err != nil {
		t.Errorf("JPEG with a thumbnail returned %d bytes and %v", len(photo), err)
	}
}

func TestReadPhotoRejectsProgressiveJPEGBeforeDecode(t *testing.T) {
	src := photoJPEGWithThumbnail(t, 0xc2, 0xc0)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	photoDecoders <- struct{}{}
	defer func() { <-photoDecoders }()

	photo, err := readPhoto(parsedPhoto(t, src).WithContext(ctx))
	if len(photo) != 0 || err == nil {
		t.Fatalf("progressive JPEG returned %d bytes and %v, want a format error", len(photo), err)
	}
	message := strings.ToLower(err.Error())
	if !strings.Contains(message, "progressive") || !strings.Contains(message, "save") {
		t.Errorf("progressive JPEG returned %q, want an explanation and saving instructions", err)
	}
}

func TestReadPhotoRejectsUnclearJPEGBeforeDecode(t *testing.T) {
	src := photoJPEGWithThumbnail(t, 0xc2, 0xc0)
	// Insert a stray byte after the JFIF segment, leaving the JPEG signature intact.
	const jfifEnd = 2 + 18
	src = slices.Insert(src, jfifEnd, 0)
	if _, format, err := image.DecodeConfig(bytes.NewReader(src)); format != "jpeg" || err != nil {
		t.Fatalf("JPEG configuration returned format %q and %v", format, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	photoDecoders <- struct{}{}
	defer func() { <-photoDecoders }()

	photo, err := readPhoto(parsedPhoto(t, src).WithContext(ctx))
	if len(photo) != 0 || err == nil || !strings.Contains(err.Error(), "Choose one JPEG or PNG photo") {
		t.Errorf("JPEG with a stray header byte returned %d bytes and %v, want a format error", len(photo), err)
	}
}

func photoJPEGWithThumbnail(t *testing.T, frameMarker, thumbnailMarker byte) []byte {
	t.Helper()
	var src bytes.Buffer
	if err := jpeg.Encode(&src, image.NewGray(image.Rect(0, 0, 8, 6)), nil); err != nil {
		t.Fatal(err)
	}
	jpegPhoto := src.Bytes()
	frame := bytes.Index(jpegPhoto, []byte{0xff, 0xc0, 0, 11, 8})
	if frame < 0 {
		t.Fatal("baseline frame header missing from encoded JPEG")
	}
	thumbnail := bytes.Clone(jpegPhoto)
	thumbnail[frame+1] = thumbnailMarker
	jpegPhoto[frame+1] = frameMarker

	// Place the JPEG-coded JFXX thumbnail after the JFIF header.
	var result bytes.Buffer
	result.Write(jpegPhoto[:2])
	result.Write([]byte{0xff, 0xe0, 0, 16, 'J', 'F', 'I', 'F', 0, 1, 2, 0, 0, 1, 0, 1, 0, 0})
	const jfxxHeader = "JFXX\x00\x10"
	segmentLength := 2 + len(jfxxHeader) + len(thumbnail)
	result.Write([]byte{0xff, 0xe0, byte(segmentLength >> 8), byte(segmentLength)})
	result.WriteString(jfxxHeader)
	result.Write(thumbnail)
	result.Write(jpegPhoto[2:])
	return result.Bytes()
}

func TestReadPhotoRejects16BitPNGBeforeDecode(t *testing.T) {
	bounds := image.Rect(0, 0, 1, 1)
	opaque := image.NewRGBA64(bounds)
	opaque.SetRGBA64(0, 0, color.RGBA64{R: 1, A: 65535})
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	photoDecoders <- struct{}{}
	defer func() { <-photoDecoders }()
	for _, img := range []image.Image{image.NewGray16(bounds), opaque, image.NewNRGBA64(bounds)} {
		var src bytes.Buffer
		if err := png.Encode(&src, img); err != nil {
			t.Fatal(err)
		}
		photo, err := readPhoto(parsedPhoto(t, src.Bytes()).WithContext(ctx))
		if len(photo) != 0 || err == nil || !strings.Contains(err.Error(), "16 bits per channel") {
			t.Errorf("%T: got %d bytes and %v, want a 16-bit PNG error", img, len(photo), err)
		}
	}
}

func TestReadPhotoDecoderCancellationAndRelease(t *testing.T) {
	if got := cap(photoDecoders); got != 1 {
		t.Fatalf("photo decoder limit is %d, want 1", got)
	}
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewGray(image.Rect(0, 0, 8, 6))); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	photoDecoders <- struct{}{}
	_, err := readPhoto(parsedPhoto(t, src.Bytes()).WithContext(ctx))
	<-photoDecoders
	if !errors.Is(err, context.Canceled) {
		t.Errorf("waiting upload returned %v, want context cancellation", err)
	}

	// Keep a complete PNG header and omit the pixel data so full decoding fails.
	const pngHeaderSize = 33
	if _, err := readPhoto(parsedPhoto(t, src.Bytes()[:pngHeaderSize])); err == nil {
		t.Error("accepted a PNG with no pixel data")
	}
	if len(photoDecoders) != 0 {
		t.Fatal("failed decode kept the photo decoder slot")
	}
	if photo, err := readPhoto(parsedPhoto(t, src.Bytes())); len(photo) == 0 || err != nil {
		t.Errorf("next upload returned %d bytes and %v", len(photo), err)
	}
}

func parsedPhoto(t *testing.T, content []byte) *http.Request {
	t.Helper()
	r := photoForm(t, "/", content).WithContext(t.Context())
	if err := r.ParseMultipartForm(64 << 10); err != nil {
		t.Fatal(err)
	}
	return r
}
