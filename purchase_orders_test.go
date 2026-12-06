package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image/png"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
	"github.com/xuri/excelize/v2"
)

func TestPurchaseOrderHistory(t *testing.T) {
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

	item := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20},
		SKUs:      []sku{{Code: "BOX-S", Name: "小号", Cost: 25}, {Code: "BOX-L", Name: "大号", Cost: 30}},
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
	input := purchaseOrderInput{Date: "2026-03-01", Supplier: " 深圳供货商 ", Notes: "首批", Lines: []purchaseLineInput{
		{ProductID: item.ID, SKUCode: "BOX-S", Quantity: 2, UnitPrice10000: new(int64(10025))},
		{ProductID: item.ID, SKUCode: "BOX-L", Quantity: 3, UnitPrice10000: new(int64(20000))},
	}}
	input.Lines[1].SKUCode = "MISSING"
	send(http.MethodPost, path, input, http.StatusBadRequest)
	response = send(http.MethodGet, path, nil, http.StatusOK)
	if !strings.Contains(response.Body.String(), `"items":[]`) {
		t.Fatalf("failed save left a purchase order: %s", response.Body)
	}
	input.Lines[1].SKUCode = "BOX-L"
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
	if order.TotalCents != 801 || order.LineCount != 2 || order.Supplier != "深圳供货商" || order.Lines[0].UnitPrice10000 != 10025 {
		t.Fatalf("incorrect saved order: %+v", order)
	}
	listed := send(http.MethodGet, path+"?q=box-l&from=2026-03-01&to=2026-03-01", nil, http.StatusOK)
	if !strings.Contains(listed.Body.String(), `"totalCents":"801"`) {
		t.Fatalf("SKU/date search missed the order: %s", listed.Body)
	}
	excluded := send(http.MethodGet, path+"?from=2026-03-02", nil, http.StatusOK)
	if !strings.Contains(excluded.Body.String(), `"items":[]`) {
		t.Fatalf("date filter returned the order: %s", excluded.Body)
	}

	readWorkbook := func(id int64) *excelize.File {
		t.Helper()
		result := send(http.MethodGet, fmt.Sprintf("%s/%d/labels.xlsx", path, id), nil, http.StatusOK)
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
		thumbnail, _, _, err := purchasePhotoThumbnail(want)
		if err != nil || len(pictures) != 1 || !bytes.Equal(pictures[0].File, thumbnail) {
			t.Fatalf("incorrect embedded image at %s (%v)", cell, err)
		}
	}
	book := readWorkbook(order.ID)
	checkImage(book, "C2", original)
	checkImage(book, "C3", upload{})
	qr, err := book.GetPictures(purchaseLabelSheet, "F2")
	if err != nil || len(qr) != 1 {
		t.Fatalf("missing QR image: %v", err)
	}
	qrImage, err := png.Decode(bytes.NewReader(qr[0].File))
	if err != nil {
		t.Fatal(err)
	}
	bitmap, err := gozxing.NewBinaryBitmapFromImage(qrImage)
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := qrcode.NewQRCodeReader().DecodeWithoutHints(bitmap)
	if err != nil || decoded.GetText() != "BOX-S" {
		t.Fatalf("incorrect embedded QR: %v (%v)", decoded, err)
	}

	// A legacy order still has its original text rows but has no image snapshot records.
	var legacyID int64
	if err := data.db.QueryRow(`INSERT INTO purchase_orders(purchase_date, supplier, notes)
		SELECT purchase_date, supplier, notes FROM purchase_orders WHERE id=? RETURNING id`, order.ID).Scan(&legacyID); err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`INSERT INTO purchase_order_lines
		SELECT ?, line_number, product_name, sku_code, sku_name, quantity, unit_price_10000
		FROM purchase_order_lines WHERE order_id=?`, legacyID, order.ID); err != nil {
		t.Fatal(err)
	}
	checkImage(readWorkbook(legacyID), "C2", original)

	replacement := sampleImage("replacement SKU image")
	if err := data.saveProduct(t.Context(), &item, nil, map[int]upload{0: replacement, 1: replacement}); err != nil {
		t.Fatal(err)
	}
	checkImage(readWorkbook(legacyID), "C2", replacement)
	book = readWorkbook(order.ID)
	checkImage(book, "C2", original)
	checkImage(book, "C3", upload{})

	input.Revision = order.Revision
	input.Lines = []purchaseLineInput{
		{Number: 2, Quantity: 3, UnitPrice10000: new(int64(20000))},
		{Number: 1, Quantity: 2, UnitPrice10000: new(int64(10025))},
	}
	send(http.MethodPut, orderPath, input, http.StatusOK)
	order = readOrder()
	book = readWorkbook(order.ID)
	checkImage(book, "C2", upload{})
	checkImage(book, "C3", original)

	if err := data.removeProduct(t.Context(), item.ID, item.Revision); err != nil {
		t.Fatal(err)
	}
	input.Revision = order.Revision
	checkImage(readWorkbook(legacyID), "C2", upload{})
	input.Lines = []purchaseLineInput{{Number: 2, Quantity: 4, UnitPrice10000: new(int64(10025))}}
	send(http.MethodPut, orderPath, input, http.StatusOK)
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	order = readOrder()
	if order.TotalCents != 401 || order.LineCount != 1 || order.Revision != 3 ||
		order.Lines[0].ProductName != "收纳盒" || order.Lines[0].SKUName != "小号" || order.Lines[0].SKUCode != "BOX-S" {
		t.Fatalf("catalog deletion or edit changed the historical SKU: %+v", order)
	}
	book = readWorkbook(order.ID)
	checkImage(book, "C2", original)
	rows, err := book.GetRows(purchaseLabelSheet)
	if err != nil || len(rows) != 2 || strings.Join(rows[1], "|") != "收纳盒|小号||BOX-S|4" {
		t.Fatalf("incorrect worksheet values: %v (%v)", rows, err)
	}
}
