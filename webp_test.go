package main

import (
	"bytes"
	"encoding/hex"
	"image"
	"image/png"
	"testing"
)

const losslessWebPHex = "524946461a000000574542505650384c0d0000002f01400010071011118888fe0700"

const animatedWebPHex = "524946468400000057454250565038580a00000002000000010000010000414e494d06000000ffffffff0000" +
	"414e4d4628000000000000000000010000010000640000005650384c0f0000002f014000000710fd8ffe0722a2ff0100" +
	"414e4d4628000000000000000000010000010000640000005650384c0f0000002f014000000710d1fffe0722a2ff0100"

func TestWebPDimensions(t *testing.T) {
	const lossy = "524946463c000000574542505650382030000000d001009d012a0200020002003425a00274ba01f80003b000fef0c40bff20b96175c8d7ff203fe407fc80fff8f2000000"
	const transparent = "524946465c00000057454250565038580a00000010000000010000010000414c50480500000000ff000000005650382030000000d001009d012a0200020002003425a00274ba01f80003b000fef0c40bff20b96175c8d7ff203fe407fc80fff8f2000000"
	for _, sample := range []struct {
		name, encoded string
		size          int
	}{
		{"lossy", lossy, 2},
		{"lossless", losslessWebPHex, 2},
		{"transparent", transparent, 2},
		{"animated", animatedWebPHex, 2},
		{"truncated", animatedWebPHex[:len(animatedWebPHex)-4], 0},
		{"frames beyond RIFF size", animatedWebPHex[:8] + "24000000" + animatedWebPHex[16:], 0},
		{"missing image chunk", "524946461600000057454250565038580a00000010000000010000010000", 0},
		{"invalid chunk size", "524946461a000000574542505650384cffffffff" + losslessWebPHex[40:], 0},
	} {
		t.Run(sample.name, func(t *testing.T) {
			content, err := hex.DecodeString(sample.encoded)
			if err != nil {
				t.Fatal(err)
			}
			width, height := webPDimensions(content)
			if width != sample.size || height != sample.size {
				t.Fatalf("got %d × %d, want %d × %d", width, height, sample.size, sample.size)
			}
			_, _, err = purchasePhotoThumbnail(upload{mediaType: "image/webp", content: content})
			if (err == nil) != (sample.size > 0) {
				t.Fatalf("unexpected thumbnail result for %s WebP: %v", sample.name, err)
			}
		})
	}
}

func TestPurchasePhotoWebPCanvas(t *testing.T) {
	content, err := hex.DecodeString(animatedWebPHex)
	if err != nil {
		t.Fatal(err)
	}
	content[24], content[27] = 7, 5 // VP8X canvas 8 × 6.
	content[52], content[55] = 2, 1 // First 2 × 2 frame at (4, 2), second at (0, 0).
	photo := upload{mediaType: "image/webp", content: content}
	data, size, err := purchasePhotoThumbnail(photo)
	if err != nil || size != image.Pt(8, 6) {
		t.Fatalf("got canvas %v, want 8 × 6: %v", size, err)
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil || img.Bounds().Size() != size {
		t.Fatalf("expected a PNG matching the canvas: %v", err)
	}
	for y := range size.Y {
		for x := range size.X {
			_, _, _, alpha := img.At(x, y).RGBA()
			if (alpha != 0) != image.Pt(x, y).In(image.Rect(4, 2, 6, 4)) {
				t.Fatalf("unexpected alpha %d at (%d, %d)", alpha, x, y)
			}
		}
	}
	content[52] = 4
	if _, _, err := purchasePhotoThumbnail(photo); err == nil {
		t.Fatal("accepted a frame outside the canvas")
	}
	content[52], content[25] = 2, 64 // Width 16392, with a valid small frame.
	if _, _, err := purchasePhotoThumbnail(photo); err == nil {
		t.Fatal("accepted an oversized canvas")
	}
}
