package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"regexp"
	"time"

	"github.com/gin-gonic/gin"
)

const maxOrderProfitLines = 100

var errOrderProfitInput = errors.New("订单利润输入无效")

// Accept decimal form values such as .5 and JSON numbers. Bound the exponent
// and the input length before SetString, which also accepts fractions and hex.
var orderAmountPattern = regexp.MustCompile(`^-?(?:\d+(?:\.\d*)?|\.\d+)(?:[eE][+-]?0*\d{1,3})?$`)
var maxOrderAmount = big.NewRat(1e12, 1)

type orderAmount struct{ big.Rat }

func (amount *orderAmount) UnmarshalJSON(raw []byte) error {
	var text string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &text); err != nil {
			return err
		}
	} else {
		text = string(raw)
	}
	if len(text) > 512 || !orderAmountPattern.MatchString(text) {
		return errOrderProfitInput
	}
	if _, ok := amount.SetString(text); !ok {
		return errOrderProfitInput
	}
	return nil
}

func (amount *orderAmount) valid() bool {
	return amount.Sign() >= 0 && amount.Cmp(maxOrderAmount) <= 0
}

type orderProfitInput struct {
	Currency     string            `json:"currency"`
	Received     *orderAmount      `json:"received"`
	MarketID     int64             `json:"marketId"`
	ExtraCostCNY *orderAmount      `json:"extraCostCny"`
	Items        []orderProfitItem `json:"items"`
}

type orderProfitItem struct {
	ProductID int64            `json:"productId"`
	SKUCode   string           `json:"skuCode"`
	SKUNumber positiveIntInput `json:"skuNumber,omitempty"`
	Revision  positiveIntInput `json:"revision,omitempty"`
	Quantity  int              `json:"quantity"`
}

type orderProfitLine struct {
	UnitCostCNY float64 `json:"unitCostCny"`
	SubtotalCNY float64 `json:"subtotalCny"`

	Display orderProfitLineDisplay `json:"display"`
}

type orderProfitLineDisplay struct {
	UnitCostCNY string `json:"unitCostCny"`
	SubtotalCNY string `json:"subtotalCny"`
}

type orderProfitResult struct {
	ExchangeRate float64           `json:"exchangeRate"`
	RateInfo     quoteRateInfo     `json:"rateInfo"`
	ReceivedCNY  float64           `json:"receivedCny"`
	TotalCostCNY float64           `json:"totalCostCny"`
	ProfitCNY    float64           `json:"profitCny"`
	Items        []orderProfitLine `json:"items"`

	Display orderProfitDisplay `json:"display"`
}

type orderProfitDisplay struct {
	ReceivedCNY  string `json:"receivedCny"`
	TotalCostCNY string `json:"totalCostCny"`
	ProfitCNY    string `json:"profitCny"`
}

func (input orderProfitInput) validate() error {
	if !currencyCode.MatchString(input.Currency) || input.Received == nil || !input.Received.valid() {
		return errors.New("请选择到账币种，并填写 0 到 1 万亿之间的到账金额")
	}
	if input.MarketID < 0 || (input.ExtraCostCNY != nil && !input.ExtraCostCNY.valid()) {
		return errors.New("请检查市场平台和订单额外成本")
	}
	if len(input.Items) == 0 || len(input.Items) > maxOrderProfitLines {
		return errors.New("每单需要 1–100 条 SKU 明细")
	}
	for index, item := range input.Items {
		if item.ProductID <= 0 || item.SKUCode == "" || !fits(item.SKUCode, 80) || item.Quantity < 1 || item.Quantity > 1_000_000 {
			return fmt.Errorf("第 %d 行需要选择商品和 SKU，并填写 1 到 100 万之间的整数数量", index+1)
		}
		if item.SKUNumber < 0 {
			return fmt.Errorf("第 %d 行的 SKU 序号须为正整数，且不能重复提供", index+1)
		}
		if item.Revision < 0 {
			return fmt.Errorf("第 %d 行的商品版本号须为正整数，且不能重复提供", index+1)
		}
		if item.SKUNumber != 0 && item.Revision == 0 {
			return fmt.Errorf("第 %d 行按 SKU 序号选择规格时须提供商品版本号", index+1)
		}
	}
	return nil
}

// Keep one row per requested line, including repeated SKUs and missing matches.
// Code-only requests use the first indexed match. Numbered requests count all
// SKUs in catalog order because legacy position values can have gaps.
const orderProfitSKUsSQL = `SELECT line.key, COALESCE(p.revision, 0), s.cost,
	CASE WHEN ?2 THEN COALESCE(json_extract(s.overrides, '$.carton'), json_extract(p.logistics, '$.carton'), '{}') END,
	CASE WHEN ?2 THEN ` + skuUnitsPerCartonSQL + ` ELSE 0 END
	FROM json_each(?1) AS line
	LEFT JOIN products p ON p.id=json_extract(line.value, '$.productId')
	LEFT JOIN skus s ON s.rowid=CASE WHEN json_extract(line.value, '$.skuNumber') IS NULL THEN (
		SELECT rowid FROM skus WHERE product_id=p.id AND code=json_extract(line.value, '$.skuCode')
		ORDER BY position LIMIT 1
	) ELSE (
		SELECT sku_id FROM (
			SELECT rowid AS sku_id, code, ROW_NUMBER() OVER (ORDER BY position) AS sku_number
			FROM skus WHERE product_id=p.id
		) WHERE sku_number=json_extract(line.value, '$.skuNumber') AND code=json_extract(line.value, '$.skuCode')
	) END
	ORDER BY line.key`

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

	items, err := json.Marshal(input.Items)
	if err != nil {
		return orderProfitResult{}, err
	}
	totalCost := new(big.Rat)
	if input.ExtraCostCNY != nil {
		totalCost.Set(&input.ExtraCostCNY.Rat)
	}
	received := new(big.Rat).Mul(&input.Received.Rat, decimal(*effective))
	result := orderProfitResult{
		ExchangeRate: *effective,
		RateInfo:     rate.quoteInfo(effective, time.Now(), data.quoteRateMaxAge),
		ReceivedCNY:  floatValue(received),
		Items:        make([]orderProfitLine, 0, len(input.Items)),
	}
	err = eachRow(ctx, tx, orderProfitSKUsSQL, []any{string(items), profile.FreightRate != nil}, func(row *sql.Rows) error {
		var index, unitsPerCarton int
		var revision int64
		var cost sql.NullFloat64
		var cartonJSON sql.RawBytes
		if err := row.Scan(&index, &revision, &cost, &cartonJSON, &unitsPerCarton); err != nil {
			return err
		}
		item := input.Items[index]
		if item.Revision != 0 && int64(item.Revision) != revision {
			return fmt.Errorf("第 %d 行：%w", index+1, errProductConflict)
		}
		if !cost.Valid {
			if item.SKUNumber != 0 {
				return fmt.Errorf("%w：第 %d 行的 SKU 序号与编码不匹配", errOrderProfitInput, index+1)
			}
			return fmt.Errorf("%w：第 %d 行的商品或 SKU 已不存在", errOrderProfitInput, index+1)
		}
		unitCost := decimal(cost.Float64)
		if profile.FreightRate != nil {
			if unitsPerCarton <= 0 {
				return fmt.Errorf("%w：请检查第 %d 行 SKU 的装箱数", errOrderProfitInput, index+1)
			}
			var carton dimensions
			if err := json.Unmarshal(cartonJSON, &carton); err != nil {
				return err
			}
			unitCost.Add(unitCost, unitFreightCNY(unitsPerCarton, cartonVolume(carton), *profile.FreightRate))
			unitCost.Add(unitCost, decimal(profile.FixedFee))
		}
		subtotal := new(big.Rat).Mul(unitCost, big.NewRat(int64(item.Quantity), 1))
		totalCost.Add(totalCost, subtotal)
		result.Items = append(result.Items, orderProfitLine{
			UnitCostCNY: floatValue(unitCost),
			SubtotalCNY: floatValue(subtotal),
			Display: orderProfitLineDisplay{
				UnitCostCNY: unitCost.FloatString(8),
				SubtotalCNY: subtotal.FloatString(2),
			},
		})
		return nil
	})
	if err != nil {
		return orderProfitResult{}, err
	}
	profit := new(big.Rat).Sub(received, totalCost)
	result.TotalCostCNY = floatValue(totalCost)
	result.ProfitCNY = floatValue(profit)
	result.Display = orderProfitDisplay{
		ReceivedCNY:  received.FloatString(2),
		TotalCostCNY: totalCost.FloatString(2),
		ProfitCNY:    profit.FloatString(2),
	}
	return result, tx.Commit()
}

func (data *store) calculateOrderProfit(ctx *gin.Context) {
	for _, name := range []string{"skuNumber", "revision"} {
		if _, present := ctx.GetQuery(name); present {
			badRequest(ctx, fmt.Errorf("请在 JSON 的订单明细中提供 %s", name))
			return
		}
	}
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
