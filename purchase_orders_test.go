package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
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
	response := send(http.MethodPost, "/api/session", map[string]string{"code": "test-code"}, http.StatusNoContent)
	cookie = response.Result().Cookies()[0]

	item := product{
		Name:      "收纳盒",
		Logistics: logistics{Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20},
		SKUs:      []sku{{Code: "BOX-S", Name: "小号", Cost: 25}, {Code: "BOX-L", Name: "大号", Cost: 30}},
	}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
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

	if err := data.removeProduct(t.Context(), item.ID, item.Revision); err != nil {
		t.Fatal(err)
	}
	input.Revision = order.Revision
	input.Lines = []purchaseLineInput{{Number: 1, Quantity: 4, UnitPrice10000: new(int64(10025))}}
	send(http.MethodPut, orderPath, input, http.StatusOK)
	send(http.MethodPut, orderPath, input, http.StatusConflict)
	order = readOrder()
	if order.TotalCents != 401 || order.LineCount != 1 || order.Revision != 2 ||
		order.Lines[0].ProductName != "收纳盒" || order.Lines[0].SKUName != "小号" || order.Lines[0].SKUCode != "BOX-S" {
		t.Fatalf("catalog deletion or edit changed the historical SKU: %+v", order)
	}
}
