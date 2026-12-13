package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/gif"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/xuri/excelize/v2"
)

func checkPurchaseLabelImage(t *testing.T, book *excelize.File, cell, code string) image.Image {
	t.Helper()
	pictures, err := book.GetPictures(purchaseLabelSheet, cell)
	if err != nil || len(pictures) != 1 {
		t.Fatalf("missing label image in %s: %v", cell, err)
	}
	label, err := png.Decode(bytes.NewReader(pictures[0].File))
	if err != nil {
		t.Fatal(err)
	}
	if bounds := label.Bounds(); bounds.Dx() != 472 || bounds.Dy() != 472 {
		t.Fatalf("want 472 × 472 label, got %v", bounds)
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(label)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := qrcode.NewQRCodeReader().DecodeWithoutHints(bitmap)
	if err != nil || decoded.GetText() != code {
		t.Fatalf("incorrect embedded QR: %v (%v)", decoded, err)
	}
	return label
}

func TestPurchaseOrderGroupsProductsInDetailsAndExcel(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	first := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 1, Package: dimensions{10, 10, 10}, Carton: dimensions{10, 10, 10}, UnitsPerCarton: 1},
		SKUs:      []sku{{Code: "A-S", Name: "小号"}, {Code: "A-L", Name: "大号"}},
	}
	longCode, longName := strings.Repeat("📦", 80), strings.Repeat("超长商品规格", 20)
	second := product{Name: first.Name, Logistics: first.Logistics, SKUs: []sku{{Code: longCode, Name: longName}}}
	largePhoto, err := encodeSKUQR("A-L", 192)
	if err != nil {
		t.Fatal(err)
	}
	if err := data.saveProduct(t.Context(), &first, nil, map[int]upload{1: {mediaType: "image/png", content: largePhoto}}); err != nil {
		t.Fatal(err)
	}
	if err := data.saveProduct(t.Context(), &second, nil, nil); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	id, err := data.savePurchaseOrder(t.Context(), 0, purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", Lines: []purchaseLineInput{
		{ProductID: first.ID, SKUCode: "A-S", Quantity: 1, UnitPrice10000: price},
		{ProductID: second.ID, SKUCode: longCode, Quantity: 2, UnitPrice10000: price},
		{ProductID: first.ID, SKUCode: "A-L", Quantity: 3, UnitPrice10000: price},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := data.removeProduct(t.Context(), first.ID, first.Revision); err != nil {
		t.Fatal(err)
	}
	checkOrder := func(wantCodes string, wantNumbers string) {
		t.Helper()
		order, err := data.purchaseOrder(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		var codes, numbers []string
		for _, line := range order.Lines {
			codes = append(codes, line.SKUCode)
			numbers = append(numbers, fmt.Sprint(line.Number))
		}
		if strings.Join(codes, ",") != wantCodes || strings.Join(numbers, ",") != wantNumbers || order.TotalCents != 600 {
			t.Fatalf("incorrect grouped purchase order: %+v", order)
		}
	}
	checkOrder("A-S,A-L,"+longCode, "1,3,2")
	content, err := data.purchaseLabelWorkbook(t.Context(), id, 1)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(content)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	merged, err := book.GetMergeCells(purchaseLabelSheet)
	if err != nil || len(merged) != 1 || merged[0].GetStartAxis() != "A2" || merged[0].GetEndAxis() != "A3" {
		t.Fatalf("expected only the first product's name cells to merge: %v (%v)", merged, err)
	}
	rows, err := book.GetRows(purchaseLabelSheet)
	if err != nil || len(rows) != 5 || rows[1][4] != "A-S" || rows[2][4] != "A-L" || rows[3][4] != longCode || rows[3][1] != longName || rows[4][9] != "6" {
		t.Fatalf("incorrect grouped workbook rows: %v (%v)", rows, err)
	}

	// Stored line 3 moves ahead of line 2. Its photo must move with it.
	pictures, err := book.GetPictures(purchaseLabelSheet, "D3")
	if err != nil || len(pictures) != 1 || !bytes.Equal(pictures[0].File, largePhoto) {
		t.Fatalf("expected the A-L photo in the grouped row D3: %v", err)
	}
	checkPackingCells(t, book, map[string]string{"D2": "无 SKU 图片", "D4": "无 SKU 图片"})
	checkPurchaseLabelImage(t, book, "G4", longCode)

	// Existing databases have names only and still open after the migration.
	if _, err := data.db.Exec(`ALTER TABLE purchase_order_lines DROP COLUMN product_id;
		UPDATE purchase_order_lines SET product_name='另一商品' WHERE line_number=2;`); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	checkOrder("A-S,A-L,"+longCode, "1,3,2")
}

func TestPurchaseLabelNamesAfterRename(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "orders.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	id, item, _ := savePurchaseWithPhotos(t, data, "A", "B", "E")
	oldName := item.Name
	item.Name = "折叠收纳盒"
	item.SKUs = append(item.SKUs, sku{Code: "C", Name: "中号"}, sku{Code: "D", Name: "大号"})
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	// Insert two new SKUs between retained snapshots of the same product.
	price := new(int64(10000))
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", Revision: 1, Lines: []purchaseLineInput{
		{Number: 1, Quantity: 1, UnitPrice10000: price},
		{Number: 2, Quantity: 1, UnitPrice10000: price},
		{ProductID: item.ID, SKUCode: "C", Quantity: 1, UnitPrice10000: price},
		{ProductID: item.ID, SKUCode: "D", Quantity: 1, UnitPrice10000: price},
		{Number: 3, Quantity: 1, UnitPrice10000: price},
	}}
	if _, err := data.savePurchaseOrder(ctx, id, input); err != nil {
		t.Fatal(err)
	}
	book := cartonWorkbook(t, data, id)
	checkPackingCells(t, book, map[string]string{
		"A2": oldName, "A4": item.Name, "A6": oldName,
		"E2": "A", "E3": "B", "E4": "C", "E5": "D", "E6": "E",
	})
	merged, err := book.GetMergeCells(purchaseLabelSheet, true)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"A2": "A3", "A4": "A5"}
	for _, cells := range merged {
		start, end := cells.GetStartAxis(), cells.GetEndAxis()
		if want[start] != end {
			t.Fatalf("unexpected merged range %s:%s", start, end)
		}
		delete(want, start)
	}
	if len(want) != 0 {
		t.Fatalf("missing merged ranges: %v", want)
	}
}

func purchaseTestAPI(t *testing.T) (*store, func(method, path string, body any, status int) *httptest.ResponseRecorder) {
	t.Helper()
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	router, err := newRouter(data, newAccess("test-code", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	const path = "/api/purchase-orders"
	var cookie *http.Cookie
	send := func(method, path string, body any, status int) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		request := httptest.NewRequest(method, path, bytes.NewReader(payload))
		request.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s %s: got status %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	send(http.MethodGet, path, nil, http.StatusUnauthorized)
	send(http.MethodGet, path+"/1/labels.xlsx", nil, http.StatusUnauthorized)
	response := send(http.MethodPost, "/api/session", map[string]string{"code": "test-code"}, http.StatusNoContent)
	cookie = response.Result().Cookies()[0]
	return data, send
}

func TestPurchaseOrderInvalidSnapshotRevisions(t *testing.T) {
	data, send := purchaseTestAPI(t)
	const path = "/api/purchase-orders"
	id, item, _ := savePurchaseWithPhotos(t, data, "BOX")
	mark := shippingMark{Name: "马尼拉", Text: "MANILA"}
	if err := data.saveShippingMark(t.Context(), &mark); err != nil {
		t.Fatal(err)
	}
	orderPath := fmt.Sprintf("%s/%d", path, id)
	before := send(http.MethodGet, orderPath, nil, http.StatusOK)
	beforeList := send(http.MethodGet, path, nil, http.StatusOK)
	// Use raw JSON to distinguish omitted, null and repeated fields.
	payload := func(orderFields, lineFields string) json.RawMessage {
		return json.RawMessage(fmt.Sprintf(`{"date":"2026-03-02","supplier":"新供应商","shippingMarkId":%d,%s
			"lines":[{"productId":%d,"skuCode":"BOX",%s"quantity":5,"unitPrice10000":10000}]}`,
			mark.ID, orderFields, item.ID, lineFields))
	}
	for _, fields := range []string{
		`"revision":null,`, `"revision":1,`, `"revision":-1,`,
		`"revision":0,"revision":0,`, `"revision":1,"revision":0,`,
	} {
		send(http.MethodPost, path, payload(fields, ""), http.StatusBadRequest)
	}
	for _, fields := range []string{
		"", `"revision":2,"revision":1,`, `"revision":1,"revision":2,`,
		`"revision":1,"revision":1,`, `"revision":0,"revision":1,`,
		`"revision":null,"revision":1,`, `"revision":1,"revision":null,`,
		`"revision":2,"Revision":1,`,
	} {
		send(http.MethodPut, orderPath, payload(fields, ""), http.StatusBadRequest)
	}
	for _, value := range []string{"null", "0", "-1", "1.5", `"1"`, "9223372036854775808"} {
		send(http.MethodPut, orderPath, payload(`"revision":`+value+`,`, ""), http.StatusBadRequest)
		badMark := send(http.MethodPost, path, payload(`"shippingMarkRevision":`+value+`,`, ""), http.StatusBadRequest)
		badLine := send(http.MethodPost, path, payload("", `"revision":`+value+`,`), http.StatusBadRequest)
		if !strings.Contains(badMark.Body.String(), "唛头版本号") || !strings.Contains(badLine.Body.String(), "第 1 行") {
			t.Fatalf("expected the invalid field for %s: %s, %s", value, badMark.Body, badLine.Body)
		}
	}
	send(http.MethodPost, path, payload(`"shippingMarkRevision":2,"shippingMarkRevision":1,`, ""), http.StatusBadRequest)
	send(http.MethodPost, path, payload("", `"revision":1,"revision":1,`), http.StatusBadRequest)
	for _, query := range []string{"?revision=1", "?shippingMarkRevision=1"} {
		send(http.MethodPost, path+query, payload("", ""), http.StatusBadRequest)
		send(http.MethodPut, orderPath+query, payload(`"revision":1,`, ""), http.StatusBadRequest)
	}
	send(http.MethodPut, orderPath, payload(`"revision":1,"shippingMarkRevision":null,`, ""), http.StatusBadRequest)
	send(http.MethodPut, orderPath, payload(`"revision":1,`, `"revision":null,`), http.StatusBadRequest)
	after := send(http.MethodGet, orderPath, nil, http.StatusOK)
	afterList := send(http.MethodGet, path, nil, http.StatusOK)
	if !bytes.Equal(before.Body.Bytes(), after.Body.Bytes()) || !bytes.Equal(beforeList.Body.Bytes(), afterList.Body.Bytes()) {
		t.Fatalf("rejected writes changed the order or created another one: %s, %s", after.Body, afterList.Body)
	}

	// Older clients omit the order revision on creation. The web form sends zero.
	send(http.MethodPost, path, payload("", ""), http.StatusCreated)
	send(http.MethodPost, path, payload(`"revision":0,`, `"revision":1,`), http.StatusCreated)

	// A legacy client can omit both snapshot revisions when editing an order.
	send(http.MethodPut, orderPath, payload(`"revision":1,`, ""), http.StatusOK)
	saved, err := data.purchaseOrder(t.Context(), id)
	if err != nil || saved.ShippingMark == nil || saved.ShippingMark.Text != mark.Text || len(saved.Lines) != 1 ||
		saved.Lines[0].Quantity != 5 || saved.Lines[0].UnitsPerCarton != int64(item.Logistics.UnitsPerCarton) {
		t.Fatalf("missing snapshots after unversioned selection: %+v, %v", saved, err)
	}
}

func TestPurchaseOrderShippingMarkRevision(t *testing.T) {
	data, send := purchaseTestAPI(t)
	const path = "/api/purchase-orders"
	const marks = "/api/shipping-marks"
	item := product{Name: "收纳盒", SKUs: []sku{{Code: "BOX", Name: "白色"}}}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	var mark shippingMark
	writeMark := func(method, url, name, text string, status int) {
		t.Helper()
		response := send(method, url, map[string]string{"name": name, "text": text}, status)
		if err := json.Unmarshal(response.Body.Bytes(), &mark); err != nil {
			t.Fatal(err)
		}
	}
	writeMark(http.MethodPost, marks, "菲律宾", "MANILA", http.StatusCreated)
	markPath := fmt.Sprintf("%s/%d", marks, mark.ID)
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", ShippingMarkRevision: positiveIntInput(mark.Revision),
		Lines: []purchaseLineInput{{ProductID: item.ID, SKUCode: "BOX", Quantity: 2, UnitPrice10000: new(int64(10000))}}}
	send(http.MethodPost, path, input, http.StatusBadRequest)
	input.ShippingMarkID = new(int64)
	send(http.MethodPost, path, input, http.StatusBadRequest)
	input.ShippingMarkID = &mark.ID
	writeMark(http.MethodPut, markPath, mark.Name, "  CEBU\nPH  ", http.StatusOK)
	conflict := send(http.MethodPost, path, input, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), `"field":"shippingMarkId"`) {
		t.Fatalf("missing mark conflict: %s", conflict.Body)
	}
	if list := send(http.MethodGet, path, nil, http.StatusOK); !strings.Contains(list.Body.String(), `"items":[]`) {
		t.Fatalf("stale mark created an order: %s", list.Body)
	}
	input.ShippingMarkRevision = positiveIntInput(mark.Revision)
	created := send(http.MethodPost, path, input, http.StatusCreated)
	var result struct{ ID int64 }
	if err := json.Unmarshal(created.Body.Bytes(), &result); err != nil {
		t.Fatal(err)
	}
	orderPath := fmt.Sprintf("%s/%d", path, result.ID)
	before := send(http.MethodGet, orderPath, nil, http.StatusOK)
	var order purchaseOrder
	if err := json.Unmarshal(before.Body.Bytes(), &order); err != nil || order.ShippingMark == nil || order.ShippingMark.Text != mark.Text {
		t.Fatalf("retry lost the selected mark: %s", before.Body)
	}
	input.Revision, input.Supplier = order.Revision, "新供应商"
	input.Lines[0] = purchaseLineInput{Number: 1, Quantity: 7, UnitPrice10000: new(int64(10000))}
	writeMark(http.MethodPut, markPath, "宿务", mark.Text, http.StatusOK)
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	input.ShippingMarkRevision = positiveIntInput(mark.Revision)
	send(http.MethodDelete, markPath, nil, http.StatusNoContent)
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	input.ShippingMarkRevision = 0
	send(http.MethodPut, orderPath, input, http.StatusBadRequest)
	after := send(http.MethodGet, orderPath, nil, http.StatusOK)
	if !bytes.Equal(before.Body.Bytes(), after.Body.Bytes()) {
		t.Fatalf("rejected mark change modified the order: %s", after.Body)
	}
	input.ShippingMarkID = nil
	send(http.MethodPut, orderPath, input, http.StatusOK)
	retry := send(http.MethodGet, orderPath, nil, http.StatusOK)
	var saved purchaseOrder
	if err := json.Unmarshal(retry.Body.Bytes(), &saved); err != nil || saved.ShippingMark == nil || *saved.ShippingMark != *order.ShippingMark ||
		saved.Supplier != input.Supplier || saved.LineCount != 1 || saved.Lines[0].Quantity != 7 {
		t.Fatalf("retry failed to keep the original mark and apply the edits: %s", retry.Body)
	}
}

func TestPurchaseOrderHistory(t *testing.T) {
	data, send := purchaseTestAPI(t)
	const path = "/api/purchase-orders"
	item := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20},
		SKUs:      []sku{{Code: "BOX-S", Name: "小号", Notes: "分装\n勿压", Cost: 25}, {Code: "BOX-L-Ü", Name: "大号", Cost: 30}},
	}
	sampleImage := func(text string) upload {
		t.Helper()
		content, err := encodeSKUQR(text, 384)
		if err != nil {
			t.Fatal(err)
		}
		return upload{mediaType: "image/png", content: content}
	}
	original := sampleImage("original SKU image")
	if err := data.saveProduct(t.Context(), &item, nil, map[int]upload{0: original}); err != nil {
		t.Fatal(err)
	}
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: " 深圳供货商 ÉTÉ ", Notes: "首批", Lines: []purchaseLineInput{
		{ProductID: item.ID, SKUCode: "BOX-S", Quantity: 2, UnitPrice10000: new(int64(10025))},
		{ProductID: item.ID, SKUCode: item.SKUs[1].Code, Quantity: 3, UnitPrice10000: new(int64(20000))},
	}}
	input.Lines[1].SKUCode = "BOX-S"
	send(http.MethodPost, path, input, http.StatusBadRequest)
	input.Lines[1].SKUCode = "MISSING"
	send(http.MethodPost, path, input, http.StatusBadRequest)
	input.Lines[1].Revision = positiveIntInput(item.Revision)
	send(http.MethodPost, path, input, http.StatusConflict)
	input.Lines[1].SKUCode = item.SKUs[1].Code

	// The same SKU code can now refer to different packing than the buyer saw.
	item.SKUs[1].Overrides.UnitsPerCarton = new(8)
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	conflict := send(http.MethodPost, path, input, http.StatusConflict)
	if !strings.Contains(conflict.Body.String(), "第 2 行") {
		t.Fatalf("expected the changed SKU to be identified: %s", conflict.Body)
	}
	response := send(http.MethodGet, path, nil, http.StatusOK)
	if !strings.Contains(response.Body.String(), `"items":[]`) {
		t.Fatalf("failed save left a purchase order: %s", response.Body)
	}
	input.Lines[1].Revision = positiveIntInput(item.Revision)
	response = send(http.MethodPost, path, input, http.StatusCreated)
	var result struct{ ID int64 }
	if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.ID == 0 {
		t.Fatalf("invalid created ID: %s", response.Body)
	}
	orderPath := fmt.Sprintf("%s/%d", path, result.ID)
	readOrder := func() purchaseOrder {
		t.Helper()
		response := send(http.MethodGet, orderPath, nil, http.StatusOK)
		var order purchaseOrder
		if err := json.Unmarshal(response.Body.Bytes(), &order); err != nil {
			t.Fatal(err)
		}
		return order
	}
	order := readOrder()
	if order.TotalCents != 801 || order.LineCount != 2 || order.Supplier != "深圳供货商 ÉTÉ" ||
		order.Lines[0].UnitPrice10000 != 10025 || order.Lines[1].UnitsPerCarton != 8 {
		t.Fatalf("incorrect saved order: %+v", order)
	}
	for _, query := range []string{
		"?q=box-l&from=2026-03-01&to=2026-03-01", "?from=2026-03-01", "?to=2026-03-01", "?from=&to=",
		"?q=été", "?q=L-ü", fmt.Sprintf("?q=CG-%06d", order.ID),
	} {
		listed := send(http.MethodGet, path+query, nil, http.StatusOK)
		if !strings.Contains(listed.Body.String(), `"totalCents":"801"`) {
			t.Fatalf("search %s missed the order: %s", query, listed.Body)
		}
	}
	for _, query := range []string{
		"?q=BOX&q=other", "?from=&from=2026-03-02", "?to=2026-03-01&to=", "?offset=0&offset=0",
	} {
		send(http.MethodGet, path+query, nil, http.StatusBadRequest)
	}
	for _, query := range []string{"?from=2026-03-02", "?to=2026-02-28", "?q=ete", "?q=L-u"} {
		excluded := send(http.MethodGet, path+query, nil, http.StatusOK)
		if !strings.Contains(excluded.Body.String(), `"items":[]`) {
			t.Fatalf("search %s returned the order: %s", query, excluded.Body)
		}
	}

	for _, invalid := range []string{"", "0", "-1", "1.5", "9223372036854775808", "1&revision=2"} {
		send(http.MethodGet, orderPath+"/labels.xlsx?revision="+invalid, nil, http.StatusBadRequest)
	}
	readWorkbook := func(id, revision int64) *excelize.File {
		t.Helper()
		url := fmt.Sprintf("%s/%d/labels.xlsx", path, id)
		if revision != 0 {
			url += fmt.Sprintf("?revision=%d", revision)
		}
		result := send(http.MethodGet, url, nil, http.StatusOK)
		if result.Header().Get("Content-Type") != "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet" ||
			result.Header().Get("Content-Disposition") != fmt.Sprintf(`attachment; filename="CG-%06d-labels.xlsx"`, id) {
			t.Fatalf("incorrect download headers: %v", result.Header())
		}
		book, err := excelize.OpenReader(result.Body)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { book.Close() })
		return book
	}
	checkImage := func(book *excelize.File, cell string, want upload) {
		t.Helper()
		pictures, err := book.GetPictures(purchaseLabelSheet, cell)
		if err != nil {
			t.Fatal(err)
		}
		if len(want.content) == 0 {
			value, err := book.GetCellValue(purchaseLabelSheet, cell)
			if err != nil || len(pictures) != 0 || value != "无 SKU 图片" {
				t.Fatalf("want missing image at %s, got %d pictures and %q (%v)", cell, len(pictures), value, err)
			}
			return
		}
		if len(pictures) != 1 || !bytes.Equal(pictures[0].File, want.content) {
			t.Fatalf("expected full-resolution SKU image at %s", cell)
		}
	}
	book := readWorkbook(order.ID, order.Revision)
	checkImage(book, "D2", original)
	checkImage(book, "D3", upload{})
	for cell, want := range map[string]string{"C1": "SKU 备注", "C2": "分装\n勿压", "C3": "", "G1": "标签", "G2": "", "G3": ""} {
		value, err := book.GetCellValue(purchaseLabelSheet, cell)
		if err != nil || value != want {
			t.Fatalf("incorrect label text in %s: %q (%v)", cell, value, err)
		}
	}
	qrImage := checkPurchaseLabelImage(t, book, "G2", "BOX-S")
	bounds := qrImage.Bounds()
	qrTop, qrWidth := -1, 0
	for y := 0; y < 72; y++ {
		first, last := bounds.Max.X, -1
		for x := 0; x < bounds.Max.X; x++ {
			red, _, _, _ := qrImage.At(x, y).RGBA()
			if red < 0x8000 {
				first = min(first, x)
				last = x
			}
		}
		if last >= first {
			qrTop, qrWidth = y, last-first+1
			break
		}
	}
	if qrTop < 0 || qrTop > 60 || qrWidth < 294 {
		t.Fatalf("expected compact QR placement, got y=%d and width=%d", qrTop, qrWidth)
	}
	var inkBands int
	previousInk := false
	for y := 3 * bounds.Dy() / 4; y < bounds.Max.Y; y++ {
		ink := false
		for x := 0; x < bounds.Max.X; x++ {
			red, _, _, _ := qrImage.At(x, y).RGBA()
			ink = ink || red < 0x8000
		}
		if ink && !previousInk {
			inkBands++
		}
		previousInk = ink
	}
	if inkBands != 2 {
		t.Fatalf("want separate code and name rendered into PNG, got %d bands", inkBands)
	}

	// A legacy order still has its original text rows but has no image snapshot records.
	var legacyID int64
	if err := data.db.QueryRow(`INSERT INTO purchase_orders(purchase_date, supplier, notes)
		SELECT purchase_date, supplier, notes FROM purchase_orders WHERE id=? RETURNING id`, order.ID).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`INSERT INTO purchase_order_lines
		(order_id, line_number, product_name, sku_code, sku_name, quantity, unit_price_10000)
		SELECT ?, line_number, product_name, sku_code, sku_name, quantity, unit_price_10000
		FROM purchase_order_lines WHERE order_id=?`, legacyID, order.ID); err != nil {
		t.Fatal(err)
	}
	checkImage(readWorkbook(legacyID, 0), "D2", original)

	// A new row cannot duplicate a retained row, even when submitted first or
	// when the retained snapshot predates product IDs.
	duplicateEdit := purchaseOrderInput{
		Date: input.Date, Supplier: input.Supplier, Revision: order.Revision,
		Lines: []purchaseLineInput{input.Lines[0], {Number: 1, Quantity: 1, UnitPrice10000: new(int64(0))}},
	}
	for _, id := range []int64{order.ID, legacyID} {
		rejected := send(http.MethodPut, fmt.Sprintf("%s/%d", path, id), duplicateEdit, http.StatusBadRequest)
		if !strings.Contains(rejected.Body.String(), "BOX-S") {
			t.Fatalf("expected the duplicate SKU in the validation error: %s", rejected.Body)
		}
	}

	replacement := sampleImage("replacement SKU image")
	if err := data.saveProduct(t.Context(), &item, nil, map[int]upload{0: replacement, 1: replacement}); err != nil {
		t.Fatal(err)
	}
	book = readWorkbook(order.ID, order.Revision)
	checkImage(book, "D2", original)
	checkImage(book, "D3", upload{})

	// The legacy order can use the current photo for the unique small SKU.
	// The large SKU has two matches, even though only one has a photo.
	other := product{Name: item.Name, Logistics: item.Logistics, SKUs: []sku{{Code: item.SKUs[1].Code, Name: item.SKUs[1].Name}}}
	if err := data.saveProduct(t.Context(), &other, nil, nil); err != nil {
		t.Fatal(err)
	}
	legacyBook := readWorkbook(legacyID, 0)
	checkImage(legacyBook, "D2", replacement)
	checkImage(legacyBook, "D3", upload{})

	// A stale new line must not change a retained line or advance the order revision.
	input.Revision = order.Revision
	input.Lines[0] = purchaseLineInput{Number: 1, Quantity: 9, UnitPrice10000: new(int64(10025))}
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	if unchanged := readOrder(); unchanged.Revision != order.Revision || unchanged.LineCount != order.LineCount ||
		unchanged.Lines[0].Quantity != order.Lines[0].Quantity || unchanged.TotalCents != order.TotalCents {
		t.Fatalf("rejected edit changed the purchase order: %+v", unchanged)
	}
	input.Lines[0].Revision = positiveIntInput(item.Revision)
	send(http.MethodPut, orderPath, input, http.StatusBadRequest)
	input.Lines = []purchaseLineInput{
		{Number: 2, Quantity: 3, UnitPrice10000: new(int64(20000))},
		{Number: 1, Quantity: 2, UnitPrice10000: new(int64(10025))},
	}
	send(http.MethodPut, orderPath, input, http.StatusOK)
	stale := send(http.MethodGet, fmt.Sprintf("%s/labels.xlsx?revision=%d", orderPath, order.Revision), nil, http.StatusConflict)
	if stale.Header().Get("Content-Disposition") != "" || !strings.Contains(stale.Body.String(), "重新打开采购单") {
		t.Fatalf("expected a refresh prompt instead of labels for a different revision: %s", stale.Body)
	}
	order = readOrder()
	book = readWorkbook(order.ID, order.Revision)
	checkImage(book, "D2", upload{})
	checkImage(book, "D3", original)

	if err := data.removeProduct(t.Context(), item.ID, item.Revision); err != nil {
		t.Fatal(err)
	}
	input.Revision = order.Revision
	checkImage(readWorkbook(legacyID, 0), "D2", upload{})
	input.Lines = []purchaseLineInput{{Number: 2, Quantity: 4, UnitPrice10000: new(int64(10025))}}
	send(http.MethodPut, orderPath, input, http.StatusOK)
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	order = readOrder()
	if order.TotalCents != 401 || order.LineCount != 1 || order.Revision != 3 ||
		order.Lines[0].ProductName != "收纳盒" || order.Lines[0].SKUName != "小号" || order.Lines[0].SKUCode != "BOX-S" {
		t.Fatalf("catalog deletion or edit changed the historical SKU: %+v", order)
	}
	book = readWorkbook(order.ID, 0)
	checkImage(book, "D2", original)
	rows, err := book.GetRows(purchaseLabelSheet)
	if err != nil || len(rows) != 3 || strings.Join(rows[1], "|") != "收纳盒|小号|分装\n勿压||BOX-S|4|||20|1" || rows[2][9] != "1" {
		t.Fatalf("incorrect worksheet values: %v (%v)", rows, err)
	}
}

func TestPurchaseOrderLegacyDuplicateCodes(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	item := product{Name: "收纳盒", Logistics: logistics{UnitsPerCarton: 12}, SKUs: []sku{
		{Code: "A", Name: "白色", Notes: "单独装袋", Overrides: logisticsOverrides{UnitsPerCarton: new(5)}},
		{Code: "A", Name: "旧白色"},
		{Code: "B", Name: "蓝色"},
		{Code: "B", Name: "旧蓝色", Notes: "旧备注", Overrides: logisticsOverrides{UnitsPerCarton: new(3)}},
	}}
	content, err := encodeSKUQR("photo", 192)
	if err != nil {
		t.Fatal(err)
	}
	photo := upload{mediaType: "image/png", content: content}
	if err := data.saveProduct(ctx, &item, nil, map[int]upload{0: photo, 3: photo}); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	id, err := data.savePurchaseOrder(ctx, 0, purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", Lines: []purchaseLineInput{
		{ProductID: item.ID, SKUCode: "A", Quantity: 6, UnitPrice10000: price},
		{ProductID: item.ID, SKUCode: "B", Quantity: 6, UnitPrice10000: price},
	}})
	if err != nil {
		t.Fatal(err)
	}
	book := cartonWorkbook(t, data, id)
	checkPackingCells(t, book, map[string]string{
		"B2": "白色", "C2": "单独装袋", "I2": "5", "J2": "2",
		"B3": "蓝色", "C3": "", "D3": "无 SKU 图片", "I3": "12", "J3": "1",
	})
	pictures, err := book.GetPictures(purchaseLabelSheet, "D2")
	if err != nil || len(pictures) != 1 || !bytes.Equal(pictures[0].File, content) {
		t.Fatalf("expected the first matching SKU's photo at D2: %v", err)
	}
}

func savePurchaseWithPhotos(t *testing.T, data *store, codes ...string) (int64, product, map[int]upload) {
	t.Helper()
	ctx := t.Context()
	item := product{Name: "收纳盒", Logistics: logistics{UnitsPerCarton: 5}}
	images := make(map[int]upload)
	for i, code := range codes {
		item.SKUs = append(item.SKUs, sku{Code: code, Name: code})
		content, err := encodeSKUQR(code, 192)
		if err != nil {
			t.Fatal(err)
		}
		images[i] = upload{mediaType: "image/png", content: content}
	}
	if err := data.saveProduct(ctx, &item, nil, images); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商"}
	for _, entry := range item.SKUs {
		input.Lines = append(input.Lines, purchaseLineInput{ProductID: item.ID, SKUCode: entry.Code, Quantity: 1, UnitPrice10000: price})
	}
	id, err := data.savePurchaseOrder(ctx, 0, input)
	if err != nil {
		t.Fatal(err)
	}
	return id, item, images
}

type purchaseDetailResponse struct {
	*httptest.ResponseRecorder
	beforeWrite func()
}

func (w purchaseDetailResponse) WriteHeader(status int) {
	w.beforeWrite()
	w.ResponseRecorder.WriteHeader(status)
}

func TestPurchaseOrderListDuringDetailResponse(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "orders.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	router, err := newRouter(data, newAccess("", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	id, _, _ := savePurchaseWithPhotos(t, data, "BOX")
	const path = "/api/purchase-orders"
	for _, test := range []struct {
		id     int64
		status int
	}{{id, http.StatusOK}, {id + 1, http.StatusNotFound}} {
		list := httptest.NewRecorder()
		// Simulate a slow client by holding the detail response until a second request finishes.
		detail := purchaseDetailResponse{httptest.NewRecorder(), func() {
			ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
			defer cancel()
			router.ServeHTTP(list, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		}}
		router.ServeHTTP(detail, httptest.NewRequest(http.MethodGet, fmt.Sprintf("%s/%d", path, test.id), nil))
		if detail.Code != test.status || list.Code != http.StatusOK || !strings.Contains(list.Body.String(), `"totalCents":"100"`) {
			t.Fatalf("detail %d returned %d, list returned %d: %s", test.id, detail.Code, list.Code, list.Body)
		}
	}
}

func TestPurchaseOrderMixedLineEdits(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "orders.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	id, item, images := savePurchaseWithPhotos(t, data, "A", "B", "C", "D")
	// Re-add A without its old photo, move C into A's slot, edit B in place and keep D unchanged.
	item.SKUs[0].ImageID = 0
	item.SKUs[2].ImageID = 0
	if err := data.saveProduct(ctx, &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	price := new(int64(10000))
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", Revision: 1, Lines: []purchaseLineInput{
		{Number: 3, Quantity: 3, UnitPrice10000: price},
		{Number: 2, Quantity: 2, UnitPrice10000: new(int64(12500))},
		{ProductID: item.ID, SKUCode: "A", Quantity: 1, UnitPrice10000: price},
		{Number: 4, Quantity: 1, UnitPrice10000: price},
	}}
	if _, err := data.savePurchaseOrder(ctx, id, input); err != nil {
		t.Fatal(err)
	}
	var saved purchaseLabelSnapshot
	defer saved.close()
	if err := saved.load(ctx, data.db, id, 2, maxImageSize); err != nil {
		t.Fatal(err)
	}
	if saved.Revision != 2 || saved.TotalCents != 750 || len(saved.Lines) != 4 {
		t.Fatalf("incorrect edited purchase: %+v", saved.purchaseOrder)
	}
	for i, want := range []struct {
		code  string
		photo []byte
	}{{"C", images[2].content}, {"B", images[1].content}, {"A", nil}, {"D", images[3].content}} {
		line := saved.Lines[i]
		if line.Number != i+1 || line.SKUCode != want.code || !bytes.Equal(saved.photos[i].content, want.photo) {
			t.Fatalf("expected SKU %s and its photo at line %d, got %+v", want.code, i+1, line)
		}
	}
}

func TestPurchaseLabelSnapshotSurvivesEdits(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "orders.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	id, _, images := savePurchaseWithPhotos(t, data, "BOX-S", "BOX-M", "BOX-L")
	var snapshot purchaseLabelSnapshot
	defer snapshot.close()
	// Keep the first image in memory and spill the remaining two.
	if err := snapshot.load(ctx, data.db, id, 1, len(images[0].content)); err != nil {
		t.Fatal(err)
	}
	// An edit on the sole connection must finish before the workbook is rendered.
	editCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: "供应商", Revision: 1,
		Lines: []purchaseLineInput{{Number: 3, Quantity: 20, UnitPrice10000: new(int64(10000))}}}
	if _, err := data.savePurchaseOrder(editCtx, id, input); err != nil {
		t.Fatal(err)
	}
	content, err := snapshot.workbook(ctx)
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(content)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	checkPackingCells(t, book, map[string]string{"E2": "BOX-S", "E3": "BOX-M", "E4": "BOX-L", "F4": "1", "J5": "3"})
	for i, cell := range []string{"D2", "D3", "D4"} {
		photos, err := book.GetPictures(purchaseLabelSheet, cell)
		if err != nil || len(photos) != 1 || !bytes.Equal(photos[0].File, images[i].content) {
			t.Fatalf("expected the original photo at %s: %v", cell, err)
		}
	}
}

func TestPurchaseLabelGIFCanvas(t *testing.T) {
	photo := func(frame image.Rectangle) purchaseLabelPhoto {
		t.Helper()
		first := image.NewPaletted(frame, color.Palette{color.White, color.Black})
		second := image.NewPaletted(image.Rect(0, 0, 2, 2), first.Palette)
		var src bytes.Buffer
		if err := gif.EncodeAll(&src, &gif.GIF{
			Config: image.Config{Width: 1536, Height: 768},
			Image:  []*image.Paletted{first, second},
			Delay:  []int{10, 10},
		}); err != nil {
			t.Fatal(err)
		}
		return purchaseLabelPhoto{upload: upload{mediaType: "image/gif", content: src.Bytes()}}
	}
	order := purchaseLabelSnapshot{
		purchaseOrder: purchaseOrder{Lines: []purchaseLine{
			{SKUCode: "BOX-S", SKUName: "小号", Quantity: 1},
			{SKUCode: "BOX-M", SKUName: "中号", Quantity: 1},
		}},
		photos: []purchaseLabelPhoto{
			photo(image.Rect(1534, 766, 1535, 767)), // Half a pixel after scaling, in the bottom right.
			photo(image.Rect(0, 0, 0, 1)),           // Empty first frame, valid second frame.
		},
	}
	content, err := order.workbook(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenReader(content)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	pictures, err := book.GetPictures(purchaseLabelSheet, "D2")
	if err != nil || len(pictures) != 1 {
		t.Fatalf("expected one SKU photo: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pictures[0].File))
	if err != nil || img.Bounds().Size() != image.Pt(768, 384) {
		t.Fatalf("expected a 768 × 384 GIF preview: %v", err)
	}
	for _, p := range []image.Point{{0, 0}, {766, 383}, {767, 382}, {767, 383}} {
		_, _, _, alpha := img.At(p.X, p.Y).RGBA()
		if (alpha != 0) != (p == image.Pt(767, 383)) {
			t.Fatalf("unexpected alpha %d at %v", alpha, p)
		}
	}
	format := pictures[0].Format
	if format.OffsetX != purchaseLabelImagePadding || format.OffsetY != purchaseLabelImagePadding+purchaseLabelImageSize/4 {
		t.Fatalf("GIF canvas is not centered: %+v", format)
	}
	if status, err := book.GetCellValue(purchaseLabelSheet, "D3"); err != nil || status != "SKU 图片无法读取" {
		t.Fatalf("unexpected empty frame status %q: %v", status, err)
	}
}

func TestPurchaseLabelLargeSKUPhoto(t *testing.T) {
	var src bytes.Buffer
	if err := png.Encode(&src, image.NewGray(image.Rect(0, 0, 1200, 800))); err != nil {
		t.Fatal(err)
	}
	book := excelize.NewFile()
	defer book.Close()
	if err := formatPurchaseLabelSheet(book, 1); err != nil {
		t.Fatal(err)
	}
	if err := writePurchaseLabelRow(book, 2, purchaseLine{SKUCode: "BOX", SKUName: "收纳盒"}, upload{mediaType: "image/png", content: src.Bytes()}, nil); err != nil {
		t.Fatal(err)
	}
	pictures, err := book.GetPictures(purchaseLabelSheet, "D2")
	if err != nil || len(pictures) != 1 {
		t.Fatalf("expected one SKU photo: %v", err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(pictures[0].File))
	if err != nil || config.Width != 768 || config.Height != 512 {
		t.Fatalf("embedded photo is %d × %d, want 768 × 512: %v", config.Width, config.Height, err)
	}
}
