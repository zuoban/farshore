package main

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

const (
	purchaseLabelSheet        = "采购单标签"
	purchaseLabelImageSize    = 192
	purchaseLabelImagePadding = 8
)

func (data *store) exportPurchaseLabels(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	content, err := data.purchaseLabelWorkbook(ctx.Request.Context(), id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="CG-%06d-labels.xlsx"`, id))
	ctx.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", content.Bytes())
}

func (data *store) purchaseLabelWorkbook(ctx context.Context, id int64) (*bytes.Buffer, error) {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	order, err := readPurchaseOrder(ctx, tx, id)
	if err != nil {
		return nil, err
	}

	book := excelize.NewFile()
	defer book.Close()
	if err := formatPurchaseLabelSheet(book, len(order.Lines)); err != nil {
		return nil, err
	}
	for index, line := range order.Lines {
		file, err := readPurchaseLineImage(ctx, tx, id, line.Number)
		if err != nil {
			return nil, err
		}
		if err := writePurchaseLabelRow(book, index+2, line, file); err != nil {
			return nil, err
		}
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return book.WriteToBuffer()
}

func formatPurchaseLabelSheet(book *excelize.File, lines int) error {
	const sheet = purchaseLabelSheet
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	for index, width := range []float64{38, 32, 29, 28, 12, 29} {
		column := string(rune('A' + index))
		if err := book.SetColWidth(sheet, column, column, width); err != nil {
			return err
		}
	}
	if err := book.SetRowHeight(sheet, 1, 25); err != nil {
		return err
	}
	if err := book.SetSheetRow(sheet, "A1", &[]string{"商品名称", "SKU 名称", "SKU 图片", "SKU 编码", "采购数量", "标签"}); err != nil {
		return err
	}
	header, err := book.NewStyle(&excelize.Style{
		Font:      &excelize.Font{Bold: true, Color: "FFFFFF"},
		Fill:      excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"363D36"}},
		Alignment: &excelize.Alignment{Vertical: "center"},
	})
	if err != nil {
		return err
	}
	if err := book.SetCellStyle(sheet, "A1", "F1", header); err != nil {
		return err
	}
	if lines == 0 {
		return nil
	}
	body, err := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}})
	if err != nil {
		return err
	}
	return book.SetCellStyle(sheet, "A2", "E"+strconv.Itoa(lines+1), body)
}

func writePurchaseLabelRow(book *excelize.File, row int, line purchaseLine, file upload) error {
	const sheet = purchaseLabelSheet
	rowNumber := strconv.Itoa(row)
	label, err := encodePurchaseLabel(line.SKUCode, line.SKUName)
	if err != nil {
		return err
	}
	const rowHeight = (purchaseLabelImageSize + 2*purchaseLabelImagePadding) * 0.75
	if err := book.SetRowHeight(sheet, row, rowHeight); err != nil {
		return err
	}
	var photoStatus any = "无 SKU 图片"
	if len(file.content) > 0 {
		photo, offsetX, offsetY, err := purchasePhotoThumbnail(file)
		if err != nil {
			photoStatus = "SKU 图片无法读取"
		} else {
			photoStatus = nil
			if err := addPurchaseLabelPicture(book, "C"+rowNumber, line.SKUName, photo, 1, offsetX, offsetY); err != nil {
				return err
			}
		}
	}
	values := []any{line.ProductName, line.SKUName, photoStatus, line.SKUCode, line.Quantity}
	if err := book.SetSheetRow(sheet, "A"+rowNumber, &values); err != nil {
		return err
	}
	const scale = float64(purchaseLabelImageSize) / purchaseLabelPixels
	return addPurchaseLabelPicture(book, "F"+rowNumber, line.SKUCode+" · "+line.SKUName, label, scale, purchaseLabelImagePadding, purchaseLabelImagePadding)
}

func addPurchaseLabelPicture(book *excelize.File, cell, alt string, data []byte, scale float64, offsetX, offsetY int) error {
	return book.AddPictureFromBytes(purchaseLabelSheet, cell, &excelize.Picture{
		Extension: ".png",
		File:      data,
		Format: &excelize.GraphicOptions{
			AltText: alt, Positioning: "oneCell", LockAspectRatio: true,
			ScaleX: scale, ScaleY: scale, OffsetX: offsetX, OffsetY: offsetY,
		},
	})
}

func purchasePhotoThumbnail(file upload) ([]byte, int, int, error) {
	content := file.content
	if file.mediaType == "image/webp" {
		content = webPFirstFrame(content)
	}
	config, _, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, 0, 0, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 16000 || config.Height > 16000 ||
		int64(config.Width)*int64(config.Height) > 40_000_000 {
		return nil, 0, 0, fmt.Errorf("采购单 SKU 图片尺寸无效")
	}
	original, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, 0, 0, err
	}
	bounds := original.Bounds()
	longest := max(purchaseLabelImageSize, bounds.Dx(), bounds.Dy())
	width := max(1, bounds.Dx()*purchaseLabelImageSize/longest)
	height := max(1, bounds.Dy()*purchaseLabelImageSize/longest)
	thumbnail := image.NewNRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(thumbnail, thumbnail.Bounds(), original, bounds, draw.Src, nil)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, thumbnail); err != nil {
		return nil, 0, 0, err
	}
	return pngData.Bytes(), purchaseLabelImagePadding + (purchaseLabelImageSize-width)/2,
		purchaseLabelImagePadding + (purchaseLabelImageSize-height)/2, nil
}
