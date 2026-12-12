package main

import (
	"encoding/binary"
	"image"
)

func webPChunks(content []byte) []byte {
	if len(content) < 12 || string(content[:4]) != "RIFF" || string(content[8:12]) != "WEBP" {
		return nil
	}
	size := binary.LittleEndian.Uint32(content[4:8])
	if size < 4 || uint64(size) > uint64(len(content)-8) {
		return nil
	}
	return content[12 : 8+int(size)]
}

func webPDimensions(content []byte) (width, height int) {
	kind, chunk, remaining := nextWebPChunk(webPChunks(content))
	if kind != "VP8X" {
		return webPBitstreamDimensions(kind, chunk)
	}
	if len(chunk) != 10 {
		return 0, 0
	}
	width, height = webPUint24(chunk[4:7])+1, webPUint24(chunk[7:10])+1
	animated := chunk[0]&0x02 != 0
	hasAnimation, hasImage := false, false
	for len(remaining) > 0 {
		kind, chunk, remaining = nextWebPChunk(remaining)
		switch kind {
		case "":
			return 0, 0
		case "ANIM":
			if !animated || hasAnimation || len(chunk) != 6 {
				return 0, 0
			}
			hasAnimation = true
		case "ANMF":
			if !hasAnimation || !validWebPFrame(chunk, width, height) {
				return 0, 0
			}
			hasImage = true
		case "VP8 ", "VP8L":
			imageWidth, imageHeight := webPBitstreamDimensions(kind, chunk)
			if animated || hasImage || imageWidth != width || imageHeight != height {
				return 0, 0
			}
			hasImage = true
		}
	}
	if !hasImage {
		return 0, 0
	}
	return width, height
}

// ANMF stores both offsets in units of two pixels.
func webPFrameOffset(frame []byte) image.Point {
	return image.Pt(2*webPUint24(frame[:3]), 2*webPUint24(frame[3:6]))
}

func validWebPFrame(frame []byte, canvasWidth, canvasHeight int) bool {
	if len(frame) < 16 {
		return false
	}
	offset := webPFrameOffset(frame)
	width, height := webPUint24(frame[6:9])+1, webPUint24(frame[9:12])+1
	if offset.X+width > canvasWidth || offset.Y+height > canvasHeight {
		return false
	}
	hasImage := false
	for remaining := frame[16:]; len(remaining) > 0; {
		kind, chunk, rest := nextWebPChunk(remaining)
		switch kind {
		case "":
			return false
		case "VP8 ", "VP8L":
			imageWidth, imageHeight := webPBitstreamDimensions(kind, chunk)
			if hasImage || imageWidth != width || imageHeight != height {
				return false
			}
			hasImage = true
		}
		remaining = rest
	}
	return hasImage
}

func nextWebPChunk(content []byte) (kind string, chunk, remaining []byte) {
	if len(content) < 8 {
		return "", nil, nil
	}
	size := uint64(binary.LittleEndian.Uint32(content[4:8]))
	padded := size + size%2
	if padded > uint64(len(content)-8) {
		return "", nil, nil
	}
	return string(content[:4]), content[8 : 8+int(size)], content[8+int(padded):]
}

func webPBitstreamDimensions(kind string, chunk []byte) (width, height int) {
	switch kind {
	case "VP8 ":
		if len(chunk) > 10 && chunk[0]&1 == 0 && string(chunk[3:6]) == "\x9d\x01\x2a" {
			return int(binary.LittleEndian.Uint16(chunk[6:8]) & 0x3fff),
				int(binary.LittleEndian.Uint16(chunk[8:10]) & 0x3fff)
		}
	case "VP8L":
		if len(chunk) > 5 && chunk[0] == 0x2f && chunk[4]>>5 == 0 {
			bits := binary.LittleEndian.Uint32(chunk[1:5])
			return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1
		}
	}
	return 0, 0
}

// webPFirstFrame wraps the first animation frame as a still WebP and keeps its canvas offset.
func webPFirstFrame(content []byte, canvas image.Point) ([]byte, image.Point, error) {
	kind, extended, remaining := nextWebPChunk(webPChunks(content))
	if kind == "" {
		return nil, image.Point{}, image.ErrFormat
	}
	if kind != "VP8X" || len(extended) != 10 || extended[0]&0x02 == 0 {
		return content, image.Point{}, nil
	}
	for len(remaining) > 0 {
		kind, frame, rest := nextWebPChunk(remaining)
		if kind == "ANMF" {
			if !validWebPFrame(frame, canvas.X, canvas.Y) {
				return nil, image.Point{}, image.ErrFormat
			}
			still := make([]byte, 30, 30+len(frame)-16)
			copy(still, "RIFF\x00\x00\x00\x00WEBPVP8X\x0a\x00\x00\x00")
			first, _, _ := nextWebPChunk(frame[16:])
			if first == "ALPH" {
				still[20] = 0x10
			}
			copy(still[24:30], frame[6:12])
			still = append(still, frame[16:]...)
			binary.LittleEndian.PutUint32(still[4:8], uint32(len(still)-8))
			return still, webPFrameOffset(frame), nil
		}
		remaining = rest
	}
	return nil, image.Point{}, image.ErrFormat
}

func webPUint24(content []byte) int {
	return int(content[0]) | int(content[1])<<8 | int(content[2])<<16
}
