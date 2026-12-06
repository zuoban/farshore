package main

import (
	"encoding/hex"
	"testing"
)

const losslessWebPHex = "524946461a000000574542505650384c0d0000002f01400010071011118888fe0700"

func TestWebPDimensions(t *testing.T) {
	const lossy = "524946463c000000574542505650382030000000d001009d012a0200020002003425a00274ba01f80003b000fef0c40bff20b96175c8d7ff203fe407fc80fff8f2000000"
	const transparent = "524946465c00000057454250565038580a00000010000000010000010000414c50480500000000ff000000005650382030000000d001009d012a0200020002003425a00274ba01f80003b000fef0c40bff20b96175c8d7ff203fe407fc80fff8f2000000"
	const animated = "524946468400000057454250565038580a00000002000000010000010000414e494d06000000ffffffff0000" +
		"414e4d4628000000000000000000010000010000640000005650384c0f0000002f014000000710fd8ffe0722a2ff0100" +
		"414e4d4628000000000000000000010000010000640000005650384c0f0000002f014000000710d1fffe0722a2ff0100"
	for _, sample := range []struct {
		name, encoded string
		size          int
	}{
		{"lossy", lossy, 2},
		{"lossless", losslessWebPHex, 2},
		{"transparent", transparent, 2},
		{"animated", animated, 2},
		{"truncated", animated[:len(animated)-4], 0},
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
			if sample.size > 0 {
				if _, _, _, err := purchasePhotoThumbnail(upload{mediaType: "image/webp", content: content}); err != nil {
					t.Fatalf("could not thumbnail %s WebP: %v", sample.name, err)
				}
			}
		})
	}
}
