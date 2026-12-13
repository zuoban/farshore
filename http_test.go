package main

import (
	"bytes"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"testing/fstest"
	"time"
)

type exchangeTransport func(*http.Request) (*http.Response, error)

func (transport exchangeTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	return transport(request)
}

func TestWebAssetReload(t *testing.T) {
	files := fstest.MapFS{
		"index.html":  {Data: []byte("<html><head></head><body>Before</body></html>")},
		webStylesheet: {Data: []byte("body { color: red; }")},
		webBundle:     {Data: []byte("window.ready = true;")},
	}
	data, err := openStore(filepath.Join(t.TempDir(), "web.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()

	gate := newAccess("", false)
	rates := &exchangeRates{data: data}
	standard, err := newRouter(data, gate, rates, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	dev, err := newRouter(data, gate, rates, "", files)
	if err != nil {
		t.Fatal(err)
	}
	get := func(handler http.Handler, path string, status int) *httptest.ResponseRecorder {
		t.Helper()
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path, nil))
		if response.Code != status {
			t.Fatalf("%s: got status %d, want %d", path, response.Code, status)
		}
		return response
	}
	version := func() webVersion {
		t.Helper()
		response := get(dev, "/_dev/version", http.StatusOK)
		var current webVersion
		if err := json.Unmarshal(response.Body.Bytes(), &current); err != nil {
			t.Fatal(err)
		}
		return current
	}
	get(standard, "/_dev/version", http.StatusNotFound)
	get(standard, "/_dev/reload.js", http.StatusNotFound)
	if page := get(standard, "/", http.StatusOK); strings.Contains(page.Body.String(), "/_dev/") {
		t.Fatal("embedded page includes a development route")
	}
	get(dev, "/_dev/reload.js", http.StatusOK)
	initial := version()
	page := get(dev, "/", http.StatusOK)
	if !strings.Contains(page.Body.String(), "/_dev/reload.js") ||
		!strings.Contains(page.Body.String(), `data-page="`+initial.Page+`"`) ||
		!strings.Contains(page.Body.String(), `data-css="`+initial.CSS+`"`) {
		t.Fatal("development page is missing its initial reload versions")
	}
	files[webStylesheet].Data = []byte("body { color: tan; }")
	styled := version()
	if styled.Page != initial.Page || styled.CSS == initial.CSS {
		t.Fatal("CSS edits should only change the stylesheet version")
	}
	if style := get(dev, "/app.css", http.StatusOK); !bytes.Equal(style.Body.Bytes(), files[webStylesheet].Data) ||
		style.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("development stylesheet should serve current file contents without caching")
	}
	files[webBundle].Data = []byte("window.ready = false;")
	scripted := version()
	if scripted.Page == styled.Page || scripted.CSS != styled.CSS {
		t.Fatal("JavaScript edits should only change the page version")
	}
	if script := get(dev, "/app.js", http.StatusOK); !bytes.Equal(script.Body.Bytes(), files[webBundle].Data) {
		t.Fatal("development script should serve current file contents")
	}
	files["index.html"].Data = []byte("<html><head></head><body>After</body></html>")
	if version().Page == scripted.Page || !strings.Contains(get(dev, "/", http.StatusOK).Body.String(), "After") {
		t.Fatal("HTML edits should update the page version and served document")
	}
}

func TestWorkspaceSwitch(t *testing.T) {
	dir := t.TempDir()
	open := func(name string) *store {
		t.Helper()
		data, err := openStore(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { data.db.Close() })
		return data
	}
	first := open("first.sqlite")
	if err := first.db.Close(); err != nil {
		t.Fatal(err)
	}
	if reopened := open("first.sqlite"); first.workspaceID == "" || first.workspaceID != reopened.workspaceID {
		t.Fatal("reopening the database lost the workspace identity")
	}
	second := open("second.sqlite")
	router, err := newRouter(second, newAccess("", false), &exchangeRates{data: second}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, body string, status int) string {
		t.Helper()
		req := httptest.NewRequest(method, "/api/"+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response.Body.String()
	}
	stale := "?workspace=" + first.workspaceID
	send("POST", "categories"+stale, `{"name":"旧页面"}`, http.StatusPreconditionFailed)
	send("GET", "images/1"+stale, "", http.StatusPreconditionFailed)
	for _, query := range []string{
		"?workspace=" + second.workspaceID + "&workspace=" + first.workspaceID,
		stale + "&workspace=" + second.workspaceID,
		"?workspace=" + second.workspaceID + "&%77orkspace=" + second.workspaceID,
		"?workspace=%ZZ",
		"?workspace=" + second.workspaceID + ";workspace=" + first.workspaceID,
	} {
		send("POST", "categories"+query, `{"name":"重复标识"}`, http.StatusBadRequest)
	}
	if got := send("GET", "categories?workspace="+second.workspaceID, "", http.StatusOK); got != "[]" {
		t.Fatalf("a stale page modified the new database: %s", got)
	}
}

func TestShippingMarkWriteRevision(t *testing.T) {
	_, send := purchaseTestAPI(t)
	const path = "/api/shipping-marks"
	body := map[string]any{"name": "海运", "text": "MANILA"}
	created := send("POST", path, body, http.StatusCreated)
	var original shippingMark
	if err := json.Unmarshal(created.Body.Bytes(), &original); err != nil || original.Revision < 1 {
		t.Fatalf("expected a versioned mark: %s", created.Body)
	}
	markPath := path + "/" + strconv.FormatInt(original.ID, 10)
	if duplicate := send("POST", path, body, http.StatusConflict); strings.Contains(duplicate.Body.String(), `"field":"revision"`) {
		t.Fatalf("duplicate name reported as a stale edit: %s", duplicate.Body)
	}
	body["revision"] = nil
	send("POST", path, body, http.StatusBadRequest)
	body["revision"] = original.Revision
	send("POST", path, body, http.StatusBadRequest)
	body["text"] = "  CEBU\nPH  "
	updated := send("PUT", markPath, body, http.StatusOK)
	var latest shippingMark
	if err := json.Unmarshal(updated.Body.Bytes(), &latest); err != nil || latest.Revision <= original.Revision || latest.Text != body["text"] {
		t.Fatalf("expected updated mark and revision: %s", updated.Body)
	}
	body["text"] = "旧窗口"
	stale := strconv.FormatInt(original.Revision, 10)
	for _, conflict := range []*httptest.ResponseRecorder{
		send("PUT", markPath, body, http.StatusConflict),
		send("DELETE", markPath+"?revision="+stale, nil, http.StatusConflict),
	} {
		if !strings.Contains(conflict.Body.String(), `"field":"revision"`) {
			t.Fatalf("expected a revision conflict: %s", conflict.Body)
		}
	}
	delete(body, "revision")
	send("PUT", markPath+"?revision="+stale, body, http.StatusBadRequest)
	for _, invalid := range []any{nil, 0, -1, 1.5, "2", json.Number("9223372036854775808")} {
		body["revision"] = invalid
		send("PUT", markPath, body, http.StatusBadRequest)
	}
	version := strconv.FormatInt(latest.Revision, 10)
	// A later value must never replace a stale or malformed edit guard.
	for _, fields := range []string{
		`"revision":` + stale + `,"revision":` + version,
		`"revision":` + version + `,"revision":` + stale,
		`"revision":` + version + `,"revision":` + version,
		`"revision":null,"revision":` + version,
		`"revision":` + stale + `,"Revision":` + version,
	} {
		payload := json.RawMessage(`{"name":"旧名称","text":"旧窗口",` + fields + `}`)
		send("PUT", markPath, payload, http.StatusBadRequest)
	}
	staleBody := map[string]int64{"revision": original.Revision}
	send("DELETE", markPath, staleBody, http.StatusBadRequest)
	send("DELETE", markPath+"?revision="+version, staleBody, http.StatusBadRequest)
	for _, invalid := range []string{"", "0", "-1", "1.5", "9223372036854775808", version + "&revision=" + version} {
		send("DELETE", markPath+"?revision="+invalid, nil, http.StatusBadRequest)
	}
	var marks []shippingMark
	if err := json.Unmarshal(send("GET", path, nil, http.StatusOK).Body.Bytes(), &marks); err != nil || len(marks) != 1 || marks[0] != latest {
		t.Fatalf("rejected writes changed the latest mark: %+v, %v", marks, err)
	}
	send("DELETE", markPath+"?revision="+version, nil, http.StatusNoContent)
	body["revision"] = latest.Revision
	send("PUT", markPath, body, http.StatusConflict)
	send("DELETE", markPath+"?revision="+version, nil, http.StatusConflict)
	send("DELETE", markPath, nil, http.StatusNotFound)
}

func TestMarketFixedFeeUpdates(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	if _, err := data.db.Exec(`
		INSERT INTO exchange_rates(currency, auto_sync) VALUES ('USD', 1);
		INSERT INTO markets(id, name, platform, currency, freight_rate, fee_percent, fixed_fee, fixed_fee_pending, margin, decimals) VALUES
			(1, '美国', 'A', 'USD', 0, 0, 1.25, 1, 0, 2),
			(2, '美国', 'B', 'USD', 0, 0, 2.50, 1, 0, 2);
	`); err != nil {
		t.Fatal(err)
	}
	router, err := newRouter(data, newAccess("", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	send := func(method, path, body string, status int) []byte {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != status {
			t.Fatalf("%s %s: got %d, want %d: %s", method, path, response.Code, status, response.Body)
		}
		return response.Body.Bytes()
	}

	readMarketA := func() string {
		t.Helper()
		var profiles []json.RawMessage
		if err := json.Unmarshal(send("GET", "/api/markets", "", 200), &profiles); err != nil || len(profiles) != 2 {
			t.Fatalf("unexpected markets: %s, %v", profiles, err)
		}
		return string(profiles[0])
	}

	// A round trip through GET must not replace the original USD fee with zero CNY.
	pending := readMarketA()
	send("PUT", "/api/markets/1", pending, 400)
	send("POST", "/api/markets", pending, 400)
	send("PUT", "/api/markets/1", `{"name":"美国","platform":"A","currency":"CNY","freightRate":0}`, 400)
	send("PUT", "/api/markets/2", `{"name":"美国","platform":"B","currency":"USD","freightRate":0,"fixedFee":0,"decimals":2}`, 200)
	send("PUT", "/api/exchange-rates/USD", `{"manualRate":7}`, 200)

	// Neither an incomplete update nor a stale copy may erase the converted fee.
	for _, field := range []string{"", `,"fixedFee":null`} {
		send("PUT", "/api/markets/1", `{"name":"不应保存","platform":"A","currency":"USD","freightRate":0`+field+`}`, 400)
	}
	send("PUT", "/api/markets/1", pending, 400)
	send("PUT", "/api/markets/1", readMarketA(), 200)
	send("POST", "/api/markets", `{"name":"美国","platform":"C","currency":"USD","freightRate":0}`, 201)
	var saved []market
	if err := json.Unmarshal(send("GET", "/api/markets", "", 200), &saved); err != nil || len(saved) != 3 ||
		saved[0].Name != "美国" || saved[0].FixedFeePending || saved[0].FixedFee != 8.75 ||
		saved[1].FixedFeePending || saved[1].FixedFee != 0 || saved[2].FixedFee != 0 {
		t.Fatalf("expected the converted fee, explicit zero and default zero: %+v, %v", saved, err)
	}
}

func TestProductQuotesLegacyDuplicateCodes(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	router, err := newRouter(data, newAccess("", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	item := product{Name: "收纳盒", Logistics: logistics{Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20}, SKUs: []sku{
		{Code: "A+1", Name: "白色", Cost: 25},
		{Code: "B", Name: "灰色", Cost: 30},
		{Code: "A+1", Name: "蓝色", Cost: 40, Overrides: logisticsOverrides{UnitsPerCarton: new(10)}},
	}}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	profile := market{Name: "国内", Platform: "商城", Currency: "CNY", FreightRate: new(500.0), Decimals: 2}
	if err := data.saveMarket(t.Context(), &profile); err != nil {
		t.Fatal(err)
	}
	productID := strconv.FormatInt(item.ID, 10)
	productPath := "/api/products/" + productID
	path := productPath + "/quotes?sku=A%2B1"
	get := func(query string, status int) skuQuotes {
		t.Helper()
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, path+query, nil))
		if response.Code != status {
			t.Fatalf("%s: got %d, want %d: %s", query, response.Code, status, response.Body)
		}
		var result skuQuotes
		if status == http.StatusOK {
			if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || len(result.Quotes) != 1 || result.Quotes[0].Amounts == nil {
				t.Fatalf("expected one quote: %s, %v", response.Body, err)
			}
		}
		return result
	}
	revision := "&revision=" + strconv.FormatInt(item.Revision, 10)
	if first := get("", 200); first.PurchaseCost != 25 || first.Quotes[0].Amounts.Display.Price != "28.00" {
		t.Fatalf("code-only quote lost the first SKU: %+v", first)
	}
	third := get("&skuNumber=3"+revision, 200)
	if third.PurchaseCost != 40 || third.UnitsPerCarton != 10 || third.Quotes[0].Amounts.Display.Price != "46.00" {
		t.Fatalf("expected the selected SKU's cost and packing: %+v", third)
	}
	get("&skuNumber=2"+revision, 404)
	get("&skuNumber=4"+revision, 404)
	get("&skuNumber=0"+revision, 400)
	get("&skuNumber=bad"+revision, 400)
	get("&skuNumber=3", 428)
	get("&skuNumber=3&revision=0", 428)
	for _, query := range []string{
		"&sku=B", "&sku=A%2B1",
		"&skuNumber=1&skuNumber=3" + revision,
		"&skuNumber=3&skuNumber=" + revision,
		revision + revision,
		"&skuNumber=3" + revision + "&revision=999",
		"&skuNumber=%ZZ" + revision,
		"&revision=%",
	} {
		get(query, http.StatusBadRequest)
	}
	item.SKUs[0], item.SKUs[2] = item.SKUs[2], item.SKUs[0]
	item.SKUs[1].Overrides.UnitsPerCarton = new(0)
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	get("&skuNumber=3"+revision, 409)
	currentRevision := strconv.FormatInt(item.Revision, 10)
	if current := get("&skuNumber=3&revision="+currentRevision, 200); current.PurchaseCost != 25 {
		t.Fatalf("expected the new order after reloading: %+v", current)
	}

	// The same code appears on both sides of an unpriced SKU after reordering.
	exported := httptest.NewRecorder()
	router.ServeHTTP(exported, httptest.NewRequest(http.MethodGet, productPath+"/quotes.csv", nil))
	rows, err := csv.NewReader(exported.Body).ReadAll()
	if err != nil || len(rows) != 4 || len(rows[0]) < 20 || strings.Join(rows[0][17:20], ",") != "商品编号,SKU 序号,商品版本号" {
		t.Fatalf("missing SKU identification columns: %v, %v", rows, err)
	}
	if len(rows[0]) < 23 || strings.Join(rows[0][20:23], ",") != "单件海运费（CNY）,单件成本（CNY）,平台费用（CNY）" {
		t.Fatalf("missing quote cost columns: %v", rows[0])
	}
	for i, row := range rows[1:] {
		if row[17] != productID || row[18] != strconv.Itoa(i+1) || row[19] != currentRevision {
			t.Fatalf("wrong product or SKU for row %d: %v", i+1, row)
		}
		if i == 1 {
			if row[1] != "B" || row[12] != "" || row[16] != "待配置装箱数" || strings.Join(row[20:23], "") != "" {
				t.Fatalf("missing unpriced SKU: %v", row)
			}
			continue
		}
		matched := get("&skuNumber="+row[18]+"&revision="+row[19], http.StatusOK)
		display := matched.Quotes[0].Amounts.Display
		if row[1] != "A+1" || row[12] != display.Price || row[20] != display.FreightCNY ||
			row[21] != display.TotalCNY || row[22] != display.PlatformFeeCNY {
			t.Fatalf("CSV row does not match the selected duplicate: %v, %+v", row, matched)
		}
	}
}

func TestQuoteExportVariantPrices(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	router, err := newRouter(data, newAccess("", false), &exchangeRates{data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	item := product{Name: "收纳盒", Logistics: logistics{Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20}, SKUs: []sku{
		{Code: "A", Name: "白色", Cost: 25},
		{Code: "B", Name: "蓝色", Cost: 25, Overrides: logisticsOverrides{UnitsPerCarton: new(20)}},
		{Code: "C", Name: "红色", Cost: 27},
		{Code: "D", Name: "中号", Cost: 27, Overrides: logisticsOverrides{UnitsPerCarton: new(10)}},
		{Code: "E", Name: "大号", Cost: 27, Overrides: logisticsOverrides{UnitsPerCarton: new(10), Carton: &dimensions{120, 40, 50}}},
		{Code: "F", Name: "待确认", Cost: 27, Overrides: logisticsOverrides{UnitsPerCarton: new(0)}},
		{Code: "G", Name: "绿色", Cost: 27},
	}}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	profile := market{Name: "国内", Platform: "商城", Currency: "CNY", FreightRate: new(500.0), Decimals: 2}
	if err := data.saveMarket(t.Context(), &profile); err != nil {
		t.Fatal(err)
	}
	exported := httptest.NewRecorder()
	path := "/api/products/" + strconv.FormatInt(item.ID, 10) + "/quotes.csv"
	router.ServeHTTP(exported, httptest.NewRequest(http.MethodGet, path, nil))
	rows, err := csv.NewReader(exported.Body).ReadAll()
	if err != nil || len(rows) != len(item.SKUs)+1 || len(rows[0]) < 23 {
		t.Fatalf("incomplete variant export: %v, %v", rows, err)
	}
	for i, price := range []string{"28.00", "28.00", "30.00", "33.00", "39.00", "", "30.00"} {
		row, entry := rows[i+1], item.SKUs[i]
		if row[1] != entry.Code || row[2] != entry.Name || row[18] != strconv.Itoa(i+1) || row[12] != price || row[21] != price {
			t.Fatalf("expected SKU %s at %q, got %v", entry.Code, price, row)
		}
	}
}

func TestCatalogAccessAndPersistence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	data, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	providerCalls := 0
	providerStatus := http.StatusOK
	client := &http.Client{Transport: exchangeTransport(func(request *http.Request) (*http.Response, error) {
		providerCalls++
		if request.Method != http.MethodGet || request.URL.String() != publicExchangeURL {
			t.Fatalf("unexpected provider request: %s %s", request.Method, request.URL)
		}
		return &http.Response{StatusCode: providerStatus, Body: io.NopCloser(strings.NewReader(
			`{"data":{"currency":"CNY","rates":{"USD":"0.125","JPY":"20","AAA":"NaN"}}}`,
		))}, nil
	})}
	rates := &exchangeRates{client: client, data: data}
	router, err := newRouter(data, newAccess("test-code", false), rates, "", nil)
	if err != nil {
		t.Fatal(err)
	}

	send := func(method, path, mediaType string, input io.Reader, cookie *http.Cookie, status int) *httptest.ResponseRecorder {
		t.Helper()
		request := httptest.NewRequest(method, path, input)
		request.Header.Set("Content-Type", mediaType)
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

	send("GET", "/", "", nil, nil, 200)
	send("GET", "/api/products", "", nil, nil, 401)
	send("POST", "/api/products/1/copy", "", nil, nil, 401)
	send("POST", "/api/products/export", "application/json", strings.NewReader(`{"ids":[1]}`), nil, 401)
	send("POST", "/api/products/import", "", nil, nil, 401)
	send("GET", "/api/categories", "", nil, nil, 401)
	send("POST", "/api/categories", "application/json", strings.NewReader(`{"name":"家居"}`), nil, 401)
	send("GET", "/api/exchange-rates", "", nil, nil, 401)
	send("PUT", "/api/exchange-rates/USD", "application/json", strings.NewReader(`{"manualRate":7}`), nil, 401)
	send("POST", "/api/exchange-rates/sync", "", nil, nil, 401)
	if guest := send("GET", "/api/session", "", nil, nil, 200); strings.Contains(guest.Body.String(), "workspaceId") {
		t.Fatal("workspace identity exposed before login")
	}
	send("GET", "/api/categories?workspace=other", "", nil, nil, 401)
	send("GET", "/api/categories?workspace=%ZZ", "", nil, nil, 401)
	send("GET", "/api/products/1/quotes.csv?revision=1&revision=2", "", nil, nil, http.StatusUnauthorized)
	session := send("POST", "/api/session", "application/json", strings.NewReader(`{"code":"test-code"}`), nil, 204)
	cookie := session.Result().Cookies()[0]
	if !cookie.HttpOnly || cookie.SameSite != http.SameSiteStrictMode {
		t.Fatalf("unexpected cookie flags: %+v", cookie)
	}

	var status struct{ WorkspaceID string }
	sessionStatus := send("GET", "/api/session", "", nil, cookie, 200)
	if err := json.Unmarshal(sessionStatus.Body.Bytes(), &status); err != nil || status.WorkspaceID != data.workspaceID {
		t.Fatalf("missing workspace identity after login: %s", sessionStatus.Body)
	}
	send("GET", "/api/categories?workspace="+status.WorkspaceID, "", nil, cookie, 200)

	webp, err := hex.DecodeString(losslessWebPHex)
	if err != nil {
		t.Fatal(err)
	}
	submitProducts := func(method, path string, fields url.Values, status int, imageFields ...string) *httptest.ResponseRecorder {
		t.Helper()
		var buffer bytes.Buffer
		form := multipart.NewWriter(&buffer)
		for name, values := range fields {
			for _, value := range values {
				if err := form.WriteField(name, value); err != nil {
					t.Fatal(err)
				}
			}
		}
		for _, field := range imageFields {
			if strings.HasPrefix(field, "sku-image-") {
				picture, err := form.CreateFormFile(field, "picture.webp")
				if err != nil {
					t.Fatal(err)
				}
				if _, err := picture.Write(webp); err != nil {
					t.Fatal(err)
				}
				continue
			}
			picture, err := form.CreateFormFile(field, "picture.png")
			if err != nil {
				t.Fatal(err)
			}
			if err := png.Encode(picture, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
				t.Fatal(err)
			}
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		return send(method, path, form.FormDataContentType(), &buffer, cookie, status)
	}
	save := func(method, path string, item any, status int, imageFields ...string) *httptest.ResponseRecorder {
		t.Helper()
		payload, err := json.Marshal(item)
		if err != nil {
			t.Fatal(err)
		}
		return submitProducts(method, path, url.Values{"product": {string(payload)}}, status, imageFields...)
	}

	categoryResponse := send("POST", "/api/categories", "application/json", strings.NewReader(`{"name":" 家居 "}`), cookie, 201)
	var group category
	if err := json.Unmarshal(categoryResponse.Body.Bytes(), &group); err != nil || group.ID == 0 || group.Name != "家居" {
		t.Fatalf("expected a unique, trimmed category: %s, %v", categoryResponse.Body, err)
	}
	categoryPath := "/api/categories/" + strconv.FormatInt(group.ID, 10)
	send("POST", "/api/categories", "application/json", strings.NewReader(`{"name":"家居"}`), cookie, 409)
	send("POST", "/api/categories", "application/json", strings.NewReader(`{"name":" "}`), cookie, 400)

	item := product{
		Name:       "收纳盒",
		CategoryID: group.ID,
		Logistics: logistics{
			Weight: 0.2, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20,
		},
		SKUs: []sku{
			{Code: "BOX+1", Name: "白色", Cost: 25, Notes: "样品已确认"},
			{Code: "BOX-2", Name: "蓝色", Cost: 25, Overrides: logisticsOverrides{Carton: &dimensions{120, 40, 50}}},
		},
	}
	secondSKU := map[string]any{"code": "BOX-2", "name": "蓝色"}
	partial := struct {
		product
		SKUs []any `json:"skus"`
	}{item, []any{item.SKUs[0], secondSKU}}
	save("POST", "/api/products", partial, 400)
	unknownCategory := item
	unknownCategory.CategoryID = group.ID + 1
	save("POST", "/api/products", unknownCategory, 400)
	save("POST", "/api/products", item, 400, "images", "images")
	submitProducts("POST", "/api/products", nil, 400)
	// Supply raw revision fields so repeated keys survive JSON encoding.
	draft, err := json.Marshal(map[string]any{"name": "旧表单", "logistics": item.Logistics, "skus": item.SKUs})
	if err != nil {
		t.Fatal(err)
	}
	revisionForm := func(fields string) url.Values {
		return url.Values{"product": {"{" + fields + string(draft[1:])}}
	}
	for _, fields := range []string{`"revision":null,`, `"revision":1,`, `"revision":0,"revision":0,`} {
		submitProducts("POST", "/api/products", revisionForm(fields), http.StatusBadRequest)
	}
	legacyResponse := submitProducts("POST", "/api/products", revisionForm(""), http.StatusCreated)
	var legacy product
	if err := json.Unmarshal(legacyResponse.Body.Bytes(), &legacy); err != nil || legacy.Revision < 1 {
		t.Fatalf("expected a new product without a supplied revision: %s", legacyResponse.Body)
	}
	legacyPath := "/api/products/" + strconv.FormatInt(legacy.ID, 10)
	send("DELETE", legacyPath+"?revision="+strconv.FormatInt(legacy.Revision, 10), "", nil, cookie, http.StatusNoContent)

	saved := save("POST", "/api/products?workspace="+status.WorkspaceID, item, 201, "images", "sku-image-0")
	if err := json.Unmarshal(saved.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	productPath := "/api/products/" + strconv.FormatInt(item.ID, 10)
	if item.CategoryID != group.ID || item.Category != group.Name {
		t.Fatalf("expected the selected category on the saved product: %s", saved.Body)
	}
	payload := saved.Body.String()
	query := "?product=" + url.QueryEscape(payload)
	submitProducts("PUT", productPath+query, nil, 400)
	edited := item
	edited.Name = "不应保存"
	save("PUT", productPath+query, edited, 400)
	submitProducts("PUT", productPath, url.Values{"product": {payload, payload}}, 400)
	if res := submitProducts("PUT", productPath, url.Values{"product": {payload}}, 400, "product"); !strings.Contains(res.Body.String(), "product") {
		t.Fatalf("expected the mixed text and file field to be identified: %s", res.Body)
	}
	partial.product = item
	partial.SKUs[0] = item.SKUs[0]
	for _, cost := range []any{nil, -1, 100000001} {
		secondSKU["cost"] = cost
		save("PUT", productPath, partial, 400)
	}
	delete(secondSKU, "cost")
	rejected := save("PUT", productPath, partial, 400)
	if !strings.Contains(rejected.Body.String(), "第 2 个 SKU 的单件采购成本") {
		t.Fatalf("expected the missing cost to identify the SKU: %s", rejected.Body)
	}
	unchanged := send("GET", productPath, "", nil, cookie, 200)
	var afterRejection product
	if err := json.Unmarshal(unchanged.Body.Bytes(), &afterRejection); err != nil || !reflect.DeepEqual(afterRejection, item) {
		t.Fatalf("rejected form changed the product: %s, %v", unchanged.Body, err)
	}
	send("DELETE", categoryPath, "", nil, cookie, 409)
	send("PUT", categoryPath, "application/json", strings.NewReader(`{"name":"居家用品"}`), cookie, 200)

	if len(item.Images) != 1 || item.SKUs[0].ImageID == 0 || item.Images[0] == item.SKUs[0].ImageID {
		t.Fatalf("unexpected cover and SKU image: %v, %d", item.Images, item.SKUs[0].ImageID)
	}
	imagePath := "/api/images/" + strconv.FormatInt(item.Images[0], 10)
	originalSKUImagePath := "/api/images/" + strconv.FormatInt(item.SKUs[0].ImageID, 10)
	send("GET", imagePath, "", nil, nil, 401)
	picture := send("GET", imagePath, "", nil, cookie, 200)
	if picture.Header().Get("Content-Type") != "image/png" {
		t.Fatalf("unexpected media type: %s", picture.Header().Get("Content-Type"))
	}
	picture = send("GET", originalSKUImagePath, "", nil, cookie, 200)
	if picture.Header().Get("Content-Type") != "image/webp" || !bytes.Equal(picture.Body.Bytes(), webp) {
		t.Fatalf("expected the original WebP with image/webp, got %s", picture.Header().Get("Content-Type"))
	}

	item.Name = "收纳盒（更新）"
	stale := item
	saved = save("PUT", productPath, item, 200)
	if err := json.Unmarshal(saved.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	stale.Description = "旧表单的描述"
	save("PUT", productPath, stale, http.StatusConflict)
	currentRevision := strconv.FormatInt(item.Revision, 10)
	oldRevision := strconv.FormatInt(stale.Revision, 10)
	for _, fields := range []string{"", `"revision":0,`} {
		submitProducts("PUT", productPath, revisionForm(fields), http.StatusPreconditionRequired)
	}
	currentField := `"revision":` + currentRevision + `,`
	oldField := `"revision":` + oldRevision + `,`
	for _, fields := range []string{
		oldField + currentField, currentField + oldField, currentField + currentField,
		`"revision":0,` + currentField, `"revision":null,` + currentField, currentField + `"revision":null,`,
		oldField + `"Revision":` + currentRevision + `,`,
		`"revision":null,`, `"revision":-1,`, `"revision":1.5,`, `"revision":"2",`, `"revision":9223372036854775808,`,
	} {
		submitProducts("PUT", productPath, revisionForm(fields), http.StatusBadRequest)
	}
	submitProducts("PUT", productPath+"?revision="+oldRevision, revisionForm(currentField), http.StatusBadRequest)
	mixed := revisionForm(currentField)
	mixed.Set("revision", oldRevision)
	submitProducts("PUT", productPath, mixed, http.StatusBadRequest)
	submitProducts("PUT", productPath, revisionForm(currentField), http.StatusBadRequest, "revision")
	send("DELETE", productPath+"?revision="+oldRevision, "", nil, cookie, http.StatusConflict)
	send("DELETE", productPath, "", nil, cookie, http.StatusPreconditionRequired)
	for _, query := range []string{
		currentRevision + "&revision=" + oldRevision,
		oldRevision + "&revision=" + currentRevision,
		currentRevision + "&revision=" + currentRevision,
		currentRevision + "&%72evision=" + oldRevision,
		currentRevision + "&revision=",
		currentRevision + "&revision=%ZZ",
	} {
		send("DELETE", productPath+"?revision="+query, "", nil, cookie, http.StatusBadRequest)
	}
	detail := send("GET", productPath, "", nil, cookie, 200)
	var latest product
	if err := json.Unmarshal(detail.Body.Bytes(), &latest); err != nil || latest.Revision != stale.Revision+1 || !reflect.DeepEqual(latest, item) {
		t.Fatalf("expected the current version after rejecting stale writes: %s, %v", detail.Body, err)
	}
	newCost := 26.0
	lookup := skuLookup{productLookup: productLookup{ProductID: item.ID}, SKUCode: item.SKUs[0].Code}
	changedViaMCP, err := data.updateMCPSKU(t.Context(), skuChanges{skuLookup: lookup, Cost: &newCost})
	if err != nil {
		t.Fatal(err)
	}
	save("PUT", productPath, item, http.StatusConflict)
	current := send("GET", productPath, "", nil, cookie, 200)
	if err := json.Unmarshal(current.Body.Bytes(), &item); err != nil || item.SKUs[0].Cost != newCost || item.Revision != changedViaMCP.Revision {
		t.Fatalf("expected the MCP cost to survive a stale web save: %s, %v", current.Body, err)
	}
	item.SKUs[0].Cost = 25
	saved = save("PUT", productPath, item, 200)
	if err := json.Unmarshal(saved.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	send("GET", "/api/products?summary=0&%73ummary=1", "", nil, cookie, http.StatusBadRequest)
	summary := send("GET", "/api/products?summary=1", "", nil, cookie, 200)
	var summaries []productListItem
	if err := json.Unmarshal(summary.Body.Bytes(), &summaries); err != nil || len(summaries) != 1 ||
		summaries[0].Revision != item.Revision || summaries[0].CoverID != item.Images[0] ||
		len(summaries[0].SKUs) != 2 || summaries[0].SKUs[1].Code != item.SKUs[1].Code ||
		summaries[0].SKUs[0].Cost != item.SKUs[0].Cost || summaries[0].SKUs[1].Cost != item.SKUs[1].Cost || strings.Contains(summary.Body.String(), `"logistics"`) {
		t.Fatalf("expected a lightweight product summary: %s, %v", summary.Body, err)
	}
	send("POST", "/api/products/9999/copy", "", nil, cookie, 404)
	copied := send("POST", productPath+"/copy", "", nil, cookie, 201)
	var duplicate product
	if err := json.Unmarshal(copied.Body.Bytes(), &duplicate); err != nil {
		t.Fatal(err)
	}
	if duplicate.ID == 0 || duplicate.ID == item.ID || duplicate.Revision != 1 || duplicate.UpdatedAt < item.UpdatedAt ||
		len(duplicate.Images) != 1 || len(duplicate.SKUs) != len(item.SKUs) ||
		duplicate.Images[0] == item.Images[0] || duplicate.SKUs[0].ImageID == item.SKUs[0].ImageID {
		t.Fatalf("expected a new product and new image IDs: %s", copied.Body)
	}
	wantCopy := item
	wantCopy.ID, wantCopy.Revision, wantCopy.UpdatedAt = duplicate.ID, 1, duplicate.UpdatedAt
	wantCopy.Name += "（副本）"
	wantCopy.Images = duplicate.Images
	wantCopy.SKUs = append([]sku(nil), item.SKUs...)
	wantCopy.SKUs[0].ImageID = duplicate.SKUs[0].ImageID
	if !reflect.DeepEqual(duplicate, wantCopy) {
		t.Fatalf("expected all product and SKU details in the copy: %s", copied.Body)
	}
	for original, copyID := range map[string]int64{imagePath: duplicate.Images[0], originalSKUImagePath: duplicate.SKUs[0].ImageID} {
		originalImage := send("GET", original, "", nil, cookie, 200)
		copyImage := send("GET", "/api/images/"+strconv.FormatInt(copyID, 10), "", nil, cookie, 200)
		if !bytes.Equal(copyImage.Body.Bytes(), originalImage.Body.Bytes()) ||
			copyImage.Header().Get("Content-Type") != originalImage.Header().Get("Content-Type") {
			t.Fatalf("expected a matching image for %s", original)
		}
	}
	duplicatePath := "/api/products/" + strconv.FormatInt(duplicate.ID, 10)
	duplicate.Name = "收纳盒（改名）"
	duplicate.SKUs[1].Cost = 0
	save("PUT", duplicatePath, duplicate, 200)
	free := send("GET", duplicatePath, "", nil, cookie, 200)
	var updatedCopy product
	if err := json.Unmarshal(free.Body.Bytes(), &updatedCopy); err != nil || len(updatedCopy.SKUs) != 2 || updatedCopy.SKUs[1].Cost != 0 {
		t.Fatalf("expected an explicit zero cost to persist: %s, %v", free.Body, err)
	}
	send("DELETE", duplicatePath+"?revision=2", "", nil, cookie, 204)
	original := send("GET", productPath, "", nil, cookie, 200)
	var originalProduct product
	if err := json.Unmarshal(original.Body.Bytes(), &originalProduct); err != nil || !reflect.DeepEqual(originalProduct, item) {
		t.Fatalf("expected the original product to stay intact: %s, %v", original.Body, err)
	}
	send("GET", originalSKUImagePath, "", nil, cookie, 200)
	save("PUT", productPath, item, 400, "images")
	send("GET", imagePath, "", nil, cookie, 200)
	invalid := item
	invalid.Name, invalid.Images = "不应保存", []int64{9999}
	save("PUT", productPath, invalid, 400)
	invalid = item
	invalid.SKUs = append([]sku(nil), item.SKUs...)
	invalid.SKUs[0].Overrides.Carton = &dimensions{Length: 30}
	save("PUT", productPath, invalid, 400)
	send("POST", "/api/markets", "application/json", strings.NewReader(
		`{"name":"美国","platform":"商店","currency":"USD","feePercent":15,"fixedFee":1.5,"margin":20,"decimals":2}`,
	), cookie, 400)
	createMarket := `{"name":"美国","platform":"商店","currency":"USD","freightRate":500,"feePercent":15,"fixedFee":1.5,"margin":20,"decimals":2}`
	send("POST", "/api/markets", "application/json", strings.NewReader(createMarket), cookie, 400)
	send("PUT", "/api/exchange-rates/USD", "application/json", strings.NewReader(`{"autoSync":false}`), cookie, 400)
	send("PUT", "/api/exchange-rates/CNY", "application/json", strings.NewReader(`{"manualRate":2}`), cookie, 400)
	send("PUT", "/api/exchange-rates/usd", "application/json", strings.NewReader(`{"manualRate":7}`), cookie, 200)
	send("POST", "/api/markets", "application/json", strings.NewReader(
		createMarket,
	), cookie, 201)
	send("POST", "/api/markets", "application/json", strings.NewReader(
		`{"name":"美国","platform":"平台","currency":"USD","freightRate":0,"discountPercent":100,"decimals":2}`,
	), cookie, 400)
	second := send("POST", "/api/markets", "application/json", strings.NewReader(
		`{"name":"美国","platform":"平台","currency":"USD","freightRate":1000,"feePercent":15,"discountPercent":10,"fixedFee":1.5,"margin":20,"decimals":2}`,
	), cookie, 201)
	var profile market
	if err := json.Unmarshal(second.Body.Bytes(), &profile); err != nil {
		t.Fatal(err)
	}
	prices := send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, cookie, 200)
	if !strings.Contains(prices.Body.String(), `"price":6.49`) || !strings.Contains(prices.Body.String(), `"price":7.95,"discountedPrice":7.16`) ||
		strings.Count(prices.Body.String(), `"source":"manual"`) != 2 {
		t.Fatalf("unexpected prices: %s", prices.Body)
	}
	overridden := send("GET", productPath+"/quotes?sku=BOX-2", "", nil, cookie, 200)
	if !strings.Contains(overridden.Body.String(), `"cartonCbm":0.24`) ||
		!strings.Contains(overridden.Body.String(), `"unitsPerCarton":20`) ||
		!strings.Contains(overridden.Body.String(), `"freightCny":6`) {
		t.Fatalf("expected a carton override and inherited carton count: %s", overridden.Body)
	}
	send("PUT", "/api/markets/"+strconv.FormatInt(profile.ID, 10), "application/json", strings.NewReader(
		`{"name":"美国","platform":"平台","currency":"USD","freightRate":0,"feePercent":15,"discountPercent":0,"fixedFee":1.5,"margin":20,"decimals":2}`,
	), cookie, 200)
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, cookie, 200)
	if !strings.Contains(prices.Body.String(), `"price":6.49`) || !strings.Contains(prices.Body.String(), `"price":5.83`) {
		t.Fatalf("unexpected prices after updating one market: %s", prices.Body)
	}
	if providerCalls != 0 {
		t.Fatal("manual market prices must not call the public endpoint")
	}

	send("PUT", "/api/exchange-rates/C", "application/json", strings.NewReader(`{"autoSync":true}`), cookie, 400)
	cny := send("GET", "/api/exchange-rates", "", nil, cookie, 200)
	if !strings.Contains(cny.Body.String(), `"currency":"CNY","manualRate":1,"autoSync":false`) || providerCalls != 0 {
		t.Fatalf("unexpected rate for CNY: %s", cny.Body)
	}
	send("PUT", "/api/exchange-rates/USD", "application/json", strings.NewReader(`{"manualRate":7,"autoSync":true}`), cookie, 200)
	send("PUT", "/api/exchange-rates/JPY", "application/json", strings.NewReader(`{"autoSync":true}`), cookie, 200)
	send("PUT", "/api/exchange-rates/AAA", "application/json", strings.NewReader(`{"manualRate":3,"autoSync":true}`), cookie, 200)
	before := send("GET", "/api/markets", "", nil, cookie, 200)
	if strings.Count(before.Body.String(), `"exchangeRate":7`) != 2 || providerCalls != 0 {
		t.Fatalf("expected both markets to use the manual fallback before the first sync: %s", before.Body)
	}
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, cookie, 200)
	if strings.Count(prices.Body.String(), `"source":"manual_fallback"`) != 2 {
		t.Fatalf("expected quote to report the fallback source: %s", prices.Body)
	}
	synced := send("POST", "/api/exchange-rates/sync", "", nil, cookie, 200)
	var configured []exchangeRate
	if err := json.Unmarshal(synced.Body.Bytes(), &configured); err != nil {
		t.Fatal(err)
	}
	if len(configured) != 4 ||
		configured[0].Currency != "AAA" || configured[0].SyncedRate != nil || configured[0].AttemptedAt == 0 ||
		configured[2].Currency != "JPY" || configured[2].SyncedRate == nil || *configured[2].SyncedRate != 0.05 ||
		configured[3].Currency != "USD" || configured[3].SyncedRate == nil || *configured[3].SyncedRate != 8 || configured[3].SyncedAt == 0 {
		t.Fatalf("unexpected sync result: %s", synced.Body)
	}
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, cookie, 200)
	if !strings.Contains(prices.Body.String(), `"price":5.1`) || !strings.Contains(prices.Body.String(), `"price":5.68`) || providerCalls != 1 {
		t.Fatalf("expected both markets to use the shared public rate: %s", prices.Body)
	}
	providerStatus = http.StatusServiceUnavailable
	send("POST", "/api/exchange-rates/sync", "", nil, cookie, 502)
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, cookie, 200)
	if !strings.Contains(prices.Body.String(), `"price":5.1`) || providerCalls != 2 {
		t.Fatalf("expected the previous public rate during the outage: %s", prices.Body)
	}
	now := time.Now()
	if err := data.recordRateSync(t.Context(), map[string]float64{"USD": 8}, now.Add(-time.Hour).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	quote, err := data.quoteMCPSKU(t.Context(), skuQuoteInput{skuLookup: lookup})
	if err != nil || len(quote.Quotes) != 2 || quote.Quotes[0].RateInfo.Source != "coinbase" || !quote.Quotes[0].RateInfo.Stale {
		t.Fatalf("expected an expired rate in the MCP quote: %+v, %v", quote, err)
	}
	var displayed skuQuotes
	if err := json.Unmarshal(prices.Body.Bytes(), &displayed); err != nil || displayed.Revision != item.Revision || len(displayed.Quotes) != 2 {
		t.Fatalf("expected two market quotes for revision %d: %s (%v)", item.Revision, prices.Body, err)
	}
	csvPath := productPath + "/quotes.csv"
	version := strconv.FormatInt(displayed.Revision, 10)
	for _, invalid := range []string{"", "0", "-1", "1.5", "%ZZ", "9223372036854775808", version + "&revision=" + version} {
		send("GET", csvPath+"?revision="+invalid, "", nil, cookie, http.StatusBadRequest)
	}
	checkExport := func(path, secondCost string) {
		t.Helper()
		exported := send("GET", path, "", nil, cookie, 200)
		records, err := csv.NewReader(strings.NewReader(strings.TrimPrefix(exported.Body.String(), "\ufeff"))).ReadAll()
		if err != nil || len(records) != 5 || len(records[0]) < 23 || records[1][1] != "BOX+1" || records[3][1] != "BOX-2" ||
			records[1][7] != "coinbase" || records[1][9] != "true" || records[1][12] == "" || records[3][11] != secondCost ||
			!strings.Contains(exported.Header().Get("Content-Disposition"), "attachment") {
			t.Fatalf("expected quotes for both SKUs and both markets: %s, %v", exported.Body, err)
		}
		for i, quoted := range displayed.Quotes {
			if quoted.Amounts == nil {
				t.Fatalf("expected a price for %s", quoted.Market.Platform)
			}
			row := records[i+1]
			display := quoted.Amounts.Display
			if row[4] != quoted.Market.Platform || row[20] != display.FreightCNY ||
				row[21] != display.TotalCNY || row[22] != display.PlatformFeeCNY {
				t.Fatalf("CSV costs for %s differ from the displayed quote: %v, %+v", quoted.Market.Platform, row, display)
			}
		}
		exportedRevision := strconv.FormatInt(item.Revision, 10)
		for i, number := range []string{"1", "1", "2", "2"} {
			row := records[i+1]
			if row[18] != number || row[19] != exportedRevision {
				t.Fatalf("expected SKU %s at revision %d across markets: %v", number, item.Revision, row)
			}
		}
	}
	versionedPath := csvPath + "?revision=" + version
	checkExport(versionedPath, "25")

	// Changing an unselected SKU must invalidate the whole product export.
	item.SKUs[1].Cost = 33.25
	item.SKUs[0].ImageID = 0
	item.Images = nil
	saved = save("PUT", productPath, item, 200, "images", "sku-image-1")
	if err := json.Unmarshal(saved.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if len(item.Images) != 1 {
		t.Fatalf("expected one replacement cover: %v", item.Images)
	}
	conflict := send("GET", versionedPath, "", nil, cookie, http.StatusConflict)
	if conflict.Header().Get("Content-Disposition") != "" || !strings.Contains(conflict.Body.String(), "商品已更新") {
		t.Fatalf("expected a revision conflict without an attachment: %v %s", conflict.Header(), conflict.Body)
	}
	checkExport(csvPath, "33.25")
	replacementCoverPath := "/api/images/" + strconv.FormatInt(item.Images[0], 10)
	secondSKUImagePath := "/api/images/" + strconv.FormatInt(item.SKUs[1].ImageID, 10)
	send("GET", imagePath, "", nil, cookie, 404)
	send("GET", replacementCoverPath, "", nil, cookie, 200)
	send("GET", originalSKUImagePath, "", nil, cookie, 404)
	send("GET", secondSKUImagePath, "", nil, cookie, 200)
	if err := data.db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err = openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	router, err = newRouter(data, newAccess("", false), &exchangeRates{client: client, data: data}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, nil, 200)
	if !strings.Contains(prices.Body.String(), `"price":5.1`) || strings.Count(prices.Body.String(), `"exchangeRate":8`) != 2 || providerCalls != 2 {
		t.Fatalf("expected the last successful rate to persist across restarts: %s", prices.Body)
	}
	send("PUT", "/api/exchange-rates/USD", "application/json", strings.NewReader(`{"manualRate":7,"autoSync":false}`), nil, 200)
	prices = send("GET", productPath+"/quotes?sku=BOX%2B1", "", nil, nil, 200)
	if strings.Count(prices.Body.String(), `"exchangeRate":7`) != 2 || providerCalls != 2 {
		t.Fatalf("expected the manual rate after disabling sync: %s", prices.Body)
	}
	products := send("GET", "/api/products", "", nil, nil, 200)
	var items []product
	if err := json.Unmarshal(products.Body.Bytes(), &items); err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Name != item.Name || items[0].Logistics != item.Logistics ||
		items[0].CategoryID != group.ID || items[0].Category != "居家用品" ||
		len(items[0].SKUs) != 2 || items[0].SKUs[0] != item.SKUs[0] ||
		items[0].SKUs[1].ImageID != item.SKUs[1].ImageID ||
		len(items[0].Images) != 1 || items[0].Images[0] != item.Images[0] {
		t.Fatalf("expected the last successful update: %s", products.Body)
	}
	item.Images = nil
	item.CategoryID = 0
	cleared := save("PUT", productPath, item, 200)
	if err := json.Unmarshal(cleared.Body.Bytes(), &item); err != nil || item.Category != "" || item.CategoryID != 0 {
		t.Fatalf("expected the explicit category selection to clear the association: %s, %v", cleared.Body, err)
	}
	send("DELETE", categoryPath, "", nil, nil, 204)
	remainingCategories := send("GET", "/api/categories", "", nil, nil, 200)
	if remainingCategories.Body.String() != "[]" {
		t.Fatalf("expected the independent category to be deleted: %s", remainingCategories.Body)
	}
	send("GET", replacementCoverPath, "", nil, nil, 404)
	send("GET", secondSKUImagePath, "", nil, nil, 200)
	send("DELETE", productPath+"?revision="+strconv.FormatInt(item.Revision, 10), "", nil, nil, 204)
	send("GET", secondSKUImagePath, "", nil, nil, 404)
}
