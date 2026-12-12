package main

import (
	"bytes"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"image/png"
	"testing"

	"github.com/xuri/excelize/v2"
)

func jpegPhoto(t *testing.T, src image.Image, tiffHex string) upload {
	t.Helper()
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, src, nil); err != nil {
		t.Fatal(err)
	}
	photo := upload{mediaType: "image/jpeg", content: encoded.Bytes()}
	if tiffHex == "" {
		return photo
	}
	tiff, err := hex.DecodeString(tiffHex)
	if err != nil {
		t.Fatal(err)
	}
	var data bytes.Buffer
	data.Write(photo.content[:2])
	data.WriteString("\xff\xe1\x00\x05XMP") // Unrelated APP1 before EXIF.
	data.WriteString("\xff\xe1")
	data.Write(binary.BigEndian.AppendUint16(nil, uint16(8+len(tiff))))
	data.WriteString("Exif\x00\x00")
	data.Write(tiff)
	data.Write(photo.content[2:])
	photo.content = data.Bytes()
	return photo
}

func TestPurchasePhotoJPEGOrientation(t *testing.T) {
	// Four shades of red, A B above C D. A mirror preserves dimensions.
	src := image.NewRGBA(image.Rect(0, 0, 32, 16))
	for y := range 16 {
		for x := range 32 {
			i := src.PixOffset(x, y)
			src.Pix[i], src.Pix[i+3] = byte(32+64*(x/16)+128*(y/8)), 255
		}
	}
	check := func(tiff, corners string, want image.Point) {
		t.Helper()
		data, size, err := purchasePhotoThumbnail(jpegPhoto(t, src, tiff))
		if err != nil || size != want {
			t.Fatalf("EXIF %s: thumbnail size %v, want %v: %v", tiff, size, want, err)
		}
		img, err := png.Decode(bytes.NewReader(data))
		if err != nil || img.Bounds().Size() != want {
			t.Fatalf("EXIF %s: expected a %v PNG: %v", tiff, want, err)
		}
		var got [4]byte
		for i, p := range []image.Point{{0, 0}, {size.X - 1, 0}, {0, size.Y - 1}, {size.X - 1, size.Y - 1}} {
			r, _, _, alpha := img.At(p.X, p.Y).RGBA()
			if alpha != 0xffff {
				t.Fatalf("EXIF %s: missing pixel at %v", tiff, p)
			}
			got[i] = 'A' + byte(r>>14)
		}
		if string(got[:]) != corners {
			t.Fatalf("EXIF %s: corners %s, want %s", tiff, got, corners)
		}
	}
	for i, corners := range []string{"ABCD", "BADC", "DCBA", "CDAB", "ACBD", "CADB", "DBCA", "BDAC"} {
		orientation := i + 1
		want := src.Bounds().Size()
		if orientation >= 5 {
			want = image.Pt(16, 32)
		}
		check(fmt.Sprintf("49492a000800000001001201030001000000%02x00000000000000", orientation), corners, want)
	}
	for _, tiff := range []string{
		"", "49492a00", "49492a00ffffffff", "49492a000800000001001201",
		"49492a0008000000010012010400010000000600000000000000", // LONG instead of SHORT.
		"49492a0008000000010012010300020000000600000000000000", // Two values.
		"49492a0008000000010012010300010000000900000000000000", // Unknown orientation.
		// Only the embedded thumbnail (IFD1) is rotated.
		"49492a000800000001000001040001000000200000001a000000010012010300010000000600000000000000",
	} {
		check(tiff, "ABCD", src.Bounds().Size())
	}
}

func TestPurchaseLabelPortraitJPEG(t *testing.T) {
	// Big-endian TIFF, IFD0 offset 10, width followed by orientation 6 (90° clockwise).
	photo := jpegPhoto(t, image.NewGray(image.Rect(0, 0, 1024, 512)),
		"4d4d002a0000000a0000000201000004000000010000040001120003000000010006000000000000")
	order := purchaseLabelSnapshot{
		purchaseOrder: purchaseOrder{Lines: []purchaseLine{{SKUCode: "BOX", SKUName: "收纳盒", Quantity: 1}}},
		photos:        []purchaseLabelPhoto{{upload: photo}},
	}
	content, err := order.workbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(content)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	pictures, err := book.GetPictures(purchaseLabelSheet, "D2")
	if err != nil || len(pictures) != 1 {
		t.Fatalf("expected one SKU photo: %v", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(pictures[0].File))
	if err != nil || config.Width != 384 || config.Height != 768 {
		t.Fatalf("embedded photo is %d × %d, want 384 × 768: %v", config.Width, config.Height, err)
	}
	format := pictures[0].Format
	if format.OffsetX != purchaseLabelImagePadding+purchaseLabelImageSize/4 || format.OffsetY != purchaseLabelImagePadding {
		t.Fatalf("portrait preview is not centered: %+v", format)
	}
}
