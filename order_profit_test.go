package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestOrderProfit(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	router, err := newRouter(data, newAccess("test-code", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	send := func(path string, body []byte, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(http.MethodPost, path, bytes.NewReader(body))
		request.Header.Set("Content-Type", "application/json")
		if cookie != nil {
			request.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != status {
			t.Fatalf("%s: got status %d, want %d: %s", path, response.Code, status, response.Body)
		}
		return response
	}
	send("/api/order-profit", nil, nil, http.StatusUnauthorized)
	cookie := send("/api/session", []byte(`{"code":"test-code"}`), nil, http.StatusNoContent).Result().Cookies()[0]

	defaults := logistics{Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20}
	first := product{Name: "收纳盒", Logistics: defaults, SKUs: []sku{
		{Code: "BLUE", Name: "蓝色", Cost: 25},
		{Code: `红色 "大号"`, Name: "红色", Cost: 15, Overrides: logisticsOverrides{UnitsPerCarton: new(30)}},
	}}
	second := product{Name: "整理袋", Logistics: defaults, SKUs: []sku{{
		Code: "BLUE", Name: "蓝色", Cost: 12.35,
		Overrides: logisticsOverrides{Carton: &dimensions{120, 40, 50}, UnitsPerCarton: new(10)},
	}}}
	for _, item := range []*product{&first, &second} {
		if err := data.saveProduct(t.Context(), item, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	if err := data.saveExchangeRate(t.Context(), &exchangeRate{Currency: "USD", ManualRate: new(7.0)}); err != nil {
		t.Fatal(err)
	}
	profile := market{Name: "美国", Platform: "商城", Currency: "USD", FreightRate: new(500.0), FixedFee: 2, FeePercent: 15, DiscountPercent: 10}
	if err := data.saveMarket(t.Context(), &profile); err != nil {
		t.Fatal(err)
	}

	sendProfit := func(input orderProfitInput, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return send("/api/order-profit", body, cookie, status)
	}
	check := func(input orderProfitInput, want orderProfitResult) {
		t.Helper()
		response := sendProfit(input, http.StatusOK)
		var actual orderProfitResult
		if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
			t.Fatal(err)
		}
		if actual.ReceivedCNY != want.ReceivedCNY || actual.TotalCostCNY != want.TotalCostCNY ||
			actual.ProfitCNY != want.ProfitCNY || actual.ExchangeRate != want.ExchangeRate ||
			actual.RateInfo.Source != want.RateInfo.Source || !slices.Equal(actual.Items, want.Items) {
			t.Fatalf("got %+v, want %+v", actual, want)
		}
	}
	input := orderProfitInput{
		Currency: "CNY",
		Received: new(0.0),
		Items:    []orderProfitItem{{first.ID, "BLUE", 2}, {second.ID, "BLUE", 3}},
	}
	check(input, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, TotalCostCNY: 87.05, ProfitCNY: -87.05,
		Items: []orderProfitLine{{25, 50}, {12.35, 37.05}},
	})
	input.Currency, input.Received, input.MarketID, input.ExtraCostCNY = "USD", new(30.0), profile.ID, 4.95
	check(input, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 144, ProfitCNY: 66,
		Items: []orderProfitLine{{30, 60}, {26.35, 79.05}},
	})

	// Repeated SKU lines keep their own quantities and the submitted order.
	mixed := input
	mixed.Items = []orderProfitItem{
		{second.ID, "BLUE", 1}, {first.ID, `红色 "大号"`, 3}, {first.ID, "BLUE", 2}, {second.ID, "BLUE", 2},
	}
	check(mixed, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 201, ProfitCNY: 9,
		Items: []orderProfitLine{{26.35, 26.35}, {19, 57}, {30, 60}, {26.35, 52.7}},
	})
	mixed.Items[1].ProductID = second.ID
	if response := sendProfit(mixed, http.StatusBadRequest); !strings.Contains(response.Body.String(), "第 2 行") {
		t.Fatalf("expected the missing SKU in the middle of the order: %s", response.Body)
	}

	// Older catalogs may only have packing counts. A later namesake must not
	// add a second charge or replace the cost of the first matching SKU.
	if _, err := data.db.Exec(`UPDATE products SET logistics='{"unitsPerCarton":20}' WHERE id=?`, first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`INSERT INTO skus(product_id, position, code, name, cost, notes)
		VALUES (?, 2, 'BLUE', '旧规格', 100, '')`, first.ID); err != nil {
		t.Fatal(err)
	}
	check(input, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 138, ProfitCNY: 72,
		Items: []orderProfitLine{{27, 54}, {26.35, 79.05}},
	})

	input.Received = nil
	sendProfit(input, http.StatusBadRequest)
	input.Received, input.Currency = new(30.0), "JPY"
	if response := sendProfit(input, http.StatusBadRequest); !strings.Contains(response.Body.String(), "维护 JPY 的汇率") {
		t.Fatalf("expected a missing-rate error: %s", response.Body)
	}
	input.Currency = "USD"
	input.Items[1].Quantity = 0
	sendProfit(input, http.StatusBadRequest)
	input.Items[1].Quantity, input.Items[1].SKUCode = 1, "MISSING"
	if response := sendProfit(input, http.StatusBadRequest); !strings.Contains(response.Body.String(), "第 2 行") {
		t.Fatalf("expected the missing SKU line to be identified: %s", response.Body)
	}
}
