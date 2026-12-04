package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
)

func TestMCPWebCredentials(t *testing.T) {
	path := filepath.Join(t.TempDir(), "catalog.sqlite")
	data, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if data != nil {
			data.db.Close()
		}
	})
	var router http.Handler
	var session *http.Cookie
	request := func(method, path, body, bearer, origin string, useSession bool, status int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Accept", "application/json, text/event-stream")
		if bearer != "" {
			req.Header.Set("Authorization", "Bearer "+bearer)
		}
		if origin != "" {
			req.Header.Set("Origin", origin)
		}
		if useSession {
			req.AddCookie(session)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		requiresNoStore := path != "/mcp" && status != 403
		if response.Code != status || (requiresNoStore && response.Header().Get("Cache-Control") != "no-store") {
			t.Fatalf("%s %s: got status %d, want %d, Cache-Control %q", method, path, response.Code, status, response.Header().Get("Cache-Control"))
		}
		return response
	}
	start := func(environment string) {
		t.Helper()
		gate := newAccess("web-code", false)
		router, err = newRouter(data, gate, &exchangeRates{data: data}, environment, nil)
		if err != nil {
			t.Fatal(err)
		}
		session = request(http.MethodPost, "/api/session", `{"code":"web-code"}`, "", "", false, 204).Result().Cookies()[0]
	}
	status := func(want string) {
		t.Helper()
		response := request(http.MethodGet, "/api/mcp/config", "", "", "", true, 200)
		var config map[string]string
		if err := json.Unmarshal(response.Body.Bytes(), &config); err != nil || len(config) != 1 || config["source"] != want {
			t.Fatalf("expected source %q with no credentials in status response", want)
		}
	}
	generate := func() string {
		t.Helper()
		response := request(http.MethodPost, "/api/mcp/token", "", "", "", true, 200)
		var result struct{ Source, Token string }
		if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil || result.Source != "managed" || len(result.Token) != 64 {
			t.Fatal("expected a generated token")
		}
		var stored []byte
		if err := data.db.QueryRow(`SELECT token_digest FROM mcp_credentials WHERE id=1`).Scan(&stored); err != nil {
			t.Fatal(err)
		}
		digest := sha256.Sum256([]byte(result.Token))
		if !bytes.Equal(stored, digest[:]) {
			t.Fatal("expected only the token digest in the database")
		}
		return result.Token
	}
	initialize := func(bearer string, want int) {
		t.Helper()
		response := request(http.MethodPost, "/mcp", `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"test","version":"1"},"capabilities":{}}}`, bearer, "", false, want)
		if want == 200 && !strings.Contains(response.Body.String(), `"serverInfo":{"name":"farshore"`) {
			t.Fatalf("expected a successful MCP initialization: %s", response.Body)
		}
	}

	start("")
	status("disabled")
	initialize("", 404)
	request(http.MethodGet, "/api/mcp/config", "", "", "", false, 401)
	request(http.MethodPost, "/api/mcp/token", "", "", "", false, 401)
	request(http.MethodPost, "/api/mcp/token", "", "", "https://elsewhere.example", true, 403)
	first := generate()
	status("managed")
	initialize(first, 200)
	second := generate()
	initialize(first, 401)
	initialize(second, 200)

	if err := data.db.Close(); err != nil {
		t.Fatal(err)
	}
	data, err = openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	start("")
	status("managed")
	initialize(second, 200)

	const environment = "test-deployment-token"
	start(environment)
	status("environment")
	initialize(environment, 200)
	initialize(second, 401)
	request(http.MethodPost, "/api/mcp/token", "", "", "", true, 409)
	request(http.MethodDelete, "/api/mcp/token", "", "", "", true, 409)

	start("")
	initialize(second, 200)
	request(http.MethodDelete, "/api/mcp/token", "", second, "", false, 401)
	request(http.MethodDelete, "/api/mcp/token", "", "", "", true, 204)
	status("disabled")
	initialize(second, 404)
}
