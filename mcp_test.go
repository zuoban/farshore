package main

import (
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func TestMCPManagement(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	rates := &exchangeRates{data: data, client: &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(
			`{"data":{"currency":"CNY","rates":{"USD":"0.125"}}}`,
		))}, nil
	})}}
	const token = "test-mcp-token"
	router, err := newRouter(data, newAccess("web-code", false), rates, token, nil)
	if err != nil {
		t.Fatal(err)
	}
	request := func(method, path, body, token, origin string, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if cookie != nil {
			req.AddCookie(cookie)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response
	}
	cookie := request("POST", "/api/session", `{"code":"web-code"}`, "", "", nil, 204).Result().Cookies()[0]
	request("POST", "/mcp", "{}", "", "", cookie, 401)
	request("POST", "/mcp", "{}", "wrong-token", "", nil, 401)
	request("POST", "/mcp", "{}", token, "https://elsewhere.example", nil, 403)
	request("GET", "/api/products", "", token, "", nil, 401)

	server := httptest.NewServer(router)
	t.Cleanup(server.Close)
	session, err := mcp.NewClient(&mcp.Implementation{Name: "test-agent", Version: "1"}, nil).Connect(ctx, &mcp.StreamableClientTransport{
		Endpoint: server.URL + "/mcp",
		HTTPClient: &http.Client{Transport: exchangeTransport(func(req *http.Request) (*http.Response, error) {
			req = req.Clone(req.Context())
			req.Header.Set("Authorization", "Bearer "+token)
			return http.DefaultTransport.RoundTrip(req)
		})},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { session.Close() })
	tools, err := session.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 14 {
		t.Fatalf("tool discovery: %+v, %v", tools, err)
	}
	call := func(name string, args any, output any) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || result.IsError {
			t.Fatalf("%s: %v, %v", name, result, err)
		}
		decodeMCPResult(t, result.StructuredContent, output)
	}
	reject := func(name string, args map[string]any, reason string) {
		t.Helper()
		result, err := session.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err != nil || !result.IsError || len(result.Content) == 0 {
			t.Fatalf("expected %s error for %v: %+v, %v", name, args, result, err)
		}
		message, ok := result.Content[0].(*mcp.TextContent)
		if !ok || !strings.Contains(message.Text, reason) {
			t.Fatalf("expected %q for %s %v, got %+v", reason, name, args, result.Content[0])
		}
	}
	var group category
	call("save_category", map[string]any{"name": "家居"}, &group)
	var item product
	call("create_product", newProduct{
		Name: "收纳盒", CategoryID: group.ID, Description: "保留描述",
		Logistics: logistics{Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20},
		SKUs:      []newSKU{{Code: "BOX-S", Name: "小号", Cost: 25}, {Code: "BOX-L", Name: "大号", Cost: 45}},
	}, &item)
	id := item.ID
	if id <= 0 || item.Category != "家居" {
		t.Fatalf("unexpected product: %+v", item)
	}
	file := upload{mediaType: "image/png", content: []byte("test image")}
	if err := data.saveProduct(ctx, &item, &file, map[int]upload{0: file}); err != nil {
		t.Fatal(err)
	}
	cover, skuImage := item.Images[0], item.SKUs[0].ImageID
	var bag product
	call("create_product", newProduct{
		Name: "ÉTÉ 旅行袋", Logistics: item.Logistics,
		SKUs: []newSKU{{Code: "MÜN-S", Name: "СИНИЙ"}, {Code: "MÜN-L", Name: "红色"}},
	}, &bag)
	for _, test := range []struct {
		query  string
		offset int
		id     int64
		next   *int
	}{
		{"", 0, id, new(1)}, {"", 1, bag.ID, nil},
		{"box-s", 0, id, nil}, {" ÉTÉ ", 0, bag.ID, nil}, {"été", 0, bag.ID, nil},
		{"mün-", 0, bag.ID, nil}, {"синий", 0, bag.ID, nil},
	} {
		var results productSearchResult
		call("search_products", map[string]any{"query": test.query, "limit": 1, "offset": test.offset}, &results)
		if len(results.Items) != 1 || results.Items[0].ID != test.id || !reflect.DeepEqual(results.NextOffset, test.next) {
			t.Fatalf("unexpected search results for %q at offset %d: %+v", test.query, test.offset, results)
		}
	}

	// A web save between the agent's read and write must survive a stale edit.
	stale := bag.Revision
	bag.SKUs[0].Cost = 25
	if err := data.saveProduct(ctx, &bag, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, change := range []struct {
		tool string
		args map[string]any
	}{
		{"update_sku", map[string]any{"skuCode": "MÜN-S", "cost": 30}},
		{"update_product", map[string]any{"name": "旅行收纳袋"}},
		{"add_sku", map[string]any{"sku": newSKU{Code: "MÜN-M", Name: "中号"}}},
	} {
		change.args["productId"] = bag.ID
		change.args["revision"] = stale
		reject(change.tool, change.args, "商品已更新")
		for _, invalid := range []int{0, -1} {
			change.args["revision"] = invalid
			reject(change.tool, change.args, "版本号")
		}
		var latest product
		call("get_product", map[string]any{"productId": bag.ID}, &latest)
		if !reflect.DeepEqual(latest, bag) {
			t.Fatalf("rejected %s changed the product: %+v", change.tool, latest)
		}
		change.args["revision"] = latest.Revision
		call(change.tool, change.args, &bag)
		if bag.Revision <= latest.Revision {
			t.Fatalf("%s did not advance revision %d", change.tool, latest.Revision)
		}
		// A replay must report the conflict even when adding the SKU again would be invalid.
		reject(change.tool, change.args, "商品已更新")
	}
	var savedBag product
	call("get_product", map[string]any{"productId": bag.ID}, &savedBag)
	if savedBag.Revision != bag.Revision || savedBag.Name != "旅行收纳袋" || len(savedBag.SKUs) != 3 ||
		savedBag.SKUs[0].Cost != 30 || savedBag.SKUs[2].Code != "MÜN-M" {
		t.Fatalf("incorrect product after retrying with fresh revisions: %+v", savedBag)
	}

	call("add_sku", map[string]any{"productId": id, "sku": newSKU{Code: "BOX-M", Name: "中号", Cost: 0}}, &item)
	call("update_sku", map[string]any{"productId": id, "skuCode": "BOX-S", "cost": 35}, &item)
	call("update_product", map[string]any{"productId": id, "categoryId": 0, "logistics": map[string]any{"unitsPerCarton": 24}}, &item)
	if item.SKUs[0].Cost != 35 || len(item.SKUs) != 3 || item.SKUs[1].Cost != 45 ||
		item.SKUs[0].ImageID != skuImage || !reflect.DeepEqual(item.Images, []int64{cover}) ||
		item.Description != "保留描述" || item.CategoryID != 0 || item.Logistics.UnitsPerCarton != 24 || item.Logistics.Weight != 0.2 {
		t.Fatalf("updates did not preserve unrelated data: %+v", item)
	}
	invalid, err := session.CallTool(ctx, &mcp.CallToolParams{Name: "update_sku", Arguments: map[string]any{
		"productId": id, "skuCode": "BOX-S", "code": "BOX-L",
	}})
	if err != nil || !invalid.IsError {
		t.Fatalf("duplicate SKU update must fail: %+v, %v", invalid, err)
	}
	call("get_product", map[string]any{"productId": id}, &item)
	if item.SKUs[0].Code != "BOX-S" {
		t.Fatalf("failed update changed SKU: %+v", item.SKUs[0])
	}
	call("update_sku", map[string]any{"productId": id, "skuCode": "BOX-S", "overrides": map[string]any{"weight": 0.3}}, &item)
	call("update_sku", map[string]any{"productId": id, "skuCode": "BOX-S", "overrides": map[string]any{"unitsPerCarton": 12}}, &item)
	if item.SKUs[0].Overrides.Weight == nil || *item.SKUs[0].Overrides.Weight != 0.3 {
		t.Fatalf("SKU weight override was lost: %+v", item.SKUs[0])
	}
	var updated product
	call("update_sku", map[string]any{"productId": id, "skuCode": "BOX-S", "clearOverrides": []string{"weight"}}, &updated)
	if overrides := updated.SKUs[0].Overrides; overrides.Weight != nil || overrides.UnitsPerCarton == nil || *overrides.UnitsPerCarton != 12 {
		t.Fatalf("incorrect SKU override reset: %+v", overrides)
	}
	call("save_category", map[string]any{"categoryId": group.ID, "name": "收纳"}, &group)
	var categories mcpItems[category]
	call("list_categories", nil, &categories)
	if len(categories.Items) != 1 || categories.Items[0] != group || group.Name != "收纳" {
		t.Fatalf("unexpected categories: %+v", categories)
	}

	var rate exchangeRate
	call("save_exchange_rate", map[string]any{"currency": "usd", "manualRate": 7}, &rate)
	call("save_exchange_rate", map[string]any{"currency": "USD", "autoSync": true}, &rate)
	if rate.ManualRate == nil || *rate.ManualRate != 7 {
		t.Fatalf("manual fallback was lost: %+v", rate)
	}
	var rateList mcpItems[exchangeRate]
	call("sync_exchange_rates", nil, &rateList)
	if len(rateList.Items) != 2 || rateList.Items[1].SyncedRate == nil || *rateList.Items[1].SyncedRate != 8 {
		t.Fatalf("unexpected synced rates: %+v", rateList)
	}
	var profile market
	call("save_market", map[string]any{"name": "US", "platform": "Shop", "currency": "USD", "freightRate": 250, "discountPercent": 10}, &profile)
	call("save_market", map[string]any{"marketId": profile.ID, "feePercent": 10, "margin": 15}, &profile)
	if profile.FeePercent != 10 || profile.DiscountPercent != 10 || profile.FreightRate == nil || *profile.FreightRate != 250 {
		t.Fatalf("unexpected market: %+v", profile)
	}
	var markets mcpItems[market]
	call("list_markets", nil, &markets)
	if len(markets.Items) != 1 || !reflect.DeepEqual(markets.Items[0], profile) {
		t.Fatalf("unexpected markets: %+v", markets)
	}
	call("save_exchange_rate", map[string]any{"currency": "USD", "clearManualRate": true}, &rate)
	call("list_exchange_rates", nil, &rateList)
	if len(rateList.Items) != 2 || !reflect.DeepEqual(rateList.Items[1], rate) || rate.ManualRate != nil {
		t.Fatalf("unexpected rates after clearing the fallback: %+v", rateList)
	}
	quoteFor := func(code string) skuQuotes {
		t.Helper()
		var mcpQuote, webQuote skuQuotes
		call("quote_sku", map[string]any{"productId": id, "skuCode": code}, &mcpQuote)
		response := request("GET", fmt.Sprintf("/api/products/%d/quotes?sku=%s", id, code), "", "", "", cookie, 200)
		if err := json.Unmarshal(response.Body.Bytes(), &webQuote); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(mcpQuote, webQuote) || len(mcpQuote.Quotes) != 1 {
			t.Fatalf("expected one matching quote for %s: MCP %+v, HTTP %+v", code, mcpQuote, webQuote)
		}
		return mcpQuote
	}
	priced := quoteFor("BOX-S")
	if priced.PurchaseCost != 35 || priced.Quotes[0].Amounts == nil || priced.Quotes[0].PackingPending {
		t.Fatalf("unexpected price for BOX-S: %+v", priced)
	}

	// The middle SKU inherits a missing legacy count. Both neighbors have their own packing.
	updated.Logistics.UnitsPerCarton = 0
	updated.SKUs[2].Overrides.UnitsPerCarton = new(24)
	if err := data.saveProduct(ctx, &updated, nil, nil); err != nil {
		t.Fatal(err)
	}
	pending := quoteFor("BOX-L")
	if pending.PurchaseCost != 45 || !pending.Quotes[0].PackingPending || pending.Quotes[0].Amounts != nil || pending.Quotes[0].RateInfo.Source != "coinbase" {
		t.Fatalf("expected the packing issue and rate details without prices: %+v", pending)
	}
	export := request("GET", fmt.Sprintf("/api/products/%d/quotes.csv", id), "", "", "", cookie, 200)
	rows, err := csv.NewReader(export.Body).ReadAll()
	if err != nil || len(rows) != 4 || len(rows[0]) < 17 {
		t.Fatalf("incomplete CSV: %v, %v", rows, err)
	}
	if rows[1][1] != "BOX-S" || rows[1][12] != priced.Quotes[0].Amounts.Display.Price ||
		rows[2][1] != "BOX-L" || strings.Join(rows[2][12:16], "") != "" || rows[2][16] != "待配置装箱数" ||
		rows[3][1] != "BOX-M" || rows[3][12] == "" || rows[3][16] != "可报价" {
		t.Fatalf("expected only BOX-L to be awaiting packing: %v", rows)
	}

	// Restore valid packing so a rename can resolve the nonadjacent duplicate codes.
	updated.Logistics.UnitsPerCarton = 20
	updated.SKUs[2].Code = "BOX-S"
	updated.SKUs[2].Cost = 28.75
	if err := data.saveProduct(ctx, &updated, nil, nil); err != nil {
		t.Fatal(err)
	}
	var legacy product
	call("get_product", map[string]any{"productId": id}, &legacy)
	if first := quoteFor("BOX-S"); first.PurchaseCost != 35 || first.UnitsPerCarton != 12 {
		t.Fatalf("expected the first match without a number: %+v", first)
	}
	byNumber := map[string]any{"productId": id, "skuCode": "BOX-S", "skuNumber": 3, "revision": legacy.Revision}
	var third skuQuotes
	call("quote_sku", byNumber, &third)
	if third.Revision != legacy.Revision || third.PurchaseCost != 28.75 || third.UnitsPerCarton != 24 ||
		len(third.Quotes) != 1 || third.Quotes[0].Amounts == nil || third.Quotes[0].Amounts.FreightCNY != 1.25 ||
		third.Quotes[0].Amounts.Display.Price != "5.56" {
		t.Fatalf("expected the third SKU's cost and packing: %+v", third)
	}
	rejectQuote := func(args map[string]any, reason string) {
		t.Helper()
		args["productId"], args["skuCode"] = id, "BOX-S"
		reject("quote_sku", args, reason)
	}
	rejectQuote(map[string]any{"skuNumber": 3}, "版本号")
	rejectQuote(map[string]any{"revision": 0}, "版本号")
	rejectQuote(map[string]any{"skuNumber": 3, "revision": -1}, "版本号")
	for _, number := range []int{0, -1, 2, 4} {
		rejectQuote(map[string]any{"skuNumber": number, "revision": legacy.Revision}, "序号")
	}
	updated.SKUs[0], updated.SKUs[2] = updated.SKUs[2], updated.SKUs[0]
	if err := data.saveProduct(ctx, &updated, nil, nil); err != nil {
		t.Fatal(err)
	}
	rejectQuote(byNumber, "商品已更新")
	rejectQuote(map[string]any{"revision": legacy.Revision}, "商品已更新")

	var reloaded product
	call("get_product", map[string]any{"productId": id}, &reloaded)
	byNumber["revision"] = reloaded.Revision
	var current skuQuotes
	call("quote_sku", byNumber, &current)
	if current.Revision != reloaded.Revision || current.PurchaseCost != 35 || current.UnitsPerCarton != 12 {
		t.Fatalf("expected the new third SKU after reloading: %+v", current)
	}

	// Renaming either match would pass product validation. Require an explicit selection.
	rejectRename := func(args map[string]any, reason string) {
		t.Helper()
		args["productId"], args["skuCode"], args["code"] = id, "BOX-S", "BOX-S2"
		reject("update_sku", args, reason)
	}
	rejectRename(map[string]any{}, "skuNumber")
	rejectRename(map[string]any{"revision": reloaded.Revision}, "skuNumber")
	rejectRename(map[string]any{"skuNumber": 3}, "版本号")
	rejectRename(map[string]any{"skuNumber": 3, "revision": legacy.Revision}, "商品已更新")
	for _, number := range []int{0, -1, 2, 4} {
		rejectRename(map[string]any{"skuNumber": number, "revision": reloaded.Revision}, "序号")
	}
	byNumber["cost"] = 36
	reject("update_sku", byNumber, "重复")
	var unchanged product
	call("get_product", map[string]any{"productId": id}, &unchanged)
	if !reflect.DeepEqual(unchanged, reloaded) {
		t.Fatalf("rejected SKU edits changed the product: %+v", unchanged)
	}

	byNumber["code"] = "BOX-S2"
	var renamed, savedRename product
	call("update_sku", byNumber, &renamed)
	call("get_product", map[string]any{"productId": id}, &savedRename)
	reloaded.SKUs[2].Code, reloaded.SKUs[2].Cost = "BOX-S2", 36
	if renamed.Revision != reloaded.Revision+1 || !reflect.DeepEqual(renamed.SKUs, reloaded.SKUs) || !reflect.DeepEqual(savedRename, renamed) {
		t.Fatalf("expected only the third SKU to change: returned %+v, saved %+v", renamed, savedRename)
	}
}

func decodeMCPResult(t *testing.T, content, output any) {
	t.Helper()
	encoded, err := json.Marshal(content)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(encoded, output); err != nil {
		t.Fatalf("decode MCP result %s: %v", encoded, err)
	}
}
