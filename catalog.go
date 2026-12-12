package main

import (
	"errors"
	"fmt"
	"math"
	"math/big"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	maxProductNameLen  = 120
	maxSKUs            = 100
	maxImageSize       = 5 << 20
	maxJSONSize        = 256 << 10
	maxProductJSONSize = 1 << 20
	maxProductFormSize = 50 << 20
	maxProductImages   = 48 << 20
)

var currencyCode = regexp.MustCompile(`^[A-Z]{3}$`)

type dimensions struct {
	Length float64 `json:"length"`
	Width  float64 `json:"width"`
	Height float64 `json:"height"`
}

func (size dimensions) valid() bool {
	return positive(size.Length, 100000) && positive(size.Width, 100000) && positive(size.Height, 100000)
}

type logistics struct {
	Weight         float64    `json:"weight"`
	Package        dimensions `json:"package"`
	Carton         dimensions `json:"carton"`
	UnitsPerCarton int        `json:"unitsPerCarton"`
}

func (values logistics) valid() bool {
	return positive(values.Weight, 100000) && values.Package.valid() && values.Carton.valid() &&
		values.UnitsPerCarton >= 1 && values.UnitsPerCarton <= 1000000
}

type logisticsOverrides struct {
	Weight         *float64    `json:"weight,omitempty"`
	Package        *dimensions `json:"package,omitempty"`
	Carton         *dimensions `json:"carton,omitempty"`
	UnitsPerCarton *int        `json:"unitsPerCarton,omitempty"`
}

func (override logisticsOverrides) apply(values logistics) logistics {
	if override.Weight != nil {
		values.Weight = *override.Weight
	}
	if override.Package != nil {
		values.Package = *override.Package
	}
	if override.Carton != nil {
		values.Carton = *override.Carton
	}
	if override.UnitsPerCarton != nil {
		values.UnitsPerCarton = *override.UnitsPerCarton
	}
	return values
}

type sku struct {
	Code      string             `json:"code"`
	Name      string             `json:"name"`
	Cost      float64            `json:"cost"`
	Notes     string             `json:"notes"`
	ImageID   int64              `json:"imageId"`
	Overrides logisticsOverrides `json:"overrides"`
}

// A zero cost is valid, but a missing or null cost must not erase a saved price.
type skuInput struct {
	sku
	Cost *float64 `json:"cost"`
}

var errSKUCount = errors.New("每个商品需要 1–100 个 SKU")

func parseSKUs(rows []skuInput) ([]sku, error) {
	if len(rows) == 0 || len(rows) > maxSKUs {
		return nil, errSKUCount
	}
	entries := make([]sku, len(rows))
	for i := range rows {
		if rows[i].Cost == nil {
			return nil, fmt.Errorf("请填写第 %d 个 SKU 的单件采购成本", i+1)
		}
		entries[i] = rows[i].sku
		entries[i].Cost = *rows[i].Cost
	}
	return entries, nil
}

type category struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

func (item *category) validate() error {
	item.Name = strings.TrimSpace(item.Name)
	if item.Name == "" || !fits(item.Name, 80) {
		return errors.New("请输入有效的分类名称（最多 80 字）")
	}
	return nil
}

type shippingMark struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Text     string `json:"text"`
	Revision int64  `json:"revision,omitempty"` // Only live configurations have a revision.
}

type product struct {
	ID          int64     `json:"id"`
	Name        string    `json:"name"`
	CategoryID  int64     `json:"categoryId"`
	Category    string    `json:"category"`
	Description string    `json:"description"`
	Logistics   logistics `json:"logistics"`
	SKUs        []sku     `json:"skus"`
	Images      []int64   `json:"images"`
	UpdatedAt   int64     `json:"updatedAt"`
	Revision    int64     `json:"revision"`
}

func (item *product) validate() error {
	item.Name = strings.TrimSpace(item.Name)
	item.Category = strings.TrimSpace(item.Category)
	item.Description = strings.TrimSpace(item.Description)
	if item.Name == "" || !fits(item.Name, maxProductNameLen) || !fits(item.Description, 5000) {
		return fmt.Errorf("请输入有效的商品名称（最多 %d 字），并检查描述长度", maxProductNameLen)
	}
	if item.CategoryID < 0 || (item.CategoryID == 0 && !fits(item.Category, 80)) {
		return errors.New("商品分类无效")
	}
	if !item.Logistics.valid() {
		return errors.New("请检查 SPU 的默认重量、尺寸和装箱数")
	}
	if len(item.SKUs) == 0 || len(item.SKUs) > maxSKUs {
		return errSKUCount
	}
	codes := make(map[string]bool, len(item.SKUs))
	for index := range item.SKUs {
		entry := &item.SKUs[index]
		entry.Code = strings.TrimSpace(entry.Code)
		entry.Name = strings.TrimSpace(entry.Name)
		entry.Notes = strings.TrimSpace(entry.Notes)
		code := strings.ToUpper(entry.Code)
		if code == "" || !fits(entry.Code, 80) || codes[code] {
			return fmt.Errorf("第 %d 个 SKU 的编码为空、重复或超长", index+1)
		}
		if entry.Name == "" || !fits(entry.Name, 120) || !fits(entry.Notes, 1000) || !between(entry.Cost, 0, 100000000) {
			return fmt.Errorf("请检查 SKU %s 的名称、备注或单件采购成本", entry.Code)
		}
		if entry.ImageID < 0 || !entry.Overrides.apply(item.Logistics).valid() {
			return fmt.Errorf("请检查 SKU %s 的图片或物流覆盖值", entry.Code)
		}
		codes[code] = true
	}
	return nil
}

type market struct {
	ID              int64    `json:"id"`
	Name            string   `json:"name"`
	Platform        string   `json:"platform"`
	Currency        string   `json:"currency"`
	ExchangeRate    *float64 `json:"exchangeRate"`
	FreightRate     *float64 `json:"freightRate"`
	FeePercent      float64  `json:"feePercent"`
	DiscountPercent float64  `json:"discountPercent"`
	FixedFee        float64  `json:"fixedFee"`
	FixedFeePending bool     `json:"fixedFeePending,omitempty"`
	Margin          float64  `json:"margin"`
	Decimals        int      `json:"decimals"`
	rate            exchangeRate
}

func (profile *market) validate() error {
	return profile.validatePricing(true)
}

func (profile *market) validatePricing(requireFreight bool) error {
	profile.Name = strings.TrimSpace(profile.Name)
	profile.Platform = strings.TrimSpace(profile.Platform)
	profile.Currency = strings.ToUpper(strings.TrimSpace(profile.Currency))
	if profile.Name == "" || profile.Platform == "" || !fits(profile.Name, 80) || !fits(profile.Platform, 80) {
		return errors.New("请输入市场和平台名称（最多 80 字）")
	}
	if !currencyCode.MatchString(profile.Currency) || !between(profile.FixedFee, 0, 1e16) ||
		profile.Decimals < 0 || profile.Decimals > 3 {
		return errors.New("请检查币种、固定成本和金额小数位")
	}
	if (requireFreight && profile.FreightRate == nil) ||
		(profile.FreightRate != nil && !between(*profile.FreightRate, 0, 100000000)) {
		return errors.New("请输入有效的海运费（CNY/m³）")
	}
	if !between(profile.DiscountPercent, 0, 99.99) {
		return errors.New("平台折扣须在 0% 到 99.99% 之间")
	}
	if !between(profile.FeePercent, 0, 99.99) || !between(profile.Margin, 0, 99.99) ||
		profile.feeAndMarginPercent().Cmp(decimal(99.99)) > 0 {
		return errors.New("平台费率和目标利润率须为非负数，合计最多 99.99%")
	}
	return nil
}

// Use the same decimal sum for validation and pricing, including at the 99.99% limit.
func (profile market) feeAndMarginPercent() *big.Rat {
	total := decimal(profile.FeePercent)
	return total.Add(total, decimal(profile.Margin))
}

type quote struct {
	Market         market        `json:"market"`
	Amounts        *quoteAmounts `json:"amounts"`
	RateInfo       quoteRateInfo `json:"rateInfo"`
	PackingPending bool          `json:"packingPending,omitempty"`
}

type quoteAmounts struct {
	FreightCNY      float64 `json:"freightCny"`
	TotalLocal      float64 `json:"totalLocal"`
	Price           float64 `json:"price"`
	DiscountedPrice float64 `json:"discountedPrice"`
	PlatformFee     float64 `json:"platformFee"`
	Profit          float64 `json:"profit"`
	ActualMargin    float64 `json:"actualMargin"`

	Display quoteDisplay `json:"display"`
}

// Keep the decimal strings shared by the pricing table and CSV separate from the numeric API values.
type quoteDisplay struct {
	Price           string `json:"price"`
	DiscountedPrice string `json:"discountedPrice"`
	FreightCNY      string `json:"freightCny"`
	TotalCNY        string `json:"totalCny"`
	PlatformFeeCNY  string `json:"platformFeeCny"`
	ProfitCNY       string `json:"profitCny"`
	ActualMargin    string `json:"actualMargin"`
}

func cartonVolume(carton dimensions) *big.Rat {
	volume := decimal(carton.Length)
	volume.Mul(volume, decimal(carton.Width))
	volume.Mul(volume, decimal(carton.Height))
	return volume.Quo(volume, big.NewRat(1_000_000, 1))
}

func unitFreightCNY(unitsPerCarton int, volume *big.Rat, freightRate float64) *big.Rat {
	freight := new(big.Rat).Mul(volume, decimal(freightRate))
	return freight.Quo(freight, big.NewRat(int64(unitsPerCarton), 1))
}

func calculateQuote(cost float64, unitsPerCarton int, volume *big.Rat, profile market) quote {
	// Legacy SKUs can lack a usable packing count even after applying the product defaults.
	result := quote{Market: profile, PackingPending: unitsPerCarton <= 0}
	if result.PackingPending || profile.FreightRate == nil || profile.ExchangeRate == nil || profile.FixedFeePending {
		return result
	}
	freight := unitFreightCNY(unitsPerCarton, volume, *profile.FreightRate)
	landed := new(big.Rat).Add(decimal(cost), freight)
	landed.Add(landed, decimal(profile.FixedFee))
	rate := decimal(*profile.ExchangeRate)
	total := new(big.Rat).Quo(landed, rate)
	hundred := big.NewRat(100, 1)
	availablePercent := new(big.Rat).Sub(hundred, profile.feeAndMarginPercent())
	unrounded := new(big.Rat).Mul(total, hundred)
	unrounded.Quo(unrounded, availablePercent)
	scale := big.NewInt(int64(math.Pow10(profile.Decimals)))
	minorUnits := new(big.Rat).Mul(unrounded, new(big.Rat).SetInt(scale))
	// Round up the sale target before deriving a list price that covers it.
	minimumSaleUnits := ceilMinorUnits(minorUnits)
	retainedFraction := new(big.Rat).Sub(hundred, decimal(profile.DiscountPercent))
	retainedFraction.Quo(retainedFraction, hundred)
	listUnits := ceilMinorUnits(new(big.Rat).Quo(new(big.Rat).SetInt(minimumSaleUnits), retainedFraction))
	price := new(big.Rat).SetFrac(listUnits, scale)
	saleUnits := new(big.Rat).Mul(new(big.Rat).SetInt(listUnits), retainedFraction)
	saleUnits.Add(saleUnits, big.NewRat(1, 2))
	roundedSaleUnits := new(big.Int).Quo(saleUnits.Num(), saleUnits.Denom())
	discountedPrice := new(big.Rat).SetFrac(roundedSaleUnits, scale)
	fee := new(big.Rat).Mul(discountedPrice, decimal(profile.FeePercent))
	fee.Quo(fee, hundred)
	profit := new(big.Rat).Sub(discountedPrice, total)
	profit.Sub(profit, fee)
	margin := new(big.Rat)
	if discountedPrice.Sign() > 0 {
		margin.Quo(profit, discountedPrice)
		margin.Mul(margin, hundred)
	}
	var cny big.Rat
	result.Amounts = &quoteAmounts{
		FreightCNY: floatValue(freight), TotalLocal: floatValue(total), Price: floatValue(price),
		DiscountedPrice: floatValue(discountedPrice),
		PlatformFee:     floatValue(fee), Profit: floatValue(profit), ActualMargin: floatValue(margin),
		Display: quoteDisplay{
			Price:           price.FloatString(profile.Decimals),
			DiscountedPrice: discountedPrice.FloatString(profile.Decimals),
			FreightCNY:      freight.FloatString(8),
			TotalCNY:        landed.FloatString(2),
			PlatformFeeCNY:  cny.Mul(fee, rate).FloatString(2),
			ProfitCNY:       cny.Mul(profit, rate).FloatString(2),
			ActualMargin:    margin.FloatString(2),
		},
	}
	return result
}

func ceilMinorUnits(units *big.Rat) *big.Int {
	whole, remainder := new(big.Int), new(big.Int)
	whole.QuoRem(units.Num(), units.Denom(), remainder)
	if remainder.Sign() > 0 {
		whole.Add(whole, big.NewInt(1))
	}
	return whole
}

func decimal(value float64) *big.Rat {
	number, _ := new(big.Rat).SetString(strconv.FormatFloat(value, 'f', -1, 64))
	return number
}

func floatValue(value *big.Rat) float64 {
	number, _ := value.Float64()
	return number
}

func fits(value string, length int) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) <= length
}

func between(value, minimum, maximum float64) bool {
	return value >= minimum && value <= maximum
}

func positive(value, maximum float64) bool {
	return value > 0 && value <= maximum
}
