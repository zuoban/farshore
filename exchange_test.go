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

func TestSyncedRateQuoteAtCentBoundary(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "rates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()
	want := map[string]string{"USD": "20.48", "EUR": "20.49"}
	for currency := range want {
		if err := data.saveExchangeRate(ctx, &exchangeRate{Currency: currency, AutoSync: true}); err != nil {
			t.Fatal(err)
		}
	}
	client := &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		// These two rates have the same float64 representation before inversion.
		const body = `{"data":{"currency":"CNY","rates":{"USD":"0.16384","EUR":"0.16384000000000002"}}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := exchangeRates{data: data, client: client}
	if err := service.sync(ctx); err != nil {
		t.Fatal(err)
	}
	rates, err := data.exchangeRates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	volume := cartonVolume(dimensions{10, 10, 10})
	for _, rate := range rates {
		if !rate.AutoSync {
			continue
		}
		profile := market{Currency: rate.Currency, ExchangeRate: rate.SyncedRate, FreightRate: new(0.0), Decimals: 2}
		amounts := calculateQuote(125, 1, volume, profile).Amounts
		if price := want[rate.Currency]; amounts == nil || amounts.Display.Price != price {
			t.Errorf("125 CNY should quote at %s %s, got %+v", price, rate.Currency, amounts)
		}
		delete(want, rate.Currency)
	}
	if len(want) != 0 {
		t.Fatalf("missing synchronized currencies: %v", want)
	}
}

func TestExchangeRateProviderBounds(t *testing.T) {
	service := exchangeRates{client: &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		const body = `{"data":{"currency":"CNY","rates":{
			"MIN":"1e8","MAX":"1e-8","LOW":"1e9","HGH":"1e-9","BAD":"1/2","NUL":"0","NEG":"-1"
		}}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	rates, err := service.fetch(t.Context())
	if err != nil || len(rates) != 2 || rates["MIN"] != 1e-8 || rates["MAX"] != 1e8 {
		t.Fatalf("expected only the two inclusive rate bounds, got %v, %v", rates, err)
	}
}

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
