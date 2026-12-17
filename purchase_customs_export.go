package main

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"github.com/xuri/excelize/v2"
)

const (
	purchaseCustomsSheet        = "海关清单"
	customsBlockWidth           = 8
	maxCustomsExportOrders      = 100
	purchaseCustomsImageSize    = 112
	purchaseCustomsImagePadding = 6
)

var customsColumnWidths = []float64{16, 18, 26, 10, 10, 10, 20, 14}

type missingPurchaseOrderError struct {
	id int64
}

func (err missingPurchaseOrderError) Error() string {
	return fmt.Sprintf("未找到采购单 CG-%06d", err.id)
}

func (err missingPurchaseOrderError) Unwrap() error {
	return sql.ErrNoRows
}

func (data *store) exportPurchaseCustoms(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	revision, valid := queryRevision(ctx)
	if !valid {
		badRequest(ctx, errors.New("采购单版本无效"))
		return
	}
	content, err := data.purchaseCustomsWorkbook(ctx.Request.Context(), []int64{id}, revision)
	if errors.Is(err, errPurchaseConflict) {
		ctx.JSON(http.StatusConflict, gin.H{"error": "采购单已更新，请重新打开采购单，核对明细和唛头后再导出"})
		return
	}
	if err != nil {
		storageError(ctx, err)
		return
	}
	writeExcel(ctx, fmt.Sprintf("CG-%06d-customs.xlsx", id), content)
}

func (data *store) exportPurchaseCustomsBatch(ctx *gin.Context) {
	var selection struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(ctx, &selection); err != nil {
		badRequest(ctx, err)
		return
	}
	if len(selection.IDs) == 0 || len(selection.IDs) > maxCustomsExportOrders {
		badRequest(ctx, fmt.Errorf("每次请选择 1–%d 张采购单", maxCustomsExportOrders))
		return
	}
	seen := make(map[int64]bool, len(selection.IDs))
	for _, id := range selection.IDs {
		if id <= 0 || seen[id] {
			badRequest(ctx, errors.New("所选采购单编号无效或重复"))
			return
		}
		seen[id] = true
	}
	content, err := data.purchaseCustomsWorkbook(ctx.Request.Context(), selection.IDs, 0)
	var missing missingPurchaseOrderError
	if errors.As(err, &missing) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": missing.Error() + "，请刷新列表后重试"})
		return
	}
	if err != nil {
		storageError(ctx, err)
		return
	}
	writeExcel(ctx, fmt.Sprintf("farshore-customs-%d.xlsx", len(selection.IDs)), content)
}

type customsRowKey struct {
	productID      int64
	productName    string
	unitsPerCarton int64
	cartonValid    bool
	carton         dimensions
}

type customsRow struct {
	productName    string
	unitsPerCarton int64
	cartonCount    int64
	quantity       int64
	cartonValid    bool
	carton         dimensions
	photos         []purchaseLabelPhoto
}

type customsSection struct {
	destination string
	rows        []customsRow
}

type purchaseCustomsSnapshot struct {
	sections []customsSection
	store    purchasePhotoBuffer
}

func (data *store) purchaseCustomsWorkbook(ctx context.Context, ids []int64, revision int64) (*bytes.Buffer, error) {
	var snapshot purchaseCustomsSnapshot
	defer snapshot.close()
	if err := snapshot.load(ctx, data.db, ids, revision, maxImageSize); err != nil {
		return nil, err
	}
	return snapshot.workbook(ctx)
}

func (s *purchaseCustomsSnapshot) close() {
	s.store.close()
}

func (s *purchaseCustomsSnapshot) load(ctx context.Context, db *sql.DB, ids []int64, revision int64, memoryLimit int) error {
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()

	type loadedOrder struct {
		order  purchaseOrder
		photos []purchaseLabelPhoto
	}
	s.store = purchasePhotoBuffer{memoryLimit: memoryLimit}
	loaded := make([]loadedOrder, 0, len(ids))
	for _, id := range ids {
		order, err := readPurchaseOrder(ctx, tx, id)
		if errors.Is(err, sql.ErrNoRows) {
			s.close()
			return missingPurchaseOrderError{id: id}
		}
		if err != nil {
			s.close()
			return err
		}
		// A request without a revision exports the latest saved order.
		if revision != 0 && order.Revision != revision {
			s.close()
			return errPurchaseConflict
		}
		photos, err := loadPurchaseLinePhotos(ctx, tx, id, order.Lines, &s.store)
		if err != nil {
			s.close()
			return err
		}
		loaded = append(loaded, loadedOrder{order: order, photos: photos})
	}
	if err := tx.Commit(); err != nil {
		s.close()
		return err
	}

	sectionIndex := make(map[string]int)
	buckets := make([][]loadedOrder, 0)
	destinations := make([]string, 0)
	for _, entry := range loaded {
		destination := ""
		if entry.order.ShippingMark != nil {
			destination = entry.order.ShippingMark.Name
		}
		pos, exists := sectionIndex[destination]
		if !exists {
			pos = len(buckets)
			sectionIndex[destination] = pos
			buckets = append(buckets, nil)
			destinations = append(destinations, destination)
		}
		buckets[pos] = append(buckets[pos], entry)
	}

	s.sections = make([]customsSection, len(buckets))
	for i, bucket := range buckets {
		idsByName := make(map[string]int64)
		for _, entry := range bucket {
			for _, line := range entry.order.Lines {
				if line.ProductID == 0 {
					continue
				}
				if knownID, exists := idsByName[line.ProductName]; !exists || knownID == line.ProductID {
					idsByName[line.ProductName] = line.ProductID
				} else {
					idsByName[line.ProductName] = -1
				}
			}
		}

		rowIndex := make(map[customsRowKey]int)
		var rows []customsRow
		for _, entry := range bucket {
			for idx, line := range entry.order.Lines {
				productID := line.ProductID
				if productID == 0 {
					if knownID := idsByName[line.ProductName]; knownID > 0 {
						productID = knownID
					}
				}
				units := max(int64(0), line.UnitsPerCarton)
				cartonValid := line.Carton.valid()
				var carton dimensions
				if cartonValid {
					carton = line.Carton
				}
				key := customsRowKey{
					productID:      productID,
					productName:    line.ProductName,
					unitsPerCarton: units,
					cartonValid:    cartonValid,
					carton:         carton,
				}
				pos, exists := rowIndex[key]
				if !exists {
					pos = len(rows)
					rowIndex[key] = pos
					rows = append(rows, customsRow{
						productName:    line.ProductName,
						unitsPerCarton: units,
						cartonValid:    cartonValid,
						carton:         carton,
					})
				}
				rows[pos].quantity += line.Quantity
				if units > 0 {
					rows[pos].cartonCount += line.CartonCount
				}
				photo := entry.photos[idx]
				if len(photo.content) > 0 || photo.size > 0 {
					rows[pos].photos = append(rows[pos].photos, photo)
				}
			}
		}
		s.sections[i] = customsSection{destination: destinations[i], rows: rows}
	}
	return nil
}

func (s *purchaseCustomsSnapshot) workbook(ctx context.Context) (*bytes.Buffer, error) {
	const sheet = purchaseCustomsSheet
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetSheetName("Sheet1", sheet); err != nil {
		return nil, err
	}

	borders := []excelize.Border{
		{Type: "left", Color: "000000", Style: 1},
		{Type: "top", Color: "000000", Style: 1},
		{Type: "bottom", Color: "000000", Style: 1},
		{Type: "right", Color: "000000", Style: 1},
	}
	destHeaderStyle, err := book.NewStyle(&excelize.Style{
		Border:    borders,
		Alignment: &excelize.Alignment{Horizontal: "left", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	headerStyle, err := book.NewStyle(&excelize.Style{
		Border:    borders,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	bodyStyle, err := book.NewStyle(&excelize.Style{
		Border:    borders,
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}
	totalStyle, err := book.NewStyle(&excelize.Style{
		Border:    borders,
		Font:      &excelize.Font{Bold: true},
		Alignment: &excelize.Alignment{Horizontal: "center", Vertical: "center", WrapText: true},
	})
	if err != nil {
		return nil, err
	}

	maxRows := 0
	for i, section := range s.sections {
		base := i*customsBlockWidth + 1
		for offset, width := range customsColumnWidths {
			colName, err := excelize.ColumnNumberToName(base + offset)
			if err != nil {
				return nil, err
			}
			if err := book.SetColWidth(sheet, colName, colName, width); err != nil {
				return nil, err
			}
		}
		startCell, err := excelize.CoordinatesToCellName(base, 1)
		if err != nil {
			return nil, err
		}
		headers := []string{section.destination, "图片", "品名、规格", "件数", "装箱数", "总数量", "外箱尺寸", "方数"}
		if err := book.SetSheetRow(sheet, startCell, &headers); err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(sheet, startCell, startCell, destHeaderStyle); err != nil {
			return nil, err
		}
		headFrom, err := excelize.CoordinatesToCellName(base+1, 1)
		if err != nil {
			return nil, err
		}
		headTo, err := excelize.CoordinatesToCellName(base+customsBlockWidth-1, 1)
		if err != nil {
			return nil, err
		}
		if err := book.SetCellStyle(sheet, headFrom, headTo, headerStyle); err != nil {
			return nil, err
		}
		if len(section.rows) > 0 {
			bodyFrom, err := excelize.CoordinatesToCellName(base, 2)
			if err != nil {
				return nil, err
			}
			bodyTo, err := excelize.CoordinatesToCellName(base+customsBlockWidth-1, len(section.rows)+1)
			if err != nil {
				return nil, err
			}
			if err := book.SetCellStyle(sheet, bodyFrom, bodyTo, bodyStyle); err != nil {
				return nil, err
			}
			totalFrom, err := excelize.CoordinatesToCellName(base, len(section.rows)+2)
			if err != nil {
				return nil, err
			}
			totalTo, err := excelize.CoordinatesToCellName(base+customsBlockWidth-1, len(section.rows)+2)
			if err != nil {
				return nil, err
			}
			if err := book.SetCellStyle(sheet, totalFrom, totalTo, totalStyle); err != nil {
				return nil, err
			}
		}
		maxRows = max(maxRows, len(section.rows))
	}

	if err := book.SetRowHeight(sheet, 1, 25); err != nil {
		return nil, err
	}
	const rowHeight = float64(purchaseCustomsImageSize+2*purchaseCustomsImagePadding) * 0.75
	for r := 2; r <= maxRows+1; r++ {
		if err := book.SetRowHeight(sheet, r, rowHeight); err != nil {
			return nil, err
		}
	}
	if maxRows > 0 {
		if err := book.SetRowHeight(sheet, maxRows+2, 25); err != nil {
			return nil, err
		}
	}

	for i, section := range s.sections {
		base := i*customsBlockWidth + 1
		var totalCartons int64
		allCartonsKnown := true
		totalVolume := new(big.Rat)
		allVolumesKnown := true
		for rIdx, row := range section.rows {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			excelRow := rIdx + 2
			picCell, err := excelize.CoordinatesToCellName(base+1, excelRow)
			if err != nil {
				return nil, err
			}
			var photoCell any
			var embedded, hadInvalid bool
			for _, ref := range row.photos {
				file, err := s.store.read(ref)
				if err != nil {
					return nil, err
				}
				if len(file.content) == 0 {
					continue
				}
				photo, size, err := purchasePhotoThumbnail(file)
				if err != nil {
					hadInvalid = true
					continue
				}
				scale := float64(purchaseCustomsImageSize) / float64(max(purchaseCustomsImageSize, size.X, size.Y))
				offsetX := purchaseCustomsImagePadding + (purchaseCustomsImageSize-int(float64(size.X)*scale))/2
				offsetY := purchaseCustomsImagePadding + (purchaseCustomsImageSize-int(float64(size.Y)*scale))/2
				if err := addPurchaseLabelPicture(book, sheet, picCell, row.productName, photo, scale, offsetX, offsetY); err != nil {
					return nil, err
				}
				embedded = true
				break
			}
			if !embedded && hadInvalid {
				photoCell = "图片无法读取"
			}

			var cartonsVal, unitsVal any = "待确认", "待确认"
			if row.unitsPerCarton > 0 {
				cartonsVal, unitsVal = row.cartonCount, row.unitsPerCarton
				totalCartons += row.cartonCount
			} else {
				allCartonsKnown = false
			}
			var cartonVal any = "待确认"
			if row.cartonValid {
				cartonVal = formatCartonDimensions(row.carton)
			}
			var volumeVal any = "待确认"
			if row.unitsPerCarton > 0 && row.cartonValid {
				vol := cartonVolume(row.carton)
				vol.Mul(vol, new(big.Rat).SetInt64(row.cartonCount))
				totalVolume.Add(totalVolume, vol)
				volumeVal = floatValue(vol)
			} else {
				allVolumesKnown = false
			}

			rowStart, err := excelize.CoordinatesToCellName(base, excelRow)
			if err != nil {
				return nil, err
			}
			values := []any{nil, photoCell, row.productName, cartonsVal, unitsVal, row.quantity, cartonVal, volumeVal}
			if err := book.SetSheetRow(sheet, rowStart, &values); err != nil {
				return nil, err
			}
		}
		if len(section.rows) > 0 {
			totalStart, err := excelize.CoordinatesToCellName(base, len(section.rows)+2)
			if err != nil {
				return nil, err
			}
			var totalCartonsVal any = totalCartons
			if !allCartonsKnown {
				totalCartonsVal = "待确认"
			}
			var totalVolumeVal any = floatValue(totalVolume)
			if !allVolumesKnown {
				totalVolumeVal = "待确认"
			}
			totals := []any{nil, nil, "合计", totalCartonsVal, nil, nil, nil, totalVolumeVal}
			if err := book.SetSheetRow(sheet, totalStart, &totals); err != nil {
				return nil, err
			}
		}
	}

	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return book.WriteToBuffer()
}

func formatCartonDimensions(carton dimensions) string {
	return strconv.FormatFloat(carton.Length, 'f', -1, 64) + "*" +
		strconv.FormatFloat(carton.Width, 'f', -1, 64) + "*" +
		strconv.FormatFloat(carton.Height, 'f', -1, 64)
}
