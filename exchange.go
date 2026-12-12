package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	publicExchangeURL       = "https://api.coinbase.com/v2/exchange-rates?currency=CNY"
	exchangeSyncInterval    = 10 * time.Minute
	defaultQuoteRateMaxAge  = 30 * time.Minute
	maxExchangeResponseSize = 1 << 20
)

var (
	errExchangeUnavailable = errors.New("公开汇率接口暂不可用")
	errExchangeSyncBusy    = errors.New("汇率正在同步")
)

type exchangeRate struct {
	Currency    string   `json:"currency"`
	ManualRate  *float64 `json:"manualRate"`
	AutoSync    bool     `json:"autoSync"`
	SyncedRate  *float64 `json:"syncedRate"`
	SyncedAt    int64    `json:"syncedAt"`
	AttemptedAt int64    `json:"attemptedAt"`
}

type quoteRateInfo struct {
	Source      string `json:"source"`
	SyncedAt    int64  `json:"syncedAt"`
	AttemptedAt int64  `json:"attemptedAt"`
	Stale       bool   `json:"stale"`
}

func (rate exchangeRate) quoteInfo(effective *float64, now time.Time, maxAge time.Duration) quoteRateInfo {
	info := quoteRateInfo{SyncedAt: rate.SyncedAt, AttemptedAt: rate.AttemptedAt}
	switch {
	case rate.Currency == "CNY":
		info.Source = "fixed"
	case effective == nil:
		info.Source = "unavailable"
	case !rate.AutoSync:
		info.Source = "manual"
	case rate.SyncedRate == nil:
		info.Source = "manual_fallback"
	default:
		info.Source = "coinbase"
		info.Stale = rate.SyncedAt == 0 || now.Sub(time.UnixMilli(rate.SyncedAt)) > maxAge
	}
	return info
}
func (rate *exchangeRate) validate() error {
	rate.Currency = strings.ToUpper(strings.TrimSpace(rate.Currency))
	if !currencyCode.MatchString(rate.Currency) {
		return errors.New("请输入三位币种代码")
	}
	if rate.Currency == "CNY" {
		return errors.New("CNY 的汇率固定为 1")
	}
	if rate.ManualRate != nil && !between(*rate.ManualRate, 0.00000001, 100000000) {
		return errors.New("请输入有效的手填汇率")
	}
	if !rate.AutoSync && rate.ManualRate == nil {
		return errors.New("关闭自动同步时须填写汇率")
	}
	return nil
}

type exchangeRates struct {
	client *http.Client
	data   *store
	mu     sync.Mutex
}

func (service *exchangeRates) run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := service.sync(ctx); err != nil && !errors.Is(err, errExchangeSyncBusy) && ctx.Err() == nil {
			log.Printf("同步汇率：%v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (service *exchangeRates) sync(ctx context.Context) error {
	if !service.mu.TryLock() {
		return errExchangeSyncBusy
	}
	defer service.mu.Unlock()
	var enabled bool
	if err := service.data.db.QueryRowContext(ctx, `SELECT EXISTS(SELECT 1 FROM exchange_rates WHERE auto_sync=1)`).Scan(&enabled); err != nil || !enabled {
		return err
	}
	rates, fetchErr := service.fetch(ctx)
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if err := service.data.recordRateSync(ctx, rates, time.Now().UnixMilli()); err != nil {
		return err
	}
	if fetchErr != nil {
		return fmt.Errorf("%w: %w", errExchangeUnavailable, fetchErr)
	}
	return nil
}

func (service *exchangeRates) fetch(ctx context.Context) (map[string]float64, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, publicExchangeURL, nil)
	if err != nil {
		return nil, err
	}
	response, err := service.client.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("exchange rate provider returned HTTP %d", response.StatusCode)
	}
	var payload struct {
		Data struct {
			Currency string         `json:"currency"`
			Rates    map[string]any `json:"rates"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(http.MaxBytesReader(nil, response.Body, maxExchangeResponseSize))
	decoder.UseNumber() // Keep unquoted rates exact until after inversion.
	if err := decoder.Decode(&payload); err != nil {
		return nil, err
	}
	// The first value can end before a size limit, a second document or a late read error.
	if _, err := decoder.Token(); err == nil {
		return nil, errors.New("unexpected data after exchange rate response")
	} else if err != io.EOF {
		return nil, err
	}
	if payload.Data.Currency != "CNY" {
		return nil, errors.New("unexpected exchange rate base currency")
	}
	rates := make(map[string]float64)
	var rate big.Rat
	for currency, value := range payload.Data.Rates {
		if !currencyCode.MatchString(currency) {
			continue
		}
		var raw string
		switch v := value.(type) {
		case string:
			raw = v
		case json.Number:
			raw = v.String()
		default:
			continue
		}
		// ParseFloat rejects fractions such as "1/2" that big.Rat would accept.
		perCNY, err := strconv.ParseFloat(raw, 64)
		if err != nil || !positive(perCNY, 100000000) {
			continue
		}
		// Invert the original decimal so a quote on an exact cent doesn't round up again.
		if _, ok := rate.SetString(raw); !ok {
			continue
		}
		cnyPerUnit := floatValue(rate.Inv(&rate))
		if between(cnyPerUnit, 0.00000001, 100000000) {
			rates[currency] = cnyPerUnit
		}
	}
	if len(rates) == 0 {
		return nil, errors.New("exchange rate provider returned no rates")
	}
	return rates, nil
}
