package main

import (
	"context"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestScheduledExchangeSync(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "rates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()
	if err := data.saveExchangeRate(t.Context(), &exchangeRate{Currency: "USD", AutoSync: true}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
	reachedThirdFetch := make(chan struct{})
	attempts := 0
	client := &http.Client{Transport: exchangeTransport(func(request *http.Request) (*http.Response, error) {
		attempts++
		raw := "0.125"
		if attempts == 2 {
			raw = "0.2"
		}
		if attempts == 3 {
			close(reachedThirdFetch)
			<-request.Context().Done()
			return nil, request.Context().Err()
		}
		response := `{"data":{"currency":"CNY","rates":{"USD":"` + raw + `"}}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(response))}, nil
	})}
	service := &exchangeRates{data: data, client: client}
	finished := make(chan struct{})
	go func() {
		defer close(finished)
		service.run(ctx, 15*time.Millisecond)
	}()
	defer func() {
		cancel()
		<-finished
	}()
	select {
	case <-reachedThirdFetch:
	case <-ctx.Done():
		t.Fatal("scheduled sync did not run three times")
	}
	rates, err := data.exchangeRates(t.Context())
	if err != nil || len(rates) != 2 || rates[1].SyncedRate == nil || *rates[1].SyncedRate != 5 {
		t.Fatalf("expected the scheduled sync to replace the first successful rate: %+v, %v", rates, err)
	}
}
