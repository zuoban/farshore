package main

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func skuLabelQR(ctx *gin.Context) {
	code := ctx.Query("code")
	if code == "" || !fits(code, 80) {
		badRequest(ctx, errors.New("SKU 编码不能为空或超过 80 字"))
		return
	}

	size := 384
	if raw := ctx.Query("size"); raw != "" {
		var err error
		size, err = strconv.Atoi(raw)
		if err != nil || size < 256 || size > 420 {
			badRequest(ctx, errors.New("二维码尺寸须为 256 到 420 像素"))
			return
		}
	}
	content, err := encodeSKUQR(code, size)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Data(http.StatusOK, "image/png", content)
}

func encodeSKUQR(code string, size int) ([]byte, error) {
	img, err := drawSKUQR(code, size)
	if err != nil {
		return nil, err
	}
	var content bytes.Buffer
	if err := png.Encode(&content, img); err != nil {
		return nil, err
	}
	return content.Bytes(), nil
}

func drawSKUQR(code string, size int) (*image.Paletted, error) {
	matrix, err := qrcode.NewQRCodeWriter().Encode(code, gozxing.BarcodeFormat_QR_CODE, size, size, map[gozxing.EncodeHintType]any{
		gozxing.EncodeHintType_CHARACTER_SET:    "UTF-8",
		gozxing.EncodeHintType_ERROR_CORRECTION: "M",
		gozxing.EncodeHintType_MARGIN:           4,
	})
	if err != nil {
		return nil, err
	}
	img := image.NewPaletted(image.Rect(0, 0, matrix.GetWidth(), matrix.GetHeight()), color.Palette{color.White, color.Black})
	for y := range matrix.GetHeight() {
		for x := range matrix.GetWidth() {
			if matrix.Get(x, y) {
				img.SetColorIndex(x, y, 1)
			}
		}
	}
	return img, nil
}
