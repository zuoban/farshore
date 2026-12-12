package main

import (
	"context"
	"errors"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

func TestSyncedRateQuoteAtCentBoundary(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "rates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()
	want := map[string]string{"USD": "20.48", "EUR": "20.49", "GBP": "20.49"}
	for currency := range want {
		if err := data.saveExchangeRate(ctx, &exchangeRate{Currency: currency, AutoSync: true}); err != nil {
			t.Fatal(err)
		}
	}
	client := &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		// These decimals round to the same float64 before inversion, quoted or not.
		const body = `{"data":{"currency":"CNY","rates":{"USD":"0.16384","EUR":"0.16384000000000002","GBP":0.16384000000000002}}}`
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
	body := `{"data":{"currency":"CNY","rates":{
		"MIN":"1e8","MAX":"1e-8","LOW":"1e9","HGH":"1e-9","BAD":"1/2","NUL":"0","NEG":"-1",
		"OBJ":{},"ARR":[1],"BLN":true,"NIL":null,"BIG":1e400,"TNY":1e-400
	}}}`
	service := exchangeRates{client: &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}}
	rates, err := service.fetch(t.Context())
	if err != nil || len(rates) != 2 || rates["MIN"] != 1e-8 || rates["MAX"] != 1e8 {
		t.Fatalf("expected only the two inclusive rate bounds, got %v, %v", rates, err)
	}
	body = `{"data":{"currency":"CNY","rates":{"EUR":{},"JPY":null,"USD":0}}}`
	if rates, err := service.fetch(t.Context()); err == nil || len(rates) != 0 {
		t.Fatalf("expected a provider error with no usable rates, got %v, %v", rates, err)
	}
}

func TestExchangeSyncRequiresCompleteResponse(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "rates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()
	if _, err := data.db.Exec(`
		INSERT INTO exchange_rates(currency, auto_sync, synced_rate, synced_at) VALUES
			('USD', 1, 7, 1), ('JPY', 1, NULL, 0);
		INSERT INTO markets(name, platform, currency, freight_rate, fee_percent, fixed_fee, fixed_fee_pending, margin, decimals)
			VALUES ('日本', '商城', 'JPY', 0, 0, 10, 1, 0, 0);
	`); err != nil {
		t.Fatal(err)
	}
	var body io.Reader
	client := &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(body)}, nil
	})}
	service := exchangeRates{data: data, client: client}
	const feed = `{"data":{"currency":"CNY","rates":{"USD":"0.125","JPY":"20"}}}`
	padding := strings.Repeat(" ", maxExchangeResponseSize+1-len(feed))
	interrupted := func() io.Reader {
		return io.MultiReader(strings.NewReader(feed), iotest.ErrReader(io.ErrUnexpectedEOF))
	}
	for _, test := range []struct {
		name string
		body io.Reader
	}{
		{"second document", strings.NewReader(feed + "\n" + feed)},
		{"trailing garbage", strings.NewReader(feed + "!")},
		{"interrupted after last byte", interrupted()},
		{"error with last byte", iotest.DataErrReader(interrupted())},
		{"one byte over limit", io.MultiReader(strings.NewReader(feed), strings.NewReader(padding))},
	} {
		body = test.body
		if err := service.sync(ctx); !errors.Is(err, errExchangeUnavailable) {
			t.Fatalf("%s: expected an unavailable provider, got %v", test.name, err)
		}
	}
	rates, err := readExchangeRates(ctx, data.db, "USD")
	if err != nil || len(rates) != 1 || rates[0].SyncedRate == nil || *rates[0].SyncedRate != 7 ||
		rates[0].SyncedAt != 1 || rates[0].AttemptedAt <= 1 {
		t.Fatalf("failed feeds must preserve the previous USD rate and record the attempt: %+v, %v", rates, err)
	}
	profiles, err := data.markets(ctx)
	if err != nil || len(profiles) != 1 || profiles[0].ExchangeRate != nil || !profiles[0].FixedFeePending {
		t.Fatalf("JPY fee must remain pending until a complete feed arrives: %+v, %v", profiles, err)
	}
	body = io.MultiReader(strings.NewReader(feed), strings.NewReader(padding[1:]))
	if err := service.sync(ctx); err != nil {
		t.Fatalf("valid feed at the size limit: %v", err)
	}
	profiles, err = data.markets(ctx)
	if err != nil || len(profiles) != 1 || profiles[0].FixedFeePending || profiles[0].FixedFee != 0.5 {
		t.Fatalf("expected the first valid JPY rate to convert the fee: %+v, %v", profiles, err)
	}
}

func TestExchangeSyncPartialResponse(t *testing.T) {
	ctx := t.Context()
	data, err := openStore(filepath.Join(t.TempDir(), "rates.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	defer data.db.Close()
	if _, err := data.db.Exec(`
		INSERT INTO exchange_rates(currency, manual_rate, auto_sync, synced_rate, synced_at) VALUES
			('EUR', 7, 1, 7.5, 1), ('JPY', 0.05, 1, NULL, 0), ('USD', 6, 1, NULL, 0);
		INSERT INTO markets(name, platform, currency, freight_rate, fee_percent, fixed_fee, margin, decimals)
			SELECT currency, '商城', currency, 0, 0, 0, 0, 2 FROM exchange_rates WHERE auto_sync=1;
	`); err != nil {
		t.Fatal(err)
	}
	client := &http.Client{Transport: exchangeTransport(func(*http.Request) (*http.Response, error) {
		const body = `{"data":{"currency":"CNY","rates":{"EUR":{"error":"missing"},"JPY":false,"USD":"0.125"}}}`
		return &http.Response{StatusCode: http.StatusOK, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	service := exchangeRates{data: data, client: client}
	if err := service.sync(ctx); err != nil {
		t.Fatal(err)
	}
	profiles, err := data.markets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	item := product{Logistics: logistics{UnitsPerCarton: 1}}
	result := data.quoteSKU(item, sku{Cost: 60}, profiles, time.Now())
	want := map[string]struct{ price, source string }{
		"EUR": {"8.00", "coinbase"},
		"JPY": {"1200.00", "manual_fallback"},
		"USD": {"7.50", "coinbase"},
	}
	for _, quote := range result.Quotes {
		currency, info := quote.Market.Currency, quote.RateInfo
		expected := want[currency]
		if quote.Amounts == nil || quote.Amounts.Display.Price != expected.price || info.Source != expected.source {
			t.Fatalf("unexpected %s quote after partial sync: %+v, %+v", currency, quote.Amounts, info)
		}
		if info.AttemptedAt <= 1 || (info.SyncedAt == info.AttemptedAt) != (currency == "USD") {
			t.Fatalf("only USD should report a successful update, got %s: %+v", currency, info)
		}
		delete(want, currency)
	}
	if len(want) != 0 {
		t.Fatalf("missing quotes: %v", want)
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
