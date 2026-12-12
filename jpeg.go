package main

import (
	"bytes"
	"encoding/binary"
	"image"

	"golang.org/x/image/draw"
	"golang.org/x/image/math/f64"
)

// Read only the metadata before the first scan. An unreadable EXIF block
// should not prevent an otherwise decodable photo from appearing in Excel.
func jpegOrientation(data []byte) uint16 {
	if len(data) < 2 || data[0] != 0xff || data[1] != 0xd8 {
		return 1
	}
	data = data[2:]
	for len(data) >= 4 && data[0] == 0xff {
		marker := data[1]
		if marker == 0xff { // Marker padding.
			data = data[1:]
			continue
		}
		if marker == 0xda || marker == 0xd9 { // Start of scan or end of image.
			break
		}
		size := int(binary.BigEndian.Uint16(data[2:4]))
		if size < 2 || size > len(data)-2 {
			break
		}
		segment := data[4 : 2+size]
		if marker == 0xe1 && bytes.HasPrefix(segment, []byte("Exif\x00\x00")) {
			return exifOrientation(segment[6:])
		}
		data = data[2+size:]
	}
	return 1
}

func exifOrientation(tiff []byte) uint16 {
	if len(tiff) < 8 {
		return 1
	}
	var order binary.ByteOrder
	switch string(tiff[:4]) {
	case "II\x2a\x00":
		order = binary.LittleEndian
	case "MM\x00\x2a":
		order = binary.BigEndian
	default:
		return 1
	}
	// Only IFD0 describes the main photo. Later directories can describe thumbnails.
	offset := order.Uint32(tiff[4:8])
	if offset < 8 || offset > uint32(len(tiff)-2) {
		return 1
	}
	directory := tiff[offset:]
	count := int(order.Uint16(directory))
	entries := directory[2:]
	if count > len(entries)/12 {
		return 1
	}
	for range count {
		// Orientation (0x0112) is a single SHORT stored inline.
		if order.Uint16(entries) == 0x0112 && order.Uint16(entries[2:]) == 3 && order.Uint32(entries[4:]) == 1 {
			return order.Uint16(entries[8:])
		}
		entries = entries[12:]
	}
	return 1
}

func orientJPEG(src image.Image, data []byte) image.Image {
	orientation := jpegOrientation(data)
	if orientation < 2 || orientation > 8 {
		return src
	}
	size := src.Bounds().Size()
	w, h := float64(size.X), float64(size.Y)
	// Exact pixel permutations in EXIF order. Orientations 5–8 exchange axes.
	transforms := [...]f64.Aff3{
		2: {-1, 0, w, 0, 1, 0},
		3: {-1, 0, w, 0, -1, h},
		4: {1, 0, 0, 0, -1, h},
		5: {0, 1, 0, 1, 0, 0},
		6: {0, -1, h, 1, 0, 0},
		7: {0, -1, h, -1, 0, w},
		8: {0, 1, 0, -1, 0, w},
	}
	if orientation >= 5 {
		size.X, size.Y = size.Y, size.X
	}
	dst := image.NewRGBA(image.Rectangle{Max: size})
	draw.NearestNeighbor.Transform(dst, transforms[orientation], src, src.Bounds(), draw.Src, nil)
	return dst
}
