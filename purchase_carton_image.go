package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"hash/crc32"
	"image"
	"image/png"
	"strings"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/math/fixed"
)

const (
	cartonDPI        = 300
	cartonWidthMM    = 148
	cartonHeightMM   = 210
	cartonPageWidth  = (cartonWidthMM*cartonDPI*10 + 127) / 254
	cartonPageHeight = (cartonHeightMM*cartonDPI*10 + 127) / 254
)

func cartonPixels(mm int) int { return (mm*cartonDPI*10 + 127) / 254 }

type purchaseCartonMark struct {
	canvas      *image.Gray
	detailTop   int
	description string
}

var errCartonMarkTooLong = errors.New("唛头文字过多，无法清晰排入一张 A5 箱唛；请精简文字或空行，重新选择唛头并保存采购单")

func newPurchaseCartonMark(mark *shippingMark) (*purchaseCartonMark, error) {
	if mark == nil || strings.TrimSpace(mark.Text) == "" {
		return nil, nil
	}
	text := strings.NewReplacer("\r\n", "\n", "\r", "\n", "\t", "    ").Replace(mark.Text)
	for _, points := range [...]int{34, 30, 26, 22, 18, 15, 12, 10} {
		face, err := newPurchaseLabelFace(float64(points) * cartonDPI / 72)
		if err != nil {
			return nil, err
		}
		page := layoutCartonHeading(face, text)
		face.Close()
		if page != nil {
			page.description = mark.Name + "：" + mark.Text
			return page, nil
		}
	}
	return nil, errCartonMarkTooLong
}

func layoutCartonHeading(face font.Face, text string) *purchaseCartonMark {
	inset := cartonPixels(9)
	width := fixed.I(cartonPageWidth - 2*inset)
	metrics := face.Metrics()
	step := metrics.Height.Ceil()
	maxLines := (cartonPixels(98) - 2*inset) / step
	var lines []string
	var blockWidth fixed.Int26_6
	for paragraph := range strings.SplitSeq(text, "\n") {
		for {
			if len(lines) == maxLines {
				return nil
			}
			line, rest := splitLabelLine(face, paragraph, width, true)
			lines = append(lines, line)
			blockWidth = max(blockWidth, font.MeasureString(face, line))
			if rest == "" {
				break
			}
			paragraph = rest
		}
	}
	height := len(lines) * step
	divider := max(cartonPixels(74), height+2*inset)
	canvas := image.NewGray(image.Rect(0, 0, cartonPageWidth, cartonPageHeight))
	draw.Draw(canvas, canvas.Bounds(), image.White, image.Point{}, draw.Src)
	// Center one text block, not each line: user-supplied indents stay aligned.
	drawer := font.Drawer{Dst: canvas, Src: image.Black, Face: face}
	x := (fixed.I(cartonPageWidth) - blockWidth) / 2
	baseline := (divider-height)/2 + metrics.Ascent.Ceil()
	for _, line := range lines {
		drawer.Dot = fixed.Point26_6{X: x, Y: fixed.I(baseline)}
		drawer.DrawString(line)
		baseline += step
	}
	draw.Draw(canvas, image.Rect(inset, divider, cartonPageWidth-inset, divider+3), image.Black, image.Point{}, draw.Src)
	return &purchaseCartonMark{canvas: canvas, detailTop: divider + cartonPixels(4)}
}

func (mark *purchaseCartonMark) withLabel(qr *image.Paletted, code, name, packing string) ([]byte, error) {
	for _, points := range [...][2]int{{20, 15}, {17, 13}, {14, 11}, {12, 10}} {
		ok, err := mark.drawSKU(qr, code, name, packing, points[0], points[1])
		if err != nil {
			return nil, err
		}
		if ok {
			return encodeCartonPNG(mark.canvas)
		}
	}
	return nil, errors.New("SKU 编码、名称和装箱数无法放入 A5 箱唛")
}

func (mark *purchaseCartonMark) drawSKU(qr *image.Paletted, code, name, packing string, codePt, namePt int) (bool, error) {
	codeFace, err := newPurchaseLabelFace(float64(codePt) * cartonDPI / 72)
	if err != nil {
		return false, err
	}
	defer codeFace.Close()
	nameFace, err := newPurchaseLabelFace(float64(namePt) * cartonDPI / 72)
	if err != nil {
		return false, err
	}
	defer nameFace.Close()

	inset, lineGap := cartonPixels(9), cartonPixels(1)
	width := cartonPageWidth - 2*inset
	codeLines, codeHeight := measurePurchaseCaption(codeFace, code, width, lineGap)
	nameLines, nameHeight := measurePurchaseCaption(nameFace, name, width, lineGap)
	packingLines, packingHeight := measurePurchaseCaption(nameFace, packing, width, lineGap)
	qrGap, captionGap := cartonPixels(3), cartonPixels(2)
	captionHeight := qrGap + codeHeight + captionGap + nameHeight + captionGap + packingHeight
	room := cartonPageHeight - inset - mark.detailTop
	modules := qr.Bounds().Dx()
	size := min(cartonPixels(84), room-captionHeight) / modules * modules
	if size < cartonPixels(45) {
		return false, nil
	}

	// Reuse the order heading, but erase all details from the previous SKU.
	detail := image.Rect(0, mark.detailTop, cartonPageWidth, cartonPageHeight)
	draw.Draw(mark.canvas, detail, image.White, image.Point{}, draw.Src)
	top := mark.detailTop + (room-size-captionHeight)/2
	drawLabelQR(mark.canvas, qr, top, size)
	top += size + qrGap
	drawPurchaseCaption(mark.canvas, top, codeFace, codeLines, lineGap)
	top += codeHeight + captionGap
	drawPurchaseCaption(mark.canvas, top, nameFace, nameLines, lineGap)
	drawPurchaseCaption(mark.canvas, top+nameHeight+captionGap, nameFace, packingLines, lineGap)
	return true, nil
}

// Go's PNG encoder omits physical units. Insert pHYs after IHDR so the artwork
// keeps its A5 dimensions when saved out of Excel, not just its aspect ratio.
func encodeCartonPNG(img *image.Gray) ([]byte, error) {
	const header = 8 + 12 + 13 // PNG signature and mandatory IHDR chunk
	var resolution [12 + 9]byte
	var out bytes.Buffer
	out.Write(resolution[:]) // reserve room so the compressed image never needs moving
	encoder := png.Encoder{CompressionLevel: png.BestSpeed}
	if err := encoder.Encode(&out, img); err != nil {
		return nil, err
	}
	data := out.Bytes()
	copy(data[:header], data[len(resolution):len(resolution)+header])
	chunk := data[header : header+len(resolution)]
	binary.BigEndian.PutUint32(chunk, 9)
	copy(chunk[4:], "pHYs")
	const pixelsPerMetre = (cartonDPI*10000 + 127) / 254
	binary.BigEndian.PutUint32(chunk[8:], pixelsPerMetre)
	binary.BigEndian.PutUint32(chunk[12:], pixelsPerMetre)
	chunk[16] = 1 // metres
	binary.BigEndian.PutUint32(chunk[17:], crc32.ChecksumIEEE(chunk[4:17]))
	return data, nil
}
