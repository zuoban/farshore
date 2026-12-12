package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type marketChanges struct {
	MarketID        int64    `json:"marketId,omitempty" jsonschema:"Omit to create a market-platform configuration. Supply an ID to update it"`
	Name            *string  `json:"name,omitempty" jsonschema:"Market name, required on creation"`
	Platform        *string  `json:"platform,omitempty" jsonschema:"Platform name, required on creation"`
	Currency        *string  `json:"currency,omitempty" jsonschema:"Existing three-letter currency code, required on creation"`
	Freight         *float64 `json:"freightRate,omitempty" jsonschema:"Sea freight in CNY per cubic meter, required on creation"`
	FeePercent      *float64 `json:"feePercent,omitempty" jsonschema:"Percentage of the discounted sale price, for example 12 for 12 percent"`
	DiscountPercent *float64 `json:"discountPercent,omitempty" jsonschema:"Fixed platform discount from 0 to 99.99 percent off the list price. For example, 10 means customers pay 90 percent. Defaults to 0 on creation"`
	FixedFee        *float64 `json:"fixedFee,omitempty" jsonschema:"Fixed cost per unit in CNY"`
	Margin          *float64 `json:"margin,omitempty" jsonschema:"Target profit percentage of the discounted sale price"`
	Decimals        *int     `json:"decimals,omitempty" jsonschema:"Price decimal places from 0 to 3. Defaults to 2 on creation"`
}

type exchangeRateChanges struct {
	Currency        string   `json:"currency" jsonschema:"Three-letter currency code. CNY is fixed at 1"`
	ManualRate      *float64 `json:"manualRate,omitempty" jsonschema:"CNY per one unit of the currency"`
	ClearManualRate bool     `json:"clearManualRate,omitempty" jsonschema:"Remove the manual fallback. Requires automatic sync to be enabled"`
	AutoSync        *bool    `json:"autoSync,omitempty" jsonschema:"Enable or disable automatic synchronization"`
}

type skuQuoteInput struct {
	skuLookup
	SKUNumber *int   `json:"skuNumber,omitempty" jsonschema:"One-based position in the full skus array from get_product. Supply revision with it. Omit to use the first exact code match"`
	Revision  *int64 `json:"revision,omitempty" jsonschema:"Product revision from the same get_product result. Required with skuNumber. A changed product must be read again"`
}

func registerPricingTools(server *mcp.Server, data *store, rates *exchangeRates) {
	addMCPTool(server, "list_markets", "List market-platform configurations and pricing settings. Fixed costs are in CNY. If fixedFeePending is true, the previous fixed cost is awaiting an exchange rate.", true, listMCPItems(data.markets))
	addMCPTool(server, "save_market", "Create a market-platform configuration or update its supplied fields.", false, data.saveMCPMarket)
	addMCPTool(server, "list_exchange_rates", "List manual and last synchronized exchange rates and timestamps by currency.", true, listMCPItems(data.exchangeRates))
	addMCPTool(server, "save_exchange_rate", "Create a currency rate or update its manual fallback and automatic sync settings.", false, data.saveMCPExchangeRate)
	addMCPTool(server, "sync_exchange_rates", "Fetch the latest public rates for all currencies with automatic sync enabled.", false, rates.syncMCPExchangeRates)
	addMCPTool(server, "quote_sku", "Calculate prices and profits across configured markets. For repeated SKU codes, use skuNumber and revision from get_product. Each quote includes the exchange-rate source, last successful sync in Unix milliseconds, and whether the rate is stale.", true, data.quoteMCPSKU)
}

func (data *store) saveMCPMarket(ctx context.Context, input marketChanges) (market, error) {
	if input.MarketID != 0 {
		if err := validMCPID(input.MarketID); err != nil {
			return market{}, err
		}
	}
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return market{}, mcpStorageError(err)
	}
	defer tx.Rollback()
	profile := market{Decimals: 2}
	if input.MarketID != 0 {
		profiles, err := readMarkets(ctx, tx, input.MarketID)
		if err != nil {
			return market{}, mcpStorageError(err)
		}
		if len(profiles) == 0 {
			return market{}, mcpStorageError(sql.ErrNoRows)
		}
		profile = profiles[0]
	}
	if input.FixedFee != nil {
		profile.FixedFeePending = false
	}
	if profile.FixedFeePending && input.Currency != nil && !strings.EqualFold(strings.TrimSpace(*input.Currency), profile.Currency) {
		return market{}, errors.New("更换币种时请填写人民币单件固定成本")
	}
	assignIfSet(&profile.Name, input.Name)
	assignIfSet(&profile.Platform, input.Platform)
	assignIfSet(&profile.Currency, input.Currency)
	assignIfSet(&profile.FeePercent, input.FeePercent)
	assignIfSet(&profile.DiscountPercent, input.DiscountPercent)
	assignIfSet(&profile.FixedFee, input.FixedFee)
	assignIfSet(&profile.Margin, input.Margin)
	assignIfSet(&profile.Decimals, input.Decimals)
	if input.Freight != nil {
		profile.FreightRate = input.Freight
	}
	if err := profile.validatePricing(profile.ID == 0); err != nil {
		return market{}, err
	}
	if err := writeMarket(ctx, tx, &profile); err != nil {
		return market{}, mcpStorageError(err)
	}
	return profile, mcpStorageError(tx.Commit())
}

func (data *store) saveMCPExchangeRate(ctx context.Context, input exchangeRateChanges) (exchangeRate, error) {
	if input.ClearManualRate && input.ManualRate != nil {
		return exchangeRate{}, errors.New("不能同时填写和清除手填汇率")
	}
	currency := strings.ToUpper(strings.TrimSpace(input.Currency))
	if !currencyCode.MatchString(currency) {
		return exchangeRate{}, errors.New("请输入三位币种代码")
	}
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return exchangeRate{}, mcpStorageError(err)
	}
	defer tx.Rollback()
	items, err := readExchangeRates(ctx, tx, currency)
	if err != nil {
		return exchangeRate{}, mcpStorageError(err)
	}
	rate := exchangeRate{Currency: currency}
	if len(items) > 0 {
		rate = items[0]
	}
	assignIfSet(&rate.AutoSync, input.AutoSync)
	if input.ClearManualRate || input.ManualRate != nil {
		rate.ManualRate = input.ManualRate
	}
	if err := rate.validate(); err != nil {
		return exchangeRate{}, err
	}
	if err := writeExchangeRate(ctx, tx, &rate); err != nil {
		return exchangeRate{}, mcpStorageError(err)
	}
	return rate, mcpStorageError(tx.Commit())
}

func (rates *exchangeRates) syncMCPExchangeRates(ctx context.Context, _ struct{}) (mcpItems[exchangeRate], error) {
	if err := rates.sync(ctx); err != nil {
		return mcpItems[exchangeRate]{}, mcpStorageError(err)
	}
	return listMCPItems(rates.data.exchangeRates)(ctx, struct{}{})
}

func (data *store) quoteMCPSKU(ctx context.Context, input skuQuoteInput) (skuQuotes, error) {
	if err := validMCPID(input.ProductID); err != nil {
		return skuQuotes{}, err
	}
	selection := quoteSelection{code: input.SKUCode}
	assignIfSet(&selection.number, input.SKUNumber)
	assignIfSet(&selection.revision, input.Revision)
	if input.SKUNumber != nil && selection.number < 1 {
		return skuQuotes{}, errors.New("SKU 序号须为正整数")
	}
	if (input.SKUNumber != nil || input.Revision != nil) && selection.revision < 1 {
		return skuQuotes{}, errors.New("请提供 get_product 返回的商品版本号（revision）")
	}
	result, err := data.quotesForSKU(ctx, input.ProductID, selection)
	if input.SKUNumber != nil && errors.Is(err, sql.ErrNoRows) {
		return skuQuotes{}, errors.New("未找到匹配的 SKU，请用 get_product 核对商品 ID、SKU 序号和编码")
	}
	return result, mcpStorageError(err)
}
