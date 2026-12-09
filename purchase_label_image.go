package main

import (
	"bytes"
	"compress/gzip"
	"embed"
	"errors"
	"image"
	"image/png"
	"io"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

//go:embed fonts/*.ttf.gz fonts/*-OFL.txt
var purchaseLabelAssets embed.FS

var purchaseLabelFonts = sync.OnceValues(func() ([2]*opentype.Font, error) {
	var fonts [2]*opentype.Font
	for index, path := range [2]string{"fonts/NotoSansSC-Regular.ttf.gz", "fonts/NotoEmoji-Regular.ttf.gz"} {
		var err error
		fonts[index], err = parsePurchaseLabelFont(path)
		if err != nil {
			return fonts, err
		}
	}
	return fonts, nil
})

func parsePurchaseLabelFont(path string) (*opentype.Font, error) {
	file, err := purchaseLabelAssets.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	data, err := io.ReadAll(reader)
	if err != nil {
		return nil, err
	}
	return opentype.Parse(data)
}

type purchaseLabelFace struct {
	font.Face
	emoji font.Face
}

func newPurchaseLabelFace(size float64) (purchaseLabelFace, error) {
	fonts, err := purchaseLabelFonts()
	if err != nil {
		return purchaseLabelFace{}, err
	}
	options := &opentype.FaceOptions{Size: size, DPI: 72}
	text, err := opentype.NewFace(fonts[0], options)
	if err != nil {
		return purchaseLabelFace{}, err
	}
	emoji, err := opentype.NewFace(fonts[1], options)
	if err != nil {
		text.Close()
		return purchaseLabelFace{}, err
	}
	return purchaseLabelFace{Face: text, emoji: emoji}, nil
}

func (face purchaseLabelFace) forRune(r rune) font.Face {
	if _, ok := face.Face.GlyphAdvance(r); !ok {
		if _, ok := face.emoji.GlyphAdvance(r); ok {
			return face.emoji
		}
	}
	return face.Face
}

func (face purchaseLabelFace) Glyph(dot fixed.Point26_6, r rune) (image.Rectangle, image.Image, image.Point, fixed.Int26_6, bool) {
	return face.forRune(r).Glyph(dot, r)
}

func (face purchaseLabelFace) GlyphBounds(r rune) (fixed.Rectangle26_6, fixed.Int26_6, bool) {
	return face.forRune(r).GlyphBounds(r)
}

func (face purchaseLabelFace) GlyphAdvance(r rune) (fixed.Int26_6, bool) {
	return face.forRune(r).GlyphAdvance(r)
}

func (face purchaseLabelFace) Kern(left, right rune) fixed.Int26_6 {
	if leftFace := face.forRune(left); leftFace == face.forRune(right) {
		return leftFace.Kern(left, right)
	}
	return 0
}

func (face purchaseLabelFace) Close() error {
	face.emoji.Close()
	return face.Face.Close()
}

const (
	purchaseLabelPixels       = 472
	purchaseLabelTextMargin   = 16
	purchaseLabelBottomMargin = 8
	purchaseLabelQRTextGap    = 2
	purchaseLabelNameGap      = 6
	purchaseCaptionGap        = 5
)

type purchaseCaptionLine struct {
	text   string
	bounds fixed.Rectangle26_6
}

func renderPurchaseLabel(qr *image.Paletted, code, name string) (*image.Gray, error) {
	for size := 30; size >= 14; size -= 2 {
		label, err := composePurchaseLabel(qr, code, name, size)
		if err != nil {
			return nil, err
		}
		if label != nil {
			return label, nil
		}
	}
	return nil, errors.New("SKU 编码和名称无法放入标签图片")
}

func encodeLabelPNG(img *image.Gray) ([]byte, error) {
	var result bytes.Buffer
	if err := png.Encode(&result, img); err != nil {
		return nil, err
	}
	return result.Bytes(), nil
}

func composePurchaseLabel(qr *image.Paletted, code, name string, size int) (*image.Gray, error) {
	codeFace, err := newPurchaseLabelFace(float64(size))
	if err != nil {
		return nil, err
	}
	defer codeFace.Close()
	nameFace, err := newPurchaseLabelFace(float64(size - 4))
	if err != nil {
		return nil, err
	}
	defer nameFace.Close()

	const width = purchaseLabelPixels - 2*purchaseLabelTextMargin
	codeLines, codeHeight := measurePurchaseCaption(codeFace, code, width, purchaseCaptionGap)
	nameLines, nameHeight := measurePurchaseCaption(nameFace, name, width, purchaseCaptionGap)
	captionHeight := codeHeight + purchaseLabelNameGap + nameHeight
	qrBudget := purchaseLabelPixels - purchaseLabelBottomMargin - purchaseLabelQRTextGap - captionHeight
	if qrBudget < 256 {
		return nil, nil
	}
	// Use whole modules so there is no extra padding or interpolation inside the QR image.
	modules := qr.Bounds().Dx()
	qrSize := (qrBudget / modules) * modules
	qrTop := min(4, (qrBudget-qrSize)/2)
	label := image.NewGray(image.Rect(0, 0, purchaseLabelPixels, purchaseLabelPixels))
	draw.Draw(label, label.Bounds(), image.White, image.Point{}, draw.Src)
	drawLabelQR(label, qr, qrTop, qrSize)
	captionTop := qrTop + qrSize + purchaseLabelQRTextGap
	drawPurchaseCaption(label, captionTop, codeFace, codeLines, purchaseCaptionGap)
	drawPurchaseCaption(label, captionTop+codeHeight+purchaseLabelNameGap, nameFace, nameLines, purchaseCaptionGap)
	return label, nil
}

func drawLabelQR(dst *image.Gray, qr *image.Paletted, top, size int) {
	left := (dst.Bounds().Dx() - size) / 2
	target := image.Rect(left, top, left+size, top+size)
	draw.NearestNeighbor.Scale(dst, target, qr, qr.Bounds(), draw.Src, nil)
}

func measurePurchaseCaption(face font.Face, value string, width, gap int) ([]purchaseCaptionLine, int) {
	textLines := wrapPurchaseLabelText(face, value, fixed.I(width))
	lines := make([]purchaseCaptionLine, 0, len(textLines))
	height := gap * (len(textLines) - 1)
	for _, text := range textLines {
		bounds, _ := font.BoundString(face, text)
		lines = append(lines, purchaseCaptionLine{text: text, bounds: bounds})
		height += bounds.Max.Y.Ceil() - bounds.Min.Y.Floor()
	}
	return lines, height
}

func drawPurchaseCaption(label *image.Gray, top int, face font.Face, lines []purchaseCaptionLine, gap int) {
	drawer := font.Drawer{Dst: label, Src: image.Black, Face: face}
	for _, line := range lines {
		bounds := line.bounds
		x := (fixed.I(label.Bounds().Dx()) - bounds.Max.X - bounds.Min.X) / 2
		baseline := top - bounds.Min.Y.Floor()
		drawer.Dot = fixed.Point26_6{X: x, Y: fixed.I(baseline)}
		drawer.DrawString(line.text)
		top = baseline + bounds.Max.Y.Ceil() + gap
	}
}

func wrapPurchaseLabelText(face font.Face, value string, maxWidth fixed.Int26_6) []string {
	text := strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ").Replace(value)
	var lines []string
	for {
		line, rest := splitLabelLine(face, text, maxWidth, false)
		lines = append(lines, line)
		if rest == "" {
			return lines
		}
		text = rest
	}
}

// Return the longest fitting prefix. On shipping marks prefer a whole word;
// SKU identifiers still wrap at rune boundaries without changing any characters.
func splitLabelLine(face font.Face, text string, limit fixed.Int26_6, preferWords bool) (string, string) {
	var width fixed.Int26_6
	var prev rune
	lastSpace := 0
	hasWord := false
	for i, r := range text {
		advance, _ := face.GlyphAdvance(r)
		if i > 0 {
			kern := face.Kern(prev, r)
			if width+kern+advance > limit {
				if lastSpace > 0 {
					i = lastSpace
				}
				return text[:i], text[i:]
			}
			width += kern
		}
		width += advance
		prev = r
		if preferWords {
			if r != ' ' {
				hasWord = true
			} else if hasWord {
				lastSpace = i + 1
			}
		}
	}
	return text, ""
}
