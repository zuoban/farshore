package main

import (
	"encoding/csv"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
)

func (data *store) exportProductQuotes(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	item, markets, err := data.quoteInputs(ctx.Request.Context(), id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	if len(markets) == 0 {
		badRequest(ctx, errors.New("请先添加市场平台"))
		return
	}
	ctx.Header("Content-Disposition", fmt.Sprintf(`attachment; filename="farshore-quotes-%d.csv"`, id))
	ctx.Header("Content-Type", "text/csv; charset=utf-8")
	if _, err := ctx.Writer.Write([]byte("\ufeff")); err != nil {
		return
	}
	writer := csv.NewWriter(ctx.Writer)
	writer.UseCRLF = true
	if err := writer.Write([]string{
		"商品", "SKU 编码", "SKU 名称", "市场", "平台", "币种", "汇率（CNY/单位）", "汇率来源",
		"最近成功同步（UTC）", "汇率已过期", "报价时间（UTC）", "采购成本（CNY）",
		"建议标价（市场币种）", "折后售价（市场币种）", "预计利润（CNY）", "折后利润率（%）", "报价状态",
	}); err != nil {
		return
	}
	now := time.Now().UTC()
	for _, entry := range item.SKUs {
		if ctx.Request.Context().Err() != nil {
			return
		}
		for _, result := range data.quoteSKU(item, entry, markets, now).Quotes {
			if err := writer.Write(quoteCSVRow(item, entry, result, now)); err != nil {
				return
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		_ = ctx.Error(err)
	}
}

func quoteCSVRow(item product, entry sku, result quote, now time.Time) []string {
	profile, rate := result.Market, result.RateInfo
	var exchange, syncedAt, price, discounted, profit, margin string
	if profile.ExchangeRate != nil {
		exchange = strconv.FormatFloat(*profile.ExchangeRate, 'f', -1, 64)
	}
	if rate.SyncedAt != 0 {
		syncedAt = time.UnixMilli(rate.SyncedAt).UTC().Format(time.RFC3339)
	}
	status := "可报价"
	if amounts := result.Amounts; amounts != nil {
		price = strconv.FormatFloat(amounts.Price, 'f', profile.Decimals, 64)
		discounted = strconv.FormatFloat(amounts.DiscountedPrice, 'f', profile.Decimals, 64)
		profit = strconv.FormatFloat(amounts.Profit*(*profile.ExchangeRate), 'f', 2, 64)
		margin = strconv.FormatFloat(amounts.ActualMargin, 'f', 2, 64)
	} else {
		var issues []string
		if profile.ExchangeRate == nil {
			issues = append(issues, "待维护汇率")
		}
		if profile.FreightRate == nil {
			issues = append(issues, "待配置海运费")
		}
		if profile.FixedFeePending {
			issues = append(issues, "待折算固定成本")
		}
		status = strings.Join(issues, "、")
	}
	return []string{
		csvText(item.Name), csvText(entry.Code), csvText(entry.Name), csvText(profile.Name), csvText(profile.Platform),
		profile.Currency, exchange, rate.Source, syncedAt, strconv.FormatBool(rate.Stale), now.Format(time.RFC3339),
		strconv.FormatFloat(entry.Cost, 'f', -1, 64), price, discounted, profit, margin, status,
	}
}

func csvText(value string) string {
	first, _ := utf8.DecodeRuneInString(strings.TrimSpace(value))
	if strings.ContainsRune("=+-@＝＋－＠", first) {
		return "'" + value
	}
	return value
}
