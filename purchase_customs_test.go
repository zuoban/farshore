package main

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/xuri/excelize/v2"
)

func customsWorkbook(t *testing.T, data *store, ids ...int64) *excelize.File {
	t.Helper()
	buffer, err := data.purchaseCustomsWorkbook(t.Context(), ids, 0)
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

func checkCustomsCells(t *testing.T, book *excelize.File, cells map[string]string) {
	t.Helper()
	for cell, want := range cells {
		value, err := book.GetCellValue(purchaseCustomsSheet, cell)
		if err != nil || value != want {
			t.Fatalf("%s = %q (%v), want %q", cell, value, err, want)
		}
	}
}

func customsPhoto(t *testing.T, code string) upload {
	t.Helper()
	content, err := encodeSKUQR(code, 192)
	if err != nil {
		t.Fatal(err)
	}
	return upload{mediaType: "image/png", content: content}
}

func TestLegacyPurchaseCartonDimensions(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "legacy-carton.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })

	_, err = data.db.Exec(`ALTER TABLE purchase_order_lines DROP COLUMN carton;
		INSERT INTO products(id,name,description,updated_at,logistics) VALUES
			(1,'熊猫拍拍灯','',0,'{"carton":{"length":50,"width":48.2,"height":40},"unitsPerCarton":60}'),
			(2,'重名灯','',0,'{"carton":{"length":30,"width":30,"height":30},"unitsPerCarton":10}'),
			(3,'重名灯','',0,'{"carton":{"length":40,"width":40,"height":40},"unitsPerCarton":10}');
		INSERT INTO skus(product_id,position,code,name,cost,notes,overrides) VALUES
			(1,0,'PD-1','标准',10,'','{}'),
			(1,1,'PD-2','大箱',20,'','{"carton":{"length":72.5,"width":29.5,"height":65},"unitsPerCarton":20}'),
			(1,2,'PD-3','残缺',10,'','{"carton":{"length":50}}'),
			(1,3,'PD-4','零边',10,'','{"carton":{"length":0,"width":10,"height":10},"unitsPerCarton":30}'),
			(2,0,'SAME','同款',10,'','{}'),
			(3,0,'SAME','同款',10,'','{}');
		INSERT INTO purchase_orders(id,purchase_date,supplier,notes) VALUES(1,'2026-03-01','旧供应商','');
		INSERT INTO purchase_order_marks(order_id,mark_id,name,text) VALUES(1,1,'泰国','THAILAND');
		INSERT INTO purchase_order_lines(order_id,line_number,product_id,product_name,sku_code,sku_name,quantity,units_per_carton,unit_price_10000) VALUES
			(1,1,1,'熊猫拍拍灯','PD-1','标准',60,60,0),
			(1,2,1,'熊猫拍拍灯','PD-2','大箱',20,20,0),
			(1,3,1,'熊猫拍拍灯','PD-3','残缺',60,60,0),
			(1,4,1,'熊猫拍拍灯','PD-4','零边',30,30,0),
			(1,5,NULL,'熊猫拍拍灯','PD-1','标准',60,60,0),
			(1,6,NULL,'重名灯','SAME','同款',10,10,0);`)
	if err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	// Ambiguous legacy snapshots must stay blank even after the duplicate product is removed.
	if _, err := data.db.Exec(`DELETE FROM products WHERE id=3`); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}

	book := customsWorkbook(t, data, 1)
	checkCustomsCells(t, book, map[string]string{
		"A1": "泰国", "B1": "图片", "C1": "品名、规格", "D1": "件数", "E1": "装箱数", "F1": "总数量", "G1": "外箱尺寸", "H1": "方数",
		"C2": "熊猫拍拍灯", "D2": "2", "E2": "60", "F2": "120", "G2": "50*48.2*40", "H2": "0.1928",
		"C3": "熊猫拍拍灯", "D3": "1", "E3": "20", "F3": "20", "G3": "72.5*29.5*65", "H3": "0.13901875",
		"C4": "熊猫拍拍灯", "D4": "1", "E4": "60", "F4": "60", "G4": "待确认", "H4": "待确认",
		"C5": "熊猫拍拍灯", "D5": "1", "E5": "30", "F5": "30", "G5": "待确认", "H5": "待确认",
		"C6": "重名灯", "D6": "1", "E6": "10", "F6": "10", "G6": "待确认", "H6": "待确认",
		"C7": "合计", "D7": "6", "E7": "", "F7": "", "G7": "", "H7": "待确认",
	})
	for row, wantHeight := range map[int]float64{2: 93, 7: 25} {
		height, err := book.GetRowHeight(purchaseCustomsSheet, row)
		if err != nil || height != wantHeight {
			t.Fatalf("row %d height = %v (%v), want %v", row, height, err, wantHeight)
		}
	}
}

func TestPurchaseCustomsCartonSnapshot(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "snapshot.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })

	item := product{
		Name:      "熊猫拍拍灯",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{50, 48.2, 40}, UnitsPerCarton: 60},
		SKUs:      []sku{{Code: "PD-1", Name: "标准", Cost: 10}},
	}
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	id, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "供应商",
		Lines: []purchaseLineInput{{ProductID: item.ID, SKUCode: "PD-1", Quantity: 60, UnitPrice10000: new(int64(10000))}},
	})
	if err != nil {
		t.Fatal(err)
	}

	item.Logistics.Carton = dimensions{99, 88, 77}
	item.Logistics.UnitsPerCarton = 10
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	checkCustomsCells(t, customsWorkbook(t, data, id), map[string]string{
		"E2": "60", "G2": "50*48.2*40", "H2": "0.0964",
		"C3": "合计", "D3": "1", "H3": "0.0964",
	})

	if err := data.removeProduct(ctx, item.ID, item.Revision); err != nil {
		t.Fatal(err)
	}
	checkCustomsCells(t, customsWorkbook(t, data, id), map[string]string{
		"E2": "60", "G2": "50*48.2*40", "H2": "0.0964",
		"C3": "合计", "D3": "1", "H3": "0.0964",
	})
}

func TestPurchaseCustomsWorkbookMergeAndLayout(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "customs.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })

	marks := make([]shippingMark, 5)
	for i, name := range []string{"泰国", "菲律宾", "印尼", "越南", "马来"} {
		marks[i] = shippingMark{Name: name, Text: name}
		if err := data.saveShippingMark(ctx, &marks[i]); err != nil {
			t.Fatal(err)
		}
	}

	photoPanda := customsPhoto(t, "PD-B")
	photoCrystal := customsPhoto(t, "XT-1")
	photoBox := customsPhoto(t, "BOX-A")
	panda := product{
		Name:      "熊猫拍拍灯",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{50, 48.2, 40}, UnitsPerCarton: 60},
		SKUs: []sku{
			{Code: "PD-A", Name: "白"},
			{Code: "PD-B", Name: "粉"},
			{Code: "PD-BIG", Name: "大箱", Overrides: logisticsOverrides{Carton: &dimensions{50, 50, 50}}},
			{Code: "PD-SMALL", Name: "小箱", Overrides: logisticsOverrides{UnitsPerCarton: new(10)}},
		},
	}
	if err := data.saveProduct(ctx, &panda, nil, map[int]upload{1: photoPanda}); err != nil {
		t.Fatal(err)
	}
	crystal := product{
		Name:      "水晶灯",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{72.5, 29.5, 65}, UnitsPerCarton: 20},
		SKUs:      []sku{{Code: "XT-1", Name: "星点"}, {Code: "XT-2", Name: "线条"}},
	}
	if err := data.saveProduct(ctx, &crystal, nil, map[int]upload{0: photoCrystal}); err != nil {
		t.Fatal(err)
	}
	box1 := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{40, 30, 20}, UnitsPerCarton: 12},
		SKUs:      []sku{{Code: "BOX-A", Name: "A"}, {Code: "BOX-B", Name: "B"}},
	}
	if err := data.saveProduct(ctx, &box1, nil, map[int]upload{0: photoBox}); err != nil {
		t.Fatal(err)
	}
	box2 := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{40, 30, 20}, UnitsPerCarton: 12},
		SKUs:      []sku{{Code: "BOX-DUP", Name: "同名另一商品"}},
	}
	if err := data.saveProduct(ctx, &box2, nil, nil); err != nil {
		t.Fatal(err)
	}
	renamed := product{
		Name:      "旧名称台灯",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{20, 20, 20}, UnitsPerCarton: 10},
		SKUs:      []sku{{Code: "R-1", Name: "一号"}, {Code: "R-2", Name: "二号"}},
	}
	if err := data.saveProduct(ctx, &renamed, nil, nil); err != nil {
		t.Fatal(err)
	}

	price := new(int64(10000))
	orderTH1, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "S1", ShippingMarkID: &marks[0].ID,
		Lines: []purchaseLineInput{
			{ProductID: panda.ID, SKUCode: "PD-A", Quantity: 60, UnitPrice10000: price},
			{ProductID: panda.ID, SKUCode: "PD-B", Quantity: 120, UnitPrice10000: price},
			{ProductID: panda.ID, SKUCode: "PD-BIG", Quantity: 60, UnitPrice10000: price},
			{ProductID: panda.ID, SKUCode: "PD-SMALL", Quantity: 20, UnitPrice10000: price},
			{ProductID: crystal.ID, SKUCode: "XT-1", Quantity: 20, UnitPrice10000: price},
			{ProductID: box1.ID, SKUCode: "BOX-A", Quantity: 25, UnitPrice10000: price},
			{ProductID: box1.ID, SKUCode: "BOX-B", Quantity: 15, UnitPrice10000: price},
			{ProductID: box2.ID, SKUCode: "BOX-DUP", Quantity: 12, UnitPrice10000: price},
			{ProductID: renamed.ID, SKUCode: "R-1", Quantity: 10, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	// Rename product, then add second SKU to the same order so names split.
	renamed.Name = "新名称台灯"
	if err := data.saveProduct(ctx, &renamed, nil, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := data.savePurchaseOrder(ctx, orderTH1, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "S1", Revision: 1,
		Lines: []purchaseLineInput{
			{Number: 1, Quantity: 60, UnitPrice10000: price},
			{Number: 2, Quantity: 120, UnitPrice10000: price},
			{Number: 3, Quantity: 60, UnitPrice10000: price},
			{Number: 4, Quantity: 20, UnitPrice10000: price},
			{Number: 5, Quantity: 20, UnitPrice10000: price},
			{Number: 6, Quantity: 25, UnitPrice10000: price},
			{Number: 7, Quantity: 15, UnitPrice10000: price},
			{Number: 8, Quantity: 12, UnitPrice10000: price},
			{Number: 9, Quantity: 10, UnitPrice10000: price},
			{ProductID: renamed.ID, SKUCode: "R-2", Quantity: 10, UnitPrice10000: price},
		},
	}); err != nil {
		t.Fatal(err)
	}
	// Make PD-A's stored snapshot invalid so PD-B's photo must win on merge.
	if _, err := data.db.Exec(`UPDATE purchase_line_images SET media_type='image/png', content=? WHERE order_id=? AND line_number=1`,
		[]byte("corrupt"), orderTH1); err != nil {
		t.Fatal(err)
	}

	// Second Thailand order merges with crystal & adds a no-packing line and a corrupt-only line.
	noPack := product{
		Name:      "待定商品",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{20, 20, 20}, UnitsPerCarton: 10},
		SKUs:      []sku{{Code: "NP-1", Name: "一号"}, {Code: "NP-2", Name: "二号"}},
	}
	if err := data.saveProduct(ctx, &noPack, nil, nil); err != nil {
		t.Fatal(err)
	}
	orderTH2, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-02", Supplier: "S2", ShippingMarkID: &marks[0].ID,
		Lines: []purchaseLineInput{
			{ProductID: crystal.ID, SKUCode: "XT-2", Quantity: 40, UnitPrice10000: price},
			{ProductID: noPack.ID, SKUCode: "NP-1", Quantity: 10, UnitPrice10000: price},
			{ProductID: noPack.ID, SKUCode: "NP-2", Quantity: 10, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`UPDATE purchase_order_lines SET units_per_carton=0 WHERE order_id=? AND line_number=2`, orderTH2); err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`UPDATE purchase_line_images SET media_type='image/png', content=? WHERE order_id=? AND line_number=2`,
		[]byte("bad-image"), orderTH2); err != nil {
		t.Fatal(err)
	}
	// Legacy line in orderTH2 with product_id=NULL uniquely matches crystal.
	if _, err := data.db.Exec(`INSERT INTO purchase_order_lines
		(order_id, line_number, product_id, product_name, sku_code, sku_name, sku_notes, quantity, units_per_carton, carton, unit_price_10000)
		VALUES (?, 4, NULL, '水晶灯', 'XT-1', '星点', '', 20, 20, '{"length":72.5,"width":29.5,"height":65}', 10000)`, orderTH2); err != nil {
		t.Fatal(err)
	}

	// Four more destinations + two unmarked orders sharing one empty-destination block.
	otherOrders := make([]int64, 0, 6)
	for i := 1; i < 5; i++ {
		id, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
			Date: "2026-03-03", Supplier: "S", ShippingMarkID: &marks[i].ID,
			Lines: []purchaseLineInput{{ProductID: crystal.ID, SKUCode: "XT-1", Quantity: 20, UnitPrice10000: price}},
		})
		if err != nil {
			t.Fatal(err)
		}
		otherOrders = append(otherOrders, id)
	}
	unmarked1, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-04", Supplier: "U1",
		Lines: []purchaseLineInput{{ProductID: panda.ID, SKUCode: "PD-A", Quantity: 60, UnitPrice10000: price}},
	})
	if err != nil {
		t.Fatal(err)
	}
	unmarked2, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-05", Supplier: "U2",
		Lines: []purchaseLineInput{{ProductID: panda.ID, SKUCode: "PD-B", Quantity: 60, UnitPrice10000: price}},
	})
	if err != nil {
		t.Fatal(err)
	}

	allIDs := append([]int64{orderTH1, orderTH2}, otherOrders...)
	allIDs = append(allIDs, unmarked1, unmarked2)
	book := customsWorkbook(t, data, allIDs...)

	if index, err := book.GetSheetIndex(purchaseCustomsSheet); err != nil || index != 0 {
		t.Fatalf("missing customs sheet %q: index=%d err=%v", purchaseCustomsSheet, index, err)
	}
	rows, err := book.GetRows(purchaseCustomsSheet)
	if err != nil {
		t.Fatal(err)
	}
	// Thailand has 10 merged rows + 1 total row -> total 12 rows.
	if len(rows) != 12 {
		t.Fatalf("expected 12 rows (header + 10 data rows + total row), got %d", len(rows))
	}
	checkCustomsCells(t, book, map[string]string{
		"A1": "泰国", "I1": "菲律宾", "Q1": "印尼", "Y1": "越南", "AG1": "马来", "AO1": "",
		"AN1": "方数", "AV1": "方数",
		// Merged panda row (PD-A + PD-B)
		"A2": "", "C2": "熊猫拍拍灯", "D2": "3", "E2": "60", "F2": "180", "G2": "50*48.2*40", "H2": "0.2892",
		// Split by carton
		"C3": "熊猫拍拍灯", "D3": "1", "E3": "60", "F3": "60", "G3": "50*50*50", "H3": "0.125",
		// Split by unitsPerCarton
		"C4": "熊猫拍拍灯", "D4": "2", "E4": "10", "F4": "20", "G4": "50*48.2*40", "H4": "0.1928",
		// Crystal across TH1 + TH2 + legacy NULL product_id line (20+40+20 = 80, 4 cartons)
		"C5": "水晶灯", "D5": "4", "E5": "20", "F5": "80", "G5": "72.5*29.5*65", "H5": "0.556075",
		// Box1: 25/12=3 + 15/12=2 = 5 cartons without mixing tail cartons
		"C6": "收纳盒", "D6": "5", "E6": "12", "F6": "40", "G6": "40*30*20", "H6": "0.12",
		// Box2: distinct product_id with same name stays separate
		"C7": "收纳盒", "D7": "1", "E7": "12", "F7": "12", "G7": "40*30*20", "H7": "0.024",
		// Renamed product splits by name
		"C8": "旧名称台灯", "D8": "1", "E8": "10", "F8": "10", "G8": "20*20*20", "H8": "0.008",
		"C9": "新名称台灯", "D9": "1", "E9": "10", "F9": "10", "G9": "20*20*20", "H9": "0.008",
		// Wait-confirm row + corrupt photo fallback
		"B10": "图片无法读取", "C10": "待定商品", "D10": "待确认", "E10": "待确认", "F10": "10", "G10": "20*20*20", "H10": "待确认",
		// Second row for noPack has valid packing and no photo
		"B11": "", "C11": "待定商品", "D11": "1", "E11": "10", "F11": "10", "G11": "20*20*20", "H11": "0.008",
		// Thailand total row
		"C12": "合计", "D12": "待确认", "E12": "", "F12": "", "G12": "", "H12": "待确认",
		// Shorter blocks and multi-letter 5th block + merged unmarked block
		"K3": "合计", "L3": "1", "P3": "0.13901875",
		"AI2": "水晶灯", "AL2": "20", "AN2": "0.13901875",
		"AI3": "合计", "AJ3": "1", "AN3": "0.13901875",
		"AQ2": "熊猫拍拍灯", "AR2": "2", "AS2": "60", "AT2": "120", "AU2": "50*48.2*40", "AV2": "0.1928",
		"AQ3": "合计", "AR3": "2", "AV3": "0.1928",
	})

	// Check numeric cell storage for CBM (OOXML numeric cells omit t="", so excelize reports CellTypeUnset).
	for _, numCell := range []string{"AN2", "P3", "AN3"} {
		cellType, err := book.GetCellType(purchaseCustomsSheet, numCell)
		if err != nil || (cellType != excelize.CellTypeUnset && cellType != excelize.CellTypeNumber) {
			t.Fatalf("%s cell type = %v (%v), want numeric/unset", numCell, cellType, err)
		}
		rawCBM, err := book.GetCellValue(purchaseCustomsSheet, numCell, excelize.Options{RawCellValue: true})
		if err != nil || rawCBM != "0.13901875" {
			t.Fatalf("%s raw cell value = %q (%v), want 0.13901875", numCell, rawCBM, err)
		}
	}
	if strType, err := book.GetCellType(purchaseCustomsSheet, "G2"); err != nil || strType != excelize.CellTypeSharedString {
		t.Fatalf("G2 cell type = %v (%v), want CellTypeSharedString", strType, err)
	}
	// Check styles: left-aligned destination header, centered columns/body, bold centered totals, thin black borders, no fill.
	for _, check := range []struct {
		cell  string
		align string
		bold  bool
	}{
		{"A1", "left", false}, {"AG1", "left", false}, {"AO1", "left", false},
		{"B1", "center", false}, {"AN1", "center", false}, {"A2", "center", false}, {"AN2", "center", false}, {"AV2", "center", false},
		{"C12", "center", true}, {"H12", "center", true}, {"K3", "center", true}, {"P3", "center", true},
	} {
		styleID, err := book.GetCellStyle(purchaseCustomsSheet, check.cell)
		if err != nil {
			t.Fatal(err)
		}
		style, err := book.GetStyle(styleID)
		if err != nil {
			t.Fatal(err)
		}
		isBold := style.Font != nil && style.Font.Bold
		if style.Alignment == nil || style.Alignment.Horizontal != check.align || style.Alignment.Vertical != "center" ||
			len(style.Border) != 4 || style.Fill.Pattern != 0 || len(style.Fill.Color) != 0 || isBold != check.bold {
			t.Fatalf("unexpected style at %s: %+v", check.cell, style)
		}
	}
	// Row 3 stays 93 pt so adjacent taller block photos are not clipped; row 12 (maxRows+2) is 25 pt.
	for row, wantHeight := range map[int]float64{3: 93, 12: 25} {
		height, err := book.GetRowHeight(purchaseCustomsSheet, row)
		if err != nil || height != wantHeight {
			t.Fatalf("row %d height = %v (%v), want %v", row, height, err, wantHeight)
		}
	}

	// Check pictures: B2 skipped corrupt PD-A and embedded PD-B; B10 and B11 have 0 pictures; B7 (box2) has 0 pictures.
	picsB2, err := book.GetPictures(purchaseCustomsSheet, "B2")
	if err != nil || len(picsB2) != 1 || !bytes.Equal(picsB2[0].File, photoPanda.content) {
		t.Fatalf("B2 should fall back to PD-B photo: len=%d err=%v", len(picsB2), err)
	}
	for _, noPic := range []string{"B7", "B10", "B11"} {
		pics, err := book.GetPictures(purchaseCustomsSheet, noPic)
		if err != nil || len(pics) != 0 {
			t.Fatalf("%s should have 0 pictures, got %d (%v)", noPic, len(pics), err)
		}
	}

	// Test spill behavior and sole connection release.
	var snapshot purchaseCustomsSnapshot
	defer snapshot.close()
	if err := snapshot.load(ctx, data.db, []int64{orderTH1}, 0, 10); err != nil {
		t.Fatal(err)
	}
	if snapshot.store.spill == nil {
		t.Fatal("expected photos exceeding memory limit to spill to a temporary file")
	}
	spillName := snapshot.store.spill.Name()

	editCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	if _, err := data.savePurchaseOrder(editCtx, orderTH1, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "S1-Edited", Revision: 2,
		Lines: []purchaseLineInput{{Number: 1, Quantity: 60, UnitPrice10000: price}},
	}); err != nil {
		t.Fatalf("savePurchaseOrder blocked or failed while customs snapshot was open: %v", err)
	}
	spilledBuf, err := snapshot.workbook(ctx)
	if err != nil {
		t.Fatal(err)
	}
	spilledBook, err := excelize.OpenReader(spilledBuf)
	if err != nil {
		t.Fatal(err)
	}
	defer spilledBook.Close()
	if pics, err := spilledBook.GetPictures(purchaseCustomsSheet, "B5"); err != nil || len(pics) != 1 || !bytes.Equal(pics[0].File, photoCrystal.content) {
		t.Fatalf("expected original crystal photo from spilled snapshot: len=%d err=%v", len(pics), err)
	}
	snapshot.close()
	if _, err := os.Stat(spillName); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected spill file %s to be deleted after close, got %v", spillName, err)
	}
}

func TestPurchaseCustomsHTTP(t *testing.T) {
	data, send := purchaseTestAPI(t)

	// Verify unauthenticated requests are rejected, and authenticated requests enforce Origin checks.
	router, err := newRouter(data, newAccess("test-code", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, spec := range []struct{ method, url string }{
		{http.MethodGet, "/api/purchase-orders/1/customs.xlsx"},
		{http.MethodPost, "/api/purchase-orders/customs.xlsx"},
	} {
		req := httptest.NewRequest(spec.method, spec.url, strings.NewReader(`{"ids":[1]}`))
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s without auth: got %d, want 401", spec.method, spec.url, rec.Code)
		}
	}
	loginReq := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"code":"test-code"}`))
	loginReq.Header.Set("Content-Type", "application/json")
	loginRec := httptest.NewRecorder()
	router.ServeHTTP(loginRec, loginReq)
	if loginRec.Code != http.StatusNoContent {
		t.Fatalf("login status: got %d, want 204", loginRec.Code)
	}
	authCookie := loginRec.Result().Cookies()[0]

	ctx := t.Context()
	mark1 := shippingMark{Name: "泰国", Text: "TH"}
	mark2 := shippingMark{Name: "菲律宾", Text: "PH"}
	if err := data.saveShippingMark(ctx, &mark1); err != nil {
		t.Fatal(err)
	}
	if err := data.saveShippingMark(ctx, &mark2); err != nil {
		t.Fatal(err)
	}
	item := product{
		Name:      "熊猫拍拍灯",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{50, 48.2, 40}, UnitsPerCarton: 60},
		SKUs:      []sku{{Code: "PD-1", Name: "标准"}},
	}
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	order1, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "S1", ShippingMarkID: &mark1.ID,
		Lines: []purchaseLineInput{{ProductID: item.ID, SKUCode: "PD-1", Quantity: 60, UnitPrice10000: price}},
	})
	if err != nil {
		t.Fatal(err)
	}
	order2, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-02", Supplier: "S2", ShippingMarkID: &mark2.ID,
		Lines: []purchaseLineInput{{ProductID: item.ID, SKUCode: "PD-1", Quantity: 120, UnitPrice10000: price}},
	})
	if err != nil {
		t.Fatal(err)
	}

	const path = "/api/purchase-orders"
	order1Path := fmt.Sprintf("%s/%d/customs.xlsx", path, order1)
	for _, invalid := range []string{"", "0", "-1", "1.5", "9223372036854775808", "1&revision=2"} {
		send(http.MethodGet, order1Path+"?revision="+invalid, nil, http.StatusBadRequest)
	}
	send(http.MethodGet, path+"/0/customs.xlsx", nil, http.StatusBadRequest)
	send(http.MethodGet, path+"/abc/customs.xlsx", nil, http.StatusBadRequest)
	send(http.MethodGet, path+"/999/customs.xlsx", nil, http.StatusNotFound)
	send(http.MethodGet, order1Path+"?workspace=wrong", nil, http.StatusPreconditionFailed)
	send(http.MethodGet, fmt.Sprintf("%s?workspace=%s&workspace=%s", order1Path, data.workspaceID, data.workspaceID), nil, http.StatusBadRequest)

	stale := send(http.MethodGet, order1Path+"?revision=2", nil, http.StatusConflict)
	if stale.Header().Get("Content-Disposition") != "" {
		t.Fatalf("stale export should not include Content-Disposition: %v", stale.Header())
	}

	for _, url := range []string{order1Path, order1Path + "?revision=1"} {
		res := send(http.MethodGet, url, nil, http.StatusOK)
		if res.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
			res.Header().Get("Content-Disposition") != fmt.Sprintf(`attachment; filename="CG-%06d-customs.xlsx"`, order1) ||
			res.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("unexpected headers for %s: %v", url, res.Header())
		}
		book, err := excelize.OpenReader(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		checkCustomsCells(t, book, map[string]string{"A1": "泰国", "C2": "熊猫拍拍灯", "D2": "1", "H2": "0.0964"})
		book.Close()
	}

	// Batch POST validations.
	tooMany := make([]int64, maxCustomsExportOrders+1)
	for i := range tooMany {
		tooMany[i] = int64(i + 1)
	}
	for _, body := range []any{
		map[string]any{},
		map[string]any{"ids": []int64{}},
		map[string]any{"ids": nil},
		map[string]any{"ids": []int64{0}},
		map[string]any{"ids": []int64{-1}},
		map[string]any{"ids": []int64{order1, order1}},
		map[string]any{"ids": []any{nil}},
		map[string]any{"ids": []int64{order1}, "extra": 1},
		map[string]any{"ids": tooMany},
	} {
		send(http.MethodPost, path+"/customs.xlsx", body, http.StatusBadRequest)
	}
	missing := send(http.MethodPost, path+"/customs.xlsx", map[string]any{"ids": []int64{order1, 999}}, http.StatusNotFound)
	if !strings.Contains(missing.Body.String(), "CG-000999") {
		t.Fatalf("expected missing order number in 404 body: %s", missing.Body)
	}
	send(http.MethodPost, path+"/customs.xlsx?workspace=wrong", map[string]any{"ids": []int64{order1}}, http.StatusPreconditionFailed)

	// Origin check on POST batch endpoint.
	badOriginReq := httptest.NewRequest(http.MethodPost, path+"/customs.xlsx", bytes.NewReader([]byte(`{"ids":[1]}`)))
	badOriginReq.Header.Set("Content-Type", "application/json")
	badOriginReq.Header.Set("Origin", "https://evil.example")
	badOriginReq.AddCookie(authCookie)
	badOriginRec := httptest.NewRecorder()
	router.ServeHTTP(badOriginRec, badOriginReq)
	if badOriginRec.Code != http.StatusForbidden {
		t.Fatalf("mismatched origin: got %d, want 403", badOriginRec.Code)
	}

	batch := send(http.MethodPost, path+"/customs.xlsx", map[string]any{"ids": []int64{order2, order1}}, http.StatusOK)
	if batch.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
		batch.Header().Get("Content-Disposition") != `attachment; filename="farshore-customs-2.xlsx"` ||
		batch.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("unexpected batch headers: %v", batch.Header())
	}
	batchBook, err := excelize.OpenReader(batch.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer batchBook.Close()
	// Destination order must follow the order of IDs: order2 ("菲律宾") first, then order1 ("泰国").
	checkCustomsCells(t, batchBook, map[string]string{
		"A1": "菲律宾", "D2": "2", "H2": "0.1928",
		"C3": "合计", "D3": "2", "H3": "0.1928",
		"I1": "泰国", "L2": "1", "P2": "0.0964",
		"K3": "合计", "L3": "1", "P3": "0.0964",
	})
}

func TestPurchaseCustomsTotals(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "totals.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })

	saveItem := func(name string, carton dimensions, units int) product {
		t.Helper()
		item := product{
			Name:      name,
			Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: carton, UnitsPerCarton: units},
			SKUs:      []sku{{Code: "SKU-1", Name: "默认"}},
		}
		if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
			t.Fatal(err)
		}
		return item
	}

	p01 := saveItem("一分方", dimensions{50, 50, 40}, 10)          // 0.1 m3
	p02 := saveItem("二分方", dimensions{50, 50, 80}, 10)          // 0.2 m3
	pPanda := saveItem("熊猫拍拍灯", dimensions{50, 48.2, 40}, 60)   // 0.0964 m3
	pCrystal := saveItem("水晶灯", dimensions{72.5, 29.5, 65}, 20) // 0.13901875 m3

	price := new(int64(10000))
	orderFloatSum, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-01", Supplier: "S",
		Lines: []purchaseLineInput{
			{ProductID: p01.ID, SKUCode: "SKU-1", Quantity: 10, UnitPrice10000: price},
			{ProductID: p02.ID, SKUCode: "SKU-1", Quantity: 10, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	orderExactSum, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-02", Supplier: "S",
		Lines: []purchaseLineInput{
			{ProductID: pPanda.ID, SKUCode: "SKU-1", Quantity: 60, UnitPrice10000: price},
			{ProductID: pCrystal.ID, SKUCode: "SKU-1", Quantity: 20, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	orderMissingCarton, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-03", Supplier: "S",
		Lines: []purchaseLineInput{
			{ProductID: pPanda.ID, SKUCode: "SKU-1", Quantity: 60, UnitPrice10000: price},
			{ProductID: p01.ID, SKUCode: "SKU-1", Quantity: 20, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`UPDATE purchase_order_lines SET carton='{}' WHERE order_id=? AND line_number=2`, orderMissingCarton); err != nil {
		t.Fatal(err)
	}
	orderMissingPacking, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{
		Date: "2026-03-04", Supplier: "S",
		Lines: []purchaseLineInput{
			{ProductID: pPanda.ID, SKUCode: "SKU-1", Quantity: 60, UnitPrice10000: price},
			{ProductID: p01.ID, SKUCode: "SKU-1", Quantity: 20, UnitPrice10000: price},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`UPDATE purchase_order_lines SET units_per_carton=0 WHERE order_id=? AND line_number=2`, orderMissingPacking); err != nil {
		t.Fatal(err)
	}

	book1 := customsWorkbook(t, data, orderFloatSum)
	checkCustomsCells(t, book1, map[string]string{
		"C4": "合计", "D4": "2", "E4": "", "F4": "", "G4": "", "H4": "0.3",
	})
	if raw, err := book1.GetCellValue(purchaseCustomsSheet, "H4", excelize.Options{RawCellValue: true}); err != nil || raw != "0.3" {
		t.Fatalf("H4 raw cell value = %q (%v), want 0.3", raw, err)
	}

	book2 := customsWorkbook(t, data, orderExactSum)
	checkCustomsCells(t, book2, map[string]string{
		"C4": "合计", "D4": "2", "H4": "0.23541875",
	})
	if raw, err := book2.GetCellValue(purchaseCustomsSheet, "H4", excelize.Options{RawCellValue: true}); err != nil || raw != "0.23541875" {
		t.Fatalf("H4 raw cell value = %q (%v), want 0.23541875", raw, err)
	}

	checkCustomsCells(t, customsWorkbook(t, data, orderMissingCarton), map[string]string{
		"D2": "1", "D3": "2", "G3": "待确认", "H3": "待确认",
		"C4": "合计", "D4": "3", "H4": "待确认",
	})
	checkCustomsCells(t, customsWorkbook(t, data, orderMissingPacking), map[string]string{
		"D2": "1", "D3": "待确认", "E3": "待确认", "H3": "待确认",
		"C4": "合计", "D4": "待确认", "H4": "待确认",
	})
}
