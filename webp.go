package main

import "encoding/binary"

func webPDimensions(content []byte) (width, height int) {
	if len(content) < 12 || string(content[:4]) != "RIFF" || string(content[8:12]) != "WEBP" {
		return 0, 0
	}
	size := binary.LittleEndian.Uint32(content[4:8])
	if size < 4 || uint64(size) > uint64(len(content)-8) {
		return 0, 0
	}
	kind, chunk, remaining := nextWebPChunk(content[12 : 8+int(size)])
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

func validWebPFrame(frame []byte, canvasWidth, canvasHeight int) bool {
	if len(frame) < 16 {
		return false
	}
	left, top := 2*webPUint24(frame[:3]), 2*webPUint24(frame[3:6])
	width, height := webPUint24(frame[6:9])+1, webPUint24(frame[9:12])+1
	if left+width > canvasWidth || top+height > canvasHeight {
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

func webPUint24(content []byte) int {
	return int(content[0]) | int(content[1])<<8 | int(content[2])<<16
}
