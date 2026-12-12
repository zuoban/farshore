package main

import (
	"testing"
	"time"
)

func TestQuoteRoundsUpAtCurrencyPrecision(t *testing.T) {
	volume := cartonVolume(dimensions{60, 40, 50})
	if floatValue(volume) != 0.12 {
		t.Fatalf("unexpected carton volume: %v", volume)
	}

	profile := market{ExchangeRate: new(7.0), FreightRate: new(500.0), FeePercent: 15, FixedFee: 3.5, Margin: 20, Decimals: 2}
	result := calculateQuote(25, 20, volume, profile).Amounts
	if result == nil || result.FreightCNY != 3 || result.TotalLocal != 4.5 || result.Price != 6.93 || result.DiscountedPrice != 6.93 || result.Profit != 1.3905 || result.ActualMargin < 20 {
		t.Fatalf("unexpected quote: %+v", result)
	}

	profile.DiscountPercent = 10
	result = calculateQuote(25, 20, volume, profile).Amounts
	if result == nil || result.Price != 7.7 || result.DiscountedPrice != 6.93 || result.PlatformFee != 1.0395 || result.Profit != 1.3905 || result.ActualMargin < 20 {
		t.Fatalf("unexpected discounted quote: %+v", result)
	}

	profile = market{Name: "中国", Platform: "商城", Currency: "CNY", ExchangeRate: new(1.0), FreightRate: new(0.0), FeePercent: 49.99, Margin: 50, Decimals: 2}
	if err := profile.validate(); err != nil {
		t.Fatalf("49.99%% fee plus 50%% margin should be accepted: %v", err)
	}
	if result := calculateQuote(0.001234, 20, volume, profile).Amounts; result == nil || result.Price != 12.34 {
		t.Fatalf("unexpected quote for a price on an exact cent: %+v", result)
	}
	overLimit := profile
	overLimit.FeePercent = 49.990001
	if err := overLimit.validate(); err == nil {
		t.Fatal("accepted a fee and margin above 99.99%")
	}
	profile.FreightRate = nil
	if result := calculateQuote(0.001234, 20, volume, profile); result.Amounts != nil {
		t.Fatalf("unexpected quote for unconfigured freight: %+v", result.Amounts)
	}
	profile.FreightRate = new(0.0)
	profile.ExchangeRate = nil
	if result := calculateQuote(0.001234, 20, volume, profile); result.Amounts != nil {
		t.Fatalf("unexpected quote for an unconfigured exchange rate: %+v", result.Amounts)
	}
}

func TestQuoteDisplayAndCSVRoundDecimalTies(t *testing.T) {
	volume := cartonVolume(dimensions{60, 40, 50})
	profile := market{ExchangeRate: new(4.0), FreightRate: new(0.0), FeePercent: 3.125, Margin: 3.125, DiscountPercent: 20, Decimals: 2}
	entry := sku{Cost: 3.75}
	result := calculateQuote(entry.Cost, 20, volume, profile)
	amounts := result.Amounts
	if amounts == nil || amounts.Profit != 0.03125 || amounts.ActualMargin != 3.125 {
		t.Fatalf("unexpected unrounded values: %+v", amounts)
	}
	if display := amounts.Display; display.ProfitCNY != "0.13" || display.ActualMargin != "3.13" {
		t.Fatalf("expected half-up rounding of 0.125 CNY and 3.125%%: %+v", display)
	}
	row := quoteCSVRow(&product{SKUs: []sku{entry}}, 0, result, time.Time{})
	if row[12] != "1.25" || row[13] != "1.00" || row[14] != "0.13" || row[15] != "3.13" {
		t.Fatalf("unexpected CSV prices, profit and margin: %v", row)
	}
	if row[20] != "0.00000000" || row[21] != "3.75" || row[22] != "0.13" {
		t.Fatalf("expected zero freight and a platform fee rounded from 0.125 CNY: %v", row)
	}
}

func TestQuoteDisplayConvertsBeforeRounding(t *testing.T) {
	volume := cartonVolume(dimensions{60, 40, 50})
	profile := market{ExchangeRate: new(3.0), FreightRate: new(0.0), FeePercent: 7.5, Margin: 7.5, Decimals: 2}
	amounts := calculateQuote(2.55, 20, volume, profile).Amounts
	if amounts == nil || amounts.Display.PlatformFeeCNY != "0.23" || amounts.Display.ProfitCNY != "0.23" {
		t.Fatalf("expected 0.075 × 3 to round to 0.23 CNY: %+v", amounts)
	}

	profile = market{ExchangeRate: new(1.0), FreightRate: new(0.0), FixedFee: 1e16, Decimals: 3}
	amounts = calculateQuote(0.005, 20, volume, profile).Amounts
	if amounts == nil || amounts.Display.Price != "10000000000000000.005" || amounts.Display.TotalCNY != "10000000000000000.01" {
		t.Fatalf("lost fractional digits at the fixed cost limit: %+v", amounts)
	}
}
