package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/http"
	"os"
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
	purchasePhotoMaxPixels    = 768 // Longest embedded edge; the worksheet preview stays at 192 px.
)

func (data *store) exportPurchaseLabels(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	revision, valid := queryRevision(ctx)
	if !valid {
		badRequest(ctx, errors.New("采购单版本无效"))
		return
	}
	content, err := data.purchaseLabelWorkbook(ctx.Request.Context(), id, revision)
	if errors.Is(err, errPurchaseConflict) {
		ctx.JSON(http.StatusConflict, gin.H{"error": "采购单已更新，请重新打开采购单，核对明细和唛头后再导出"})
		return
	}
	if errors.Is(err, errCartonMarkTooLong) {
		ctx.JSON(http.StatusUnprocessableEntity, gin.H{"error": err.Error()})
		return
	}
	if err != nil {
		storageError(ctx, err)
		return
	}
	writeExcel(ctx, fmt.Sprintf("CG-%06d-labels.xlsx", id), content)
}

func writeExcel(ctx *gin.Context, filename string, content *bytes.Buffer) {
	ctx.Header("Cache-Control", "no-store")
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	ctx.Data(http.StatusOK, "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", content.Bytes())
}

type purchaseLabelPhoto struct {
	upload
	offset int64
	size   int // Nonzero when the image is in the temporary file.
}

type purchasePhotoBuffer struct {
	spill       *os.File
	offset      int64
	memoryLimit int
}

func (buf *purchasePhotoBuffer) close() {
	if buf.spill != nil {
		buf.spill.Close()
		os.Remove(buf.spill.Name())
		buf.spill = nil
	}
}

func (buf *purchasePhotoBuffer) store(mediaType string, content []byte) (purchaseLabelPhoto, error) {
	photo := purchaseLabelPhoto{upload: upload{mediaType: mediaType}}
	// RawBytes expires at the next row. Only copy photos kept in memory.
	if len(content) <= buf.memoryLimit {
		photo.content = bytes.Clone(content)
		buf.memoryLimit -= len(content)
		return photo, nil
	}
	if buf.spill == nil {
		spill, err := os.CreateTemp("", "farshore-labels-*")
		if err != nil {
			return purchaseLabelPhoto{}, err
		}
		buf.spill = spill
	}
	if _, err := buf.spill.Write(content); err != nil {
		return purchaseLabelPhoto{}, err
	}
	photo.offset, photo.size = buf.offset, len(content)
	buf.offset += int64(photo.size)
	return photo, nil
}

func (buf *purchasePhotoBuffer) read(photo purchaseLabelPhoto) (upload, error) {
	if photo.size > 0 {
		content := make([]byte, photo.size)
		if _, err := buf.spill.ReadAt(content, photo.offset); err != nil {
			return upload{}, err
		}
		return upload{mediaType: photo.mediaType, content: content}, nil
	}
	return photo.upload, nil
}

func loadPurchaseLinePhotos(ctx context.Context, tx *sql.Tx, id int64, lines []purchaseLine, buf *purchasePhotoBuffer) ([]purchaseLabelPhoto, error) {
	// Workbooks group products, so their row order can differ from line numbers.
	photos := make([]purchaseLabelPhoto, len(lines))
	byNumber := make(map[int]*purchaseLabelPhoto, len(lines))
	for i := range lines {
		byNumber[lines[i].Number] = &photos[i]
	}
	var (
		number    int
		mediaType string
		content   sql.RawBytes
	)
	err := eachRow(ctx, tx, purchaseLineImagesSQL, []any{id}, func(rows *sql.Rows) error {
		if err := rows.Scan(&number, &mediaType, &content); err != nil {
			return err
		}
		photo, err := buf.store(mediaType, content)
		if err != nil {
			return err
		}
		*byNumber[number] = photo
		return nil
	})
	if err != nil {
		return nil, err
	}
	return photos, nil
}

type purchaseLabelSnapshot struct {
	purchaseOrder
	photos []purchaseLabelPhoto
	store  purchasePhotoBuffer
}

func (data *store) purchaseLabelWorkbook(ctx context.Context, id, revision int64) (*bytes.Buffer, error) {
	var order purchaseLabelSnapshot
	defer order.close()
	if err := order.load(ctx, data.db, id, revision, maxImageSize); err != nil {
		return nil, err
	}
	return order.workbook(ctx)
}

func (order *purchaseLabelSnapshot) close() {
	order.store.close()
}

// Capture text and photos in one transaction. Release the store's only connection
// before rendering, without holding up to 100 full-size photos in memory.
func (order *purchaseLabelSnapshot) load(ctx context.Context, db *sql.DB, id, revision int64, memoryLimit int) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	order.purchaseOrder, err = readPurchaseOrder(ctx, tx, id)
	if err != nil {
		return err
	}
	// A request without a revision exports the latest saved order.
	if revision != 0 && order.Revision != revision {
		return errPurchaseConflict
	}
	order.store = purchasePhotoBuffer{memoryLimit: memoryLimit}
	order.photos, err = loadPurchaseLinePhotos(ctx, tx, id, order.Lines, &order.store)
	if err != nil {
		order.close()
		return err
	}
	if err := tx.Commit(); err != nil {
		order.close()
		return err
	}
	return nil
}

func (order *purchaseLabelSnapshot) workbook(ctx context.Context) (*bytes.Buffer, error) {
	book := excelize.NewFile()
	defer book.Close()
	if err := formatPurchaseLabelSheet(book, len(order.Lines)); err != nil {
		return nil, err
	}
	carton, err := newPurchaseCartonMark(order.ShippingMark)
	if err != nil {
		return nil, err
	}
	if carton != nil {
		if err := formatCartonPrintSheet(book, len(order.Lines)); err != nil {
			return nil, err
		}
	}
	var total int64
	allKnown := true
	for index, line := range order.Lines {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		photo, err := order.store.read(order.photos[index])
		if err != nil {
			return nil, err
		}
		total += line.CartonCount
		allKnown = allKnown && line.CartonCount > 0
		row := index + 2
		if err := writePurchaseLabelRow(book, row, line, photo, carton); err != nil {
			return nil, err
		}
		if line.nameSpan > 1 {
			if err := book.MergeCell(purchaseLabelSheet, "A"+strconv.Itoa(row-line.nameSpan+1), "A"+strconv.Itoa(row)); err != nil {
				return nil, err
			}
		}
	}
	var totalValue any = total
	if !allKnown {
		totalValue = "待确认"
	}
	if err := book.SetSheetRow(purchaseLabelSheet, "I"+strconv.Itoa(len(order.Lines)+2), &[]any{"合计箱数", totalValue}); err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return book.WriteToBuffer()
}

func formatPurchaseLabelSheet(book *excelize.File, lines int) error {
	const sheet = purchaseLabelSheet
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		return err
	}
	for index, width := range []float64{38, 32, 32, 29, 28, 12, 29, 29, 18, 12} {
		column := string(rune('A' + index))
		if err := book.SetColWidth(sheet, column, column, width); err != nil {
			return err
		}
	}
	if err := book.SetRowHeight(sheet, 1, 25); err != nil {
		return err
	}
	if err := book.SetSheetRow(sheet, "A1", &[]string{"商品名称", "SKU 名称", "SKU 备注", "SKU 图片", "SKU 编码", "采购数量", "标签", "箱唛", "装箱数（件/箱）", "箱数"}); err != nil {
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
	if err := book.SetCellStyle(sheet, "A1", "J1", header); err != nil {
		return err
	}
	if lines == 0 {
		return nil
	}
	body, err := book.NewStyle(&excelize.Style{Alignment: &excelize.Alignment{Vertical: "center", WrapText: true}})
	if err != nil {
		return err
	}
	return book.SetCellStyle(sheet, "A2", "J"+strconv.Itoa(lines+2), body)
}

func writePurchaseLabelRow(book *excelize.File, row int, line purchaseLine, file upload, carton *purchaseCartonMark) error {
	const sheet = purchaseLabelSheet
	rowNumber := strconv.Itoa(row)
	// Generate the module grid once; both image sizes render it without interpolation.
	qr, err := drawSKUQR(line.SKUCode, 1)
	if err != nil {
		return err
	}
	label, err := renderPurchaseLabel(qr, line.SKUCode, line.SKUName)
	if err != nil {
		return err
	}
	const scale = float64(purchaseLabelImageSize) / purchaseLabelPixels
	height := float64(purchaseLabelImageSize)
	const cartonScale = float64(purchaseLabelImageSize) / cartonPageWidth
	if carton != nil {
		height = cartonPageHeight * cartonScale
	}
	if err := book.SetRowHeight(sheet, row, (height+2*purchaseLabelImagePadding)*0.75); err != nil {
		return err
	}
	var photoStatus any = "无 SKU 图片"
	if len(file.content) > 0 {
		photo, size, err := purchasePhotoThumbnail(file)
		if err != nil {
			photoStatus = "SKU 图片无法读取"
		} else {
			photoStatus = nil
			scale := float64(purchaseLabelImageSize) / float64(max(purchaseLabelImageSize, size.X, size.Y))
			offsetX := purchaseLabelImagePadding + (purchaseLabelImageSize-int(float64(size.X)*scale))/2
			offsetY := purchaseLabelImagePadding + (purchaseLabelImageSize-int(float64(size.Y)*scale))/2
			if err := addPurchaseLabelPicture(book, sheet, "D"+rowNumber, line.SKUName, photo, scale, offsetX, offsetY); err != nil {
				return err
			}
		}
	}
	packingKnown := line.UnitsPerCarton > 0
	var packing, count any = line.UnitsPerCarton, line.CartonCount
	if !packingKnown {
		packing, count = "待确认", "待确认"
	}
	values := []any{line.ProductName, line.SKUName, line.SKUNotes, photoStatus, line.SKUCode, line.Quantity, nil, nil, packing, count}
	if err := book.SetSheetRow(sheet, "A"+rowNumber, &values); err != nil {
		return err
	}
	data, err := encodeLabelPNG(label)
	if err != nil {
		return err
	}
	caption := line.SKUCode + " · " + line.SKUName
	if err := addPurchaseLabelPicture(book, sheet, "G"+rowNumber, caption, data, scale, purchaseLabelImagePadding, purchaseLabelImagePadding); err != nil || carton == nil {
		return err
	}
	packingCaption := "QTY: TBD"
	if packingKnown {
		packingCaption = fmt.Sprintf("QTY: %d PCS", line.UnitsPerCarton)
	}
	data, err = carton.withLabel(qr, line.SKUCode, line.SKUName, packingCaption)
	if err != nil {
		return err
	}
	alt := carton.description + " · " + caption + " · " + packingCaption
	if err := addPurchaseLabelPicture(book, sheet, "H"+rowNumber, alt, data, cartonScale, purchaseLabelImagePadding, purchaseLabelImagePadding); err != nil {
		return err
	}
	cell := "A" + strconv.Itoa(cartonPrintRow(row-2))
	return addPurchaseLabelPicture(book, cartonPrintSheet, cell, alt, data, 96.0/cartonDPI, 0, 0)
}

func addPurchaseLabelPicture(book *excelize.File, sheet, cell, alt string, data []byte, scale float64, offsetX, offsetY int) error {
	return book.AddPictureFromBytes(sheet, cell, &excelize.Picture{
		Extension: ".png",
		File:      data,
		Format: &excelize.GraphicOptions{
			AltText: alt, Positioning: "oneCell", LockAspectRatio: true,
			ScaleX: scale, ScaleY: scale, OffsetX: offsetX, OffsetY: offsetY,
		},
	})
}

func purchasePhotoThumbnail(file upload) ([]byte, image.Point, error) {
	content := file.content
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil {
		return nil, image.Point{}, err
	}
	if config.Width < 1 || config.Height < 1 || config.Width > 16000 || config.Height > 16000 ||
		int64(config.Width)*int64(config.Height) > 40_000_000 {
		return nil, image.Point{}, fmt.Errorf("采购单 SKU 图片尺寸无效")
	}
	canvas := image.Pt(config.Width, config.Height)
	var offset image.Point
	if format == "webp" {
		content, offset, err = webPFirstFrame(content, canvas)
		if err != nil {
			return nil, image.Point{}, err
		}
	}
	original, _, err := image.Decode(bytes.NewReader(content))
	if err != nil {
		return nil, image.Point{}, err
	}
	// GIF bounds already include the frame offset. A standalone WebP frame starts at zero.
	bounds := original.Bounds()
	if bounds.Empty() {
		return nil, image.Point{}, image.ErrFormat
	}
	frame := bounds.Add(offset)
	if longest := max(canvas.X, canvas.Y); longest > purchasePhotoMaxPixels {
		size := image.Pt(max(1, canvas.X*purchasePhotoMaxPixels/longest), max(1, canvas.Y*purchasePhotoMaxPixels/longest))
		// Round outwards so even a one-pixel frame at the edge survives downscaling.
		target := image.Rect(
			frame.Min.X*size.X/canvas.X, frame.Min.Y*size.Y/canvas.Y,
			(frame.Max.X*size.X+canvas.X-1)/canvas.X, (frame.Max.Y*size.Y+canvas.Y-1)/canvas.Y,
		)
		thumbnail := image.NewNRGBA(image.Rectangle{Max: size})
		draw.CatmullRom.Scale(thumbnail, target, original, bounds, draw.Src, nil)
		original = thumbnail
	} else if bounds.Size() != canvas {
		thumbnail := image.NewNRGBA(image.Rectangle{Max: canvas})
		draw.Draw(thumbnail, frame, original, bounds.Min, draw.Src)
		original = thumbnail
	} else if format == "png" {
		return content, canvas, nil
	}
	if format == "jpeg" {
		// Rotate after downscaling so the extra buffer is bounded by the thumbnail size.
		original = orientJPEG(original, content)
	}
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, original); err != nil {
		return nil, image.Point{}, err
	}
	return pngData.Bytes(), original.Bounds().Size(), nil
}
