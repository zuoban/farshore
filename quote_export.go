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
	var revision int64
	if values, present := ctx.GetQueryArray("revision"); present {
		var err error
		revision, err = strconv.ParseInt(values[0], 10, 64)
		if len(values) != 1 || err != nil || revision < 1 {
			badRequest(ctx, errors.New("商品版本号无效"))
			return
		}
	}
	item, markets, err := data.quoteInputs(ctx.Request.Context(), id, revision)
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
		"商品编号", "SKU 序号", "商品版本号",
		"单件海运费（CNY）", "单件成本（CNY）", "平台费用（CNY）",
	}); err != nil {
		return
	}
	now := time.Now().UTC()
	// Markets and time are fixed for this export. Keep just the previous
	// set of quotes so memory stays bounded regardless of the SKU count.
	var previous skuQuoteParams
	var quotes []quote
	for index := range item.SKUs {
		if ctx.Request.Context().Err() != nil {
			return
		}
		params := item.quoteParams(index)
		if index == 0 || params != previous {
			quotes = data.quoteSKU(params, markets, now).Quotes
			previous = params
		}
		for _, result := range quotes {
			if err := writer.Write(quoteCSVRow(&item, index, result, now)); err != nil {
				return
			}
		}
	}
	writer.Flush()
	if err := writer.Error(); err != nil {
		_ = ctx.Error(err)
	}
}

func quoteCSVRow(item *product, skuIndex int, result quote, now time.Time) []string {
	entry := &item.SKUs[skuIndex]
	profile, rate := result.Market, result.RateInfo
	var exchange, syncedAt string
	if profile.ExchangeRate != nil {
		exchange = strconv.FormatFloat(*profile.ExchangeRate, 'f', -1, 64)
	}
	if rate.SyncedAt != 0 {
		syncedAt = time.UnixMilli(rate.SyncedAt).UTC().Format(time.RFC3339)
	}
	status := "可报价"
	var display quoteDisplay
	if result.Amounts != nil {
		display = result.Amounts.Display
	} else {
		var issues []string
		if result.PackingPending {
			issues = append(issues, "待配置装箱数")
		}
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
		strconv.FormatFloat(entry.Cost, 'f', -1, 64), display.Price, display.DiscountedPrice,
		display.ProfitCNY, display.ActualMargin, status,
		strconv.FormatInt(item.ID, 10), strconv.Itoa(skuIndex + 1), strconv.FormatInt(item.Revision, 10),
		display.FreightCNY, display.TotalCNY, display.PlatformFeeCNY,
	}
}

func csvText(value string) string {
	first, _ := utf8.DecodeRuneInString(strings.TrimSpace(value))
	if strings.ContainsRune("=+-@＝＋－＠", first) {
		return "'" + value
	}
	return value
}
