package main

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"path/filepath"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/xuri/excelize/v2"
)

func cartonWorkbook(t *testing.T, data *store, id int64) *excelize.File {
	t.Helper()
	buffer, err := data.purchaseLabelWorkbook(t.Context(), id, 0)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(buffer)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { book.Close() })
	return book
}

func checkPackingCells(t *testing.T, book *excelize.File, cells map[string]string) {
	t.Helper()
	for cell, want := range cells {
		value, err := book.GetCellValue(purchaseLabelSheet, cell)
		if err != nil || value != want {
			t.Fatalf("%s = %q (%v), want %q", cell, value, err, want)
		}
	}
}

// Check the exported bytes, not the in-memory page: copying a carton mark out
// of Excel must retain both its physical dimensions and a decodable SKU.
func checkA5Artwork(t *testing.T, data []byte, code string) *image.Gray {
	t.Helper()
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatal(err)
	}
	if img.Bounds() != image.Rect(0, 0, 1748, 2480) {
		t.Fatalf("want a 300 dpi portrait A5, got %v", img.Bounds())
	}
	foundDensity := false
	for pos := 8; pos+12 <= len(data); {
		n := int(binary.BigEndian.Uint32(data[pos:]))
		if string(data[pos+4:pos+8]) == "pHYs" {
			d := data[pos+8 : pos+8+n]
			foundDensity = len(d) == 9 && binary.BigEndian.Uint32(d) == 11811 && binary.BigEndian.Uint32(d[4:]) == 11811 && d[8] == 1
			break
		}
		pos += 12 + n
	}
	if !foundDensity {
		t.Fatal("extracted PNG has no 300 dpi physical size")
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		t.Fatal(err)
	}
	result, err := qrcode.NewQRCodeReader().DecodeWithoutHints(bitmap)
	if err != nil || result.GetText() != code {
		t.Fatalf("A5 carton code: got %v (%v), want %q", result, err, code)
	}
	for _, point := range result.GetResultPoints() {
		if point.GetY() < float64(img.Bounds().Dy())/3 {
			t.Fatal("QR intrudes into the shipping mark")
		}
	}
	return img.(*image.Gray)
}

// Match the last printed line on short-SKU fixtures at the default 15 pt size.
func checkCartonFooter(t *testing.T, page *image.Gray, text string) {
	t.Helper()
	face, err := newPurchaseLabelFace(15 * cartonDPI / 72.0)
	if err != nil {
		t.Fatal(err)
	}
	defer face.Close()
	width := page.Bounds().Dx()
	lines, height := measurePurchaseCaption(face, text, width, 0)
	footer := image.NewGray(image.Rect(0, 0, width, height))
	for i := range footer.Pix {
		footer.Pix[i] = 255
	}
	drawPurchaseCaption(footer, 0, face, lines, 0)
	at := bytes.Index(page.Pix, footer.Pix)
	if at < 0 || bytes.IndexByte(page.Pix[at+len(footer.Pix):], 0) >= 0 {
		t.Fatalf("expected %q as the last printed line", text)
	}
}

func TestPurchaseCartonMarkSnapshotAndCounts(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "orders.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	item := product{Name: "收纳盒", Logistics: logistics{UnitsPerCarton: 12},
		SKUs: []sku{{Code: "BOX-A", Name: "白色"}, {Code: "BOX-B", Name: "蓝色", Overrides: logisticsOverrides{UnitsPerCarton: new(20)}}}}
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	mark := shippingMark{Name: "菲律宾唛头", Text: "MANILA\nPHILIPPINES"}
	if err := data.saveShippingMark(ctx, &mark); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", ShippingMarkID: &mark.ID, Lines: []purchaseLineInput{
		{ProductID: item.ID, SKUCode: "BOX-A", Quantity: 24, UnitPrice10000: price},
		{ProductID: item.ID, SKUCode: "BOX-B", Quantity: 40, UnitPrice10000: price},
	}}
	id, err := data.savePurchaseOrder(ctx, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	// Editing quantities must not re-read mutable mark or packing configuration.
	if _, err := data.db.Exec("DELETE FROM shipping_marks WHERE id=?", mark.ID); err != nil {
		t.Fatal(err)
	}
	item.Logistics.UnitsPerCarton = 1
	item.SKUs[1].Overrides.UnitsPerCarton = new(100)
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	input.Revision = 1
	input.ShippingMarkID = nil
	input.Lines = []purchaseLineInput{{Number: 1, Quantity: 25, UnitPrice10000: price}, {Number: 2, Quantity: 40, UnitPrice10000: price}}
	if _, err := data.savePurchaseOrder(ctx, id, input); err != nil {
		t.Fatal(err)
	}
	book := cartonWorkbook(t, data, id)
	checkPackingCells(t, book, map[string]string{"G1": "标签", "H1": "箱唛", "I1": "装箱数（件/箱）", "J1": "箱数",
		"I2": "12", "J2": "3", "I3": "20", "J3": "2", "J4": "5"})
	setup, err := book.GetPageLayout(cartonPrintSheet)
	if err != nil || setup.Size == nil || *setup.Size != 11 || setup.Orientation == nil || *setup.Orientation != "portrait" ||
		setup.FitToWidth == nil || *setup.FitToWidth != 1 || setup.FitToHeight == nil || *setup.FitToHeight != 1 {
		t.Fatalf("not set to print each area on one A5 page: %+v, %v", setup, err)
	}
	var area string
	for _, name := range book.GetDefinedName() {
		if name.Name == "_xlnm.Print_Area" && name.Scope == cartonPrintSheet {
			area = name.RefersTo
		}
	}
	if area != "'A5 箱唛'!$A$1:$A$2,'A5 箱唛'!$A$4:$A$5" {
		t.Fatalf("expected separate print areas for the two SKUs: %q", area)
	}
	for _, sku := range [...]struct{ row, code, printCell, packing string }{
		{"2", "BOX-A", "A1", "QTY: 12 PCS"}, {"3", "BOX-B", "A4", "QTY: 20 PCS"},
	} {
		row, code := sku.row, sku.code
		checkPurchaseLabelImage(t, book, "G"+row, code)
		pictures, err := book.GetPictures(purchaseLabelSheet, "H"+row)
		if err != nil || len(pictures) != 1 {
			t.Fatalf("H%s must contain a single copyable carton mark: %v", row, err)
		}
		printed, err := book.GetPictures(cartonPrintSheet, sku.printCell)
		if err != nil || len(printed) != 1 || !bytes.Equal(printed[0].File, pictures[0].File) {
			t.Fatalf("print page at %s does not match preview H%s: %v", sku.printCell, row, err)
		}
		box := checkA5Artwork(t, pictures[0].File, code)
		checkCartonFooter(t, box, sku.packing)
		bands, inkRows, inBand := 0, 0, false
		for y := range box.Bounds().Dy() / 3 {
			start := y * box.Stride
			ink := bytes.IndexByte(box.Pix[start:start+box.Bounds().Dx()], 0) >= 0
			if ink {
				inkRows++
			}
			if ink && !inBand {
				bands++
			}
			inBand = ink
		}
		if bands != 2 || inkRows < 48 {
			t.Fatalf("H%s: expected two large mark lines above the QR, got %d bands and %d ink rows", row, bands, inkRows)
		}
	}
	input.Revision++
	input.ShippingMarkID = &mark.ID
	if _, err := data.savePurchaseOrder(ctx, id, input); !errors.Is(err, errPurchaseMark) {
		t.Fatalf("selecting a deleted mark: got %v", err)
	}
	input.ShippingMarkID = new(int64)
	if _, err := data.savePurchaseOrder(ctx, id, input); err != nil {
		t.Fatalf("clearing mark after rejected change: %v", err)
	}
	book = cartonWorkbook(t, data, id)
	pics, err := book.GetPictures(purchaseLabelSheet, "H2")
	if err != nil || len(pics) != 0 {
		t.Fatalf("cleared shipping mark still has artwork: %v", err)
	}
	if index, err := book.GetSheetIndex(cartonPrintSheet); err != nil || index != -1 {
		t.Fatalf("cleared mark produced a blank print sheet: index %d (%v)", index, err)
	}
	checkPurchaseLabelImage(t, book, "G2", "BOX-A")
	checkPackingCells(t, book, map[string]string{"J4": "5"})
}

func TestLegacyPurchaseCartonCounts(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "old.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	_, err = data.db.Exec(`ALTER TABLE purchase_order_lines DROP COLUMN units_per_carton;
		ALTER TABLE purchase_order_lines DROP COLUMN sku_notes;
		INSERT INTO products(id,name,description,updated_at,logistics) VALUES
			(1,'旧商品','',0,'{"unitsPerCarton":12}'),(2,'旧商品','',0,'{"unitsPerCarton":40}');
		INSERT INTO skus(product_id,position,code,name,cost,notes,overrides) VALUES
			(1,0,'A','白',1,'原备注','{}'),(2,0,'A','白',1,'原备注','{}'),(1,1,'B','蓝',1,'蓝色备注','{"unitsPerCarton":5}'),
			(1,2,'C','红',1,'红色备注','{"unitsPerCarton":-1}');
		INSERT INTO purchase_orders(id,purchase_date,supplier,notes) VALUES(1,'2026-03-01','旧供应商','');
		INSERT INTO purchase_order_marks(order_id,mark_id,name,text) VALUES(1,1,'旧唛头','MANILA');
		INSERT INTO purchase_order_lines(order_id,line_number,product_id,product_name,sku_code,sku_name,quantity,unit_price_10000) VALUES
			(1,1,1,'旧商品','A','白',24,0),(1,2,NULL,'旧商品','B','蓝',1,0),(1,3,NULL,'旧商品','A','白',20,0),
			(1,4,1,'旧商品','C','红',10,0);`)
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	// A later startup must not backfill a formerly ambiguous snapshot using newer catalog data.
	if _, err := data.db.Exec("DELETE FROM products WHERE id=2"); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	book := cartonWorkbook(t, data, 1)
	checkPackingCells(t, book, map[string]string{"C2": "原备注", "C3": "蓝色备注", "C4": "", "I2": "12", "J2": "2", "I3": "5", "J3": "1",
		"I4": "待确认", "J4": "待确认", "C5": "红色备注", "I5": "待确认", "J5": "待确认", "J6": "待确认"})
	for _, mark := range []struct{ cell, code string }{{"H4", "A"}, {"H5", "C"}} {
		pictures, err := book.GetPictures(purchaseLabelSheet, mark.cell)
		if err != nil || len(pictures) != 1 {
			t.Fatalf("expected legacy carton mark in %s: %v", mark.cell, err)
		}
		checkCartonFooter(t, checkA5Artwork(t, pictures[0].File, mark.code), "QTY: TBD")
	}
}

func TestCartonMarkTextLayoutLimits(t *testing.T) {
	blank, err := newPurchaseCartonMark(&shippingMark{Text: " \r\n\t "})
	if err != nil || blank != nil {
		t.Fatalf("blank mark should not produce a printable carton label: %v", err)
	}
	tall, err := newPurchaseCartonMark(&shippingMark{Text: strings.Repeat("  目的地 MANILA 港口\r\n", 12) + "末行"})
	if err != nil {
		t.Fatal(err)
	}
	code, name := strings.Repeat("📦", 80), strings.Repeat("收纳盒", 40)
	qr, err := drawSKUQR(code, 1)
	if err != nil {
		t.Fatal(err)
	}
	data, err := tall.withLabel(qr, code, name, "QTY: 1000000 PCS")
	if err != nil {
		t.Fatal(err)
	}
	checkA5Artwork(t, data, code)
	_, err = newPurchaseCartonMark(&shippingMark{Text: strings.Repeat("文字\n", 128) + "末行"})
	if !errors.Is(err, errCartonMarkTooLong) {
		t.Fatalf("oversized mark must not be silently cropped: %v", err)
	}
}
