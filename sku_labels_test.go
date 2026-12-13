package main

import (
	"bytes"
	"image/png"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

func TestSKULabelQR(t *testing.T) {
	router, err := newRouter(nil, newAccess("test-code", false), &exchangeRates{}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/api/sku-label-qr?code="
	unauthorized := httptest.NewRecorder()
	router.ServeHTTP(unauthorized, httptest.NewRequest(http.MethodGet, path+"BOX-S", nil))
	if unauthorized.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated request got status %d", unauthorized.Code)
	}

	login := httptest.NewRequest(http.MethodPost, "/api/session", strings.NewReader(`{"code":"test-code"}`))
	login.Header.Set("Content-Type", "application/json")
	loggedIn := httptest.NewRecorder()
	router.ServeHTTP(loggedIn, login)
	if loggedIn.Code != http.StatusNoContent {
		t.Fatalf("login got status %d: %s", loggedIn.Code, loggedIn.Body)
	}
	cookie := loggedIn.Result().Cookies()[0]

	for _, example := range []struct {
		code, query string
		size        int
	}{
		{code: "BOX-S-2026", size: 384},
		{code: "盒子a-01 +&#%", query: "&size=420", size: 420},
		{code: strings.Repeat("📦", 80), query: "&size=256", size: 256},
	} {
		t.Run(example.code, func(t *testing.T) {
			request := httptest.NewRequest(http.MethodGet, path+url.QueryEscape(example.code)+example.query, nil)
			request.AddCookie(cookie)
			response := httptest.NewRecorder()
			router.ServeHTTP(response, request)
			if response.Code != http.StatusOK || response.Header().Get("Content-Type") != "image/png" {
				t.Fatalf("want PNG, got %d %q", response.Code, response.Header().Get("Content-Type"))
			}
			image, err := png.Decode(bytes.NewReader(response.Body.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			if bounds := image.Bounds(); bounds.Dx() != example.size || bounds.Dy() != example.size {
				t.Fatalf("got image bounds %v, want %d × %d", bounds, example.size, example.size)
			}
			bitmap, err := gozxing.NewBinaryBitmapFromImage(image)
			if err != nil {
				t.Fatal(err)
			}
			result, err := qrcode.NewQRCodeReader().DecodeWithoutHints(bitmap)
			if err != nil {
				t.Fatal(err)
			}
			if got := result.GetText(); got != example.code {
				t.Fatalf("decoded %q, want %q", got, example.code)
			}
		})
	}

	for _, query := range []string{
		"", strings.Repeat("A", 81), "%FF", "BOX-S&size=255", "BOX-S&size=421", "BOX-S&size=bad",
		"BOX-S&code=BOX-L", "BOX-S&%63ode=BOX-S", "BOX-S&size=256&size=420",
	} {
		request := httptest.NewRequest(http.MethodGet, path+query, nil)
		request.AddCookie(cookie)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != http.StatusBadRequest {
			t.Fatalf("invalid query %q got %d", query, response.Code)
		}
	}
}
