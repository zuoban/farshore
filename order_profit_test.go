package main

import (
	"bytes"
	"encoding/json"
	"fmt"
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

	// Exercise both JSON numbers and the decimal strings submitted by the form.
	type profitRequest struct {
		Currency     string            `json:"currency"`
		Received     any               `json:"received"`
		MarketID     int64             `json:"marketId"`
		ExtraCostCNY any               `json:"extraCostCny,omitempty"`
		Items        []orderProfitItem `json:"items"`
	}
	sendProfit := func(input profitRequest, status int) *httptest.ResponseRecorder {
		t.Helper()
		body, err := json.Marshal(input)
		if err != nil {
			t.Fatal(err)
		}
		return send("/api/order-profit", body, cookie, status)
	}
	check := func(input profitRequest, want orderProfitResult) {
		t.Helper()
		response := sendProfit(input, http.StatusOK)
		var actual orderProfitResult
		if err := json.Unmarshal(response.Body.Bytes(), &actual); err != nil {
			t.Fatal(err)
		}
		if actual.ReceivedCNY != want.ReceivedCNY || actual.TotalCostCNY != want.TotalCostCNY ||
			actual.ProfitCNY != want.ProfitCNY || actual.ExchangeRate != want.ExchangeRate ||
			actual.RateInfo.Source != want.RateInfo.Source || actual.Display != want.Display || !slices.Equal(actual.Items, want.Items) {
			t.Fatalf("got %+v, want %+v", actual, want)
		}
	}
	line := func(id int64, code string, quantity int) orderProfitItem {
		return orderProfitItem{ProductID: id, SKUCode: code, Quantity: quantity}
	}
	input := profitRequest{
		Currency: "CNY",
		Received: 0,
		Items:    []orderProfitItem{line(first.ID, "BLUE", 2), line(second.ID, "BLUE", 3)},
	}
	check(input, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, TotalCostCNY: 87.05, ProfitCNY: -87.05,
		Display: orderProfitDisplay{"0.00", "87.05", "-87.05"},
		Items: []orderProfitLine{
			{25, 50, orderProfitLineDisplay{"25.00000000", "50.00"}},
			{12.35, 37.05, orderProfitLineDisplay{"12.35000000", "37.05"}},
		},
	})

	// Converting either input through float64 first would add a cent to the
	// displayed receipt or cost and change the profit in opposite directions.
	precise := profitRequest{Currency: "CNY", Items: []orderProfitItem{line(first.ID, "BLUE", 1)}}
	oneBox := []orderProfitLine{{25, 25, orderProfitLineDisplay{"25.00000000", "25.00"}}}
	for _, amount := range []any{"30.00499999999999999", json.Number("30.00499999999999999")} {
		precise.Received = amount
		check(precise, orderProfitResult{
			ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, ReceivedCNY: 30.005, TotalCostCNY: 25, ProfitCNY: 5.005,
			Display: orderProfitDisplay{"30.00", "25.00", "5.00"}, Items: oneBox,
		})
	}
	for _, cost := range []any{".500499999999999999e1", json.Number("5.00499999999999999")} {
		precise.Received, precise.ExtraCostCNY = 25, cost
		check(precise, orderProfitResult{
			ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, ReceivedCNY: 25, TotalCostCNY: 30.005, ProfitCNY: -5.005,
			Display: orderProfitDisplay{"25.00", "30.00", "-5.00"}, Items: oneBox,
		})
	}
	precise.Received, precise.ExtraCostCNY = "001e12", json.Number("1e12")
	check(precise, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, ReceivedCNY: 1e12, TotalCostCNY: 1e12 + 25, ProfitCNY: -25,
		Display: orderProfitDisplay{"1000000000000.00", "1000000000025.00", "-25.00"}, Items: oneBox,
	})
	// Even the smallest exponent allowed here moves an exact tie below half a cent.
	precise.Received, precise.ExtraCostCNY = strings.Repeat("0", 506)+"25.005", json.Number("1e-999")
	check(precise, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, ReceivedCNY: 25.005, TotalCostCNY: 25, ProfitCNY: 0.005,
		Display: orderProfitDisplay{"25.01", "25.00", "0.00"}, Items: oneBox,
	})
	for _, invalid := range []any{"", "1/2", "0x10", "1_000", "NaN", true, "1e-1000", strings.Repeat("0", 513),
		json.Number("-1e-400"), "1000000000000.00001", json.Number("1000000000000.00001")} {
		precise.Received, precise.ExtraCostCNY = invalid, 0
		sendProfit(precise, http.StatusBadRequest)
		precise.Received, precise.ExtraCostCNY = 0, invalid
		sendProfit(precise, http.StatusBadRequest)
	}

	input.Currency, input.Received, input.MarketID, input.ExtraCostCNY = "USD", 30, profile.ID, 4.95
	check(input, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 144, ProfitCNY: 66,
		Display: orderProfitDisplay{"210.00", "144.00", "66.00"},
		Items: []orderProfitLine{
			{30, 60, orderProfitLineDisplay{"30.00000000", "60.00"}},
			{26.35, 79.05, orderProfitLineDisplay{"26.35000000", "79.05"}},
		},
	})

	// Repeated SKU lines keep their own quantities and the submitted order.
	mixed := input
	mixed.Items = []orderProfitItem{
		line(second.ID, "BLUE", 1), line(first.ID, `红色 "大号"`, 3), line(first.ID, "BLUE", 2), line(second.ID, "BLUE", 2),
	}
	check(mixed, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 201, ProfitCNY: 9,
		Display: orderProfitDisplay{"210.00", "201.00", "9.00"},
		Items: []orderProfitLine{
			{26.35, 26.35, orderProfitLineDisplay{"26.35000000", "26.35"}},
			{19, 57, orderProfitLineDisplay{"19.00000000", "57.00"}},
			{30, 60, orderProfitLineDisplay{"30.00000000", "60.00"}},
			{26.35, 52.7, orderProfitLineDisplay{"26.35000000", "52.70"}},
		},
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
	if _, err := data.db.Exec(`INSERT INTO skus(product_id, position, code, name, cost, notes, overrides)
		VALUES (?, 8, 'BLUE', '旧规格', 100, '', '{"carton":{"length":120,"width":40,"height":50},"unitsPerCarton":10}')`, first.ID); err != nil {
		t.Fatal(err)
	}
	check(input, orderProfitResult{
		ExchangeRate: 7, RateInfo: quoteRateInfo{Source: "manual"}, ReceivedCNY: 210, TotalCostCNY: 138, ProfitCNY: 72,
		Display: orderProfitDisplay{"210.00", "138.00", "72.00"},
		Items: []orderProfitLine{
			{27, 54, orderProfitLineDisplay{"27.00000000", "54.00"}},
			{26.35, 79.05, orderProfitLineDisplay{"26.35000000", "79.05"}},
		},
	})

	// The third SKU has the same code as the first, but its own cost and packing.
	numbered := profitRequest{Currency: "CNY", Received: 300, MarketID: profile.ID, Items: []orderProfitItem{
		line(first.ID, "BLUE", 1),
		{ProductID: first.ID, SKUCode: "BLUE", SKUNumber: 3, Revision: positiveIntInput(first.Revision), Quantity: 2},
	}}
	check(numbered, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, ReceivedCNY: 300, TotalCostCNY: 255, ProfitCNY: 45,
		Display: orderProfitDisplay{"300.00", "255.00", "45.00"},
		Items: []orderProfitLine{
			{27, 27, orderProfitLineDisplay{"27.00000000", "27.00"}},
			{114, 228, orderProfitLineDisplay{"114.00000000", "228.00"}},
		},
	})

	// Raw JSON preserves explicit zero, null and duplicate keys on the second line.
	payload := func(fields string) []byte {
		if fields != "" {
			fields = "," + fields
		}
		return fmt.Appendf(nil, `{"currency":"CNY","received":300,"items":[
			{"productId":%d,"skuCode":"BLUE","quantity":1},
			{"productId":%d,"skuCode":"BLUE","quantity":2%s}]}`, first.ID, first.ID, fields)
	}
	reject := func(fields, reason string) {
		t.Helper()
		response := send("/api/order-profit", payload(fields), cookie, http.StatusBadRequest)
		if !strings.Contains(response.Body.String(), "第 2 行") || !strings.Contains(response.Body.String(), reason) {
			t.Fatalf("expected %s on line 2 for %s: %s", reason, fields, response.Body)
		}
	}
	version := fmt.Sprintf(`"revision":%d`, first.Revision)
	for _, value := range []string{"null", "0", "-1", "1.5", `"1"`, "9223372036854775808"} {
		reject(`"skuNumber":`+value+`,`+version, "SKU 序号")
		reject(`"revision":`+value, "商品版本号")
		reject(`"skuNumber":3,"revision":`+value, "商品版本号")
	}
	reject(`"skuNumber":3`, "商品版本号")
	reject(`"skuNumber":2,`+version, "序号与编码不匹配")
	reject(`"skuNumber":4,`+version, "序号与编码不匹配")
	reject(`"skuNumber":1,"skuNumber":3,`+version, "SKU 序号")
	reject(`"skuNumber":3,"skuNumber":3,`+version, "SKU 序号")
	reject(`"skuNumber":3,"skuNumber":null,`+version, "SKU 序号")
	reject(`"revision":null,`+version, "商品版本号")
	reject(version+`,`+version, "商品版本号")
	reject(`"skuNumber":3,"revision":99,`+version, "商品版本号")
	for _, query := range []string{"?skuNumber=3", "?revision=1"} {
		send("/api/order-profit"+query, payload(""), cookie, http.StatusBadRequest)
		send("/api/order-profit"+query, payload(`"skuNumber":3,`+version), cookie, http.StatusBadRequest)
	}
	// A revision without a number still guards a code-only lookup.
	response := send("/api/order-profit", payload(version), cookie, http.StatusOK)
	var byCode orderProfitResult
	if err := json.Unmarshal(response.Body.Bytes(), &byCode); err != nil || byCode.TotalCostCNY != 75 {
		t.Fatalf("expected both lines to use the first BLUE cost: %s, %v", response.Body, err)
	}

	// The code still matches after the two BLUE variants trade places.
	first.SKUs = append(first.SKUs, first.SKUs[0])
	first.SKUs[0] = sku{Code: "BLUE", Name: "旧规格", Cost: 100}
	if err := data.saveProduct(t.Context(), &first, nil, nil); err != nil {
		t.Fatal(err)
	}
	if response := sendProfit(numbered, http.StatusConflict); !strings.Contains(response.Body.String(), "第 2 行") {
		t.Fatalf("expected a stale SKU selection on line 2: %s", response.Body)
	}
	if response := send("/api/order-profit", payload(version), cookie, http.StatusConflict); !strings.Contains(response.Body.String(), "第 2 行") {
		t.Fatalf("expected a stale code-only selection on line 2: %s", response.Body)
	}

	input.Received = nil
	sendProfit(input, http.StatusBadRequest)
	input.Received, input.Currency = 30, "JPY"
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

	// Rounding each line first would double the cost. The converted receipt loses half a cent in float64.
	item := product{Name: "封口贴", Logistics: defaults, SKUs: []sku{{Code: "S", Name: "小号", Cost: 0.005}}}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := data.saveExchangeRate(t.Context(), &exchangeRate{Currency: "XTS", ManualRate: new(1_000_000.5)}); err != nil {
		t.Fatal(err)
	}
	check(profitRequest{
		Currency: "XTS", Received: 100_000_000.01, Items: []orderProfitItem{line(item.ID, "S", 1), line(item.ID, "S", 1)},
	}, orderProfitResult{
		ExchangeRate: 1_000_000.5, RateInfo: quoteRateInfo{Source: "manual"},
		ReceivedCNY: 100_000_050_010_000, TotalCostCNY: 0.01, ProfitCNY: 100_000_050_010_000,
		Display: orderProfitDisplay{"100000050010000.01", "0.01", "100000050010000.00"},
		Items: []orderProfitLine{
			{0.005, 0.005, orderProfitLineDisplay{"0.00500000", "0.01"}},
			{0.005, 0.005, orderProfitLineDisplay{"0.00500000", "0.01"}},
		},
	})

	large := market{Name: "中国", Platform: "商城", Currency: "CNY", FreightRate: new(0.0), FixedFee: 1e16}
	if err := data.saveMarket(t.Context(), &large); err != nil {
		t.Fatal(err)
	}
	check(profitRequest{
		Currency: "CNY", Received: 0, MarketID: large.ID, Items: []orderProfitItem{line(item.ID, "S", 3)},
	}, orderProfitResult{
		ExchangeRate: 1, RateInfo: quoteRateInfo{Source: "fixed"}, TotalCostCNY: 3e16, ProfitCNY: -3e16,
		Display: orderProfitDisplay{"0.00", "30000000000000000.02", "-30000000000000000.02"},
		Items: []orderProfitLine{
			{1e16, 3e16, orderProfitLineDisplay{"10000000000000000.00500000", "30000000000000000.02"}},
		},
	})
}
