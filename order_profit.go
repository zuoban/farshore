package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"time"

	"github.com/gin-gonic/gin"
)

const maxOrderProfitLines = 100

var errOrderProfitInput = errors.New("订单利润输入无效")

type orderProfitInput struct {
	Currency     string            `json:"currency"`
	Received     *float64          `json:"received"`
	MarketID     int64             `json:"marketId"`
	ExtraCostCNY float64           `json:"extraCostCny"`
	Items        []orderProfitItem `json:"items"`
}

type orderProfitItem struct {
	ProductID int64  `json:"productId"`
	SKUCode   string `json:"skuCode"`
	Quantity  int    `json:"quantity"`
}

type orderProfitLine struct {
	UnitCostCNY float64 `json:"unitCostCny"`
	SubtotalCNY float64 `json:"subtotalCny"`
}

type orderProfitResult struct {
	ExchangeRate float64           `json:"exchangeRate"`
	RateInfo     quoteRateInfo     `json:"rateInfo"`
	ReceivedCNY  float64           `json:"receivedCny"`
	TotalCostCNY float64           `json:"totalCostCny"`
	ProfitCNY    float64           `json:"profitCny"`
	Items        []orderProfitLine `json:"items"`
}

func (input orderProfitInput) validate() error {
	if !currencyCode.MatchString(input.Currency) || input.Received == nil || !between(*input.Received, 0, 1e12) {
		return errors.New("请选择到账币种，并填写 0 到 1 万亿之间的到账金额")
	}
	if input.MarketID < 0 || !between(input.ExtraCostCNY, 0, 1e12) {
		return errors.New("请检查市场平台和订单额外成本")
	}
	if len(input.Items) == 0 || len(input.Items) > maxOrderProfitLines {
		return errors.New("每单需要 1–100 条 SKU 明细")
	}
	for index, item := range input.Items {
		if item.ProductID <= 0 || item.SKUCode == "" || !fits(item.SKUCode, 80) || item.Quantity < 1 || item.Quantity > 1_000_000 {
			return fmt.Errorf("第 %d 行需要选择商品和 SKU，并填写 1 到 100 万之间的整数数量", index+1)
		}
	}
	return nil
}

func (data *store) orderProfit(ctx context.Context, input orderProfitInput) (orderProfitResult, error) {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return orderProfitResult{}, err
	}
	defer tx.Rollback()

	rate := exchangeRate{Currency: input.Currency}
	var effective *float64
	err = tx.QueryRowContext(ctx, `SELECT `+effectiveRateSQL+`, auto_sync, synced_rate, synced_at, attempted_at
		FROM exchange_rates WHERE currency=?`, input.Currency).
		Scan(&effective, &rate.AutoSync, &rate.SyncedRate, &rate.SyncedAt, &rate.AttemptedAt)
	if errors.Is(err, sql.ErrNoRows) || (err == nil && (effective == nil || *effective <= 0)) {
		return orderProfitResult{}, fmt.Errorf("%w：请先维护 %s 的汇率", errOrderProfitInput, input.Currency)
	}
	if err != nil {
		return orderProfitResult{}, err
	}

	var profile market
	if input.MarketID != 0 {
		profiles, err := readMarkets(ctx, tx, input.MarketID)
		if err != nil {
			return orderProfitResult{}, err
		}
		if len(profiles) == 0 {
			return orderProfitResult{}, fmt.Errorf("%w：所选市场平台已不存在", errOrderProfitInput)
		}
		profile = profiles[0]
		if profile.FreightRate == nil || profile.FixedFeePending {
			return orderProfitResult{}, fmt.Errorf("%w：请先配置该市场平台的海运费和单件固定成本", errOrderProfitInput)
		}
	}

	productsByID := make(map[int64]product)
	totalCost := decimal(input.ExtraCostCNY)
	received := new(big.Rat).Mul(decimal(*input.Received), decimal(*effective))
	result := orderProfitResult{
		ExchangeRate: *effective,
		RateInfo:     rate.quoteInfo(effective, time.Now(), data.quoteRateMaxAge),
		ReceivedCNY:  floatValue(received),
		Items:        make([]orderProfitLine, 0, len(input.Items)),
	}
	for index, line := range input.Items {
		item, loaded := productsByID[line.ProductID]
		if !loaded {
			products, err := readProducts(ctx, tx, line.ProductID)
			if err != nil {
				return orderProfitResult{}, err
			}
			if len(products) > 0 {
				item = products[0]
			}
			productsByID[line.ProductID] = item
		}
		skuIndex := slices.IndexFunc(item.SKUs, func(entry sku) bool { return entry.Code == line.SKUCode })
		if skuIndex < 0 {
			return orderProfitResult{}, fmt.Errorf("%w：第 %d 行的商品或 SKU 已不存在", errOrderProfitInput, index+1)
		}
		entry := item.SKUs[skuIndex]
		unitCost := decimal(entry.Cost)
		if profile.FreightRate != nil {
			values := entry.Overrides.apply(item.Logistics)
			if values.UnitsPerCarton <= 0 {
				return orderProfitResult{}, fmt.Errorf("%w：请检查第 %d 行 SKU 的装箱数", errOrderProfitInput, index+1)
			}
			unitCost.Add(unitCost, unitFreightCNY(values.UnitsPerCarton, cartonVolume(values.Carton), *profile.FreightRate))
			unitCost.Add(unitCost, decimal(profile.FixedFee))
		}
		subtotal := new(big.Rat).Mul(unitCost, big.NewRat(int64(line.Quantity), 1))
		totalCost.Add(totalCost, subtotal)
		result.Items = append(result.Items, orderProfitLine{floatValue(unitCost), floatValue(subtotal)})
	}
	result.TotalCostCNY = floatValue(totalCost)
	result.ProfitCNY = floatValue(new(big.Rat).Sub(received, totalCost))
	return result, tx.Commit()
}

func (data *store) calculateOrderProfit(ctx *gin.Context) {
	var input orderProfitInput
	if err := readJSON(ctx, &input); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := input.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	result, err := data.orderProfit(ctx.Request.Context(), input)
	if errors.Is(err, errOrderProfitInput) {
		badRequest(ctx, err)
		return
	}
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}
