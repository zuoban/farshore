package main

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const skuSchema = `
CREATE TABLE IF NOT EXISTS skus (
	product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	code TEXT NOT NULL,
	name TEXT NOT NULL,
	cost REAL NOT NULL,
	notes TEXT NOT NULL,
	image_id INTEGER REFERENCES images(id),
	overrides TEXT NOT NULL DEFAULT '{}',
	PRIMARY KEY (product_id, position)
);`

const marketSchema = `
CREATE TABLE IF NOT EXISTS markets (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	platform TEXT NOT NULL,
	currency TEXT NOT NULL REFERENCES exchange_rates(currency),
	freight_rate REAL CHECK (freight_rate BETWEEN 0 AND 100000000),
	fee_percent REAL NOT NULL,
	discount_percent REAL NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 99.99),
	fixed_fee REAL NOT NULL,
	fixed_fee_pending INTEGER NOT NULL DEFAULT 0,
	margin REAL NOT NULL,
	decimals INTEGER NOT NULL
);`

const schema = `
CREATE TABLE IF NOT EXISTS workspace AS SELECT lower(hex(randomblob(16))) AS id;
CREATE TABLE IF NOT EXISTS categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE
);
CREATE TABLE IF NOT EXISTS products (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	category_id INTEGER REFERENCES categories(id),
	description TEXT NOT NULL,
	logistics TEXT NOT NULL DEFAULT '{}',
	updated_at INTEGER NOT NULL,
	revision INTEGER NOT NULL DEFAULT 1
);
CREATE TABLE IF NOT EXISTS images (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
	position INTEGER NOT NULL,
	media_type TEXT NOT NULL,
	content BLOB NOT NULL
);
CREATE INDEX IF NOT EXISTS images_by_product ON images(product_id, position);
CREATE TABLE IF NOT EXISTS exchange_rates (
	currency TEXT PRIMARY KEY NOT NULL,
	manual_rate REAL CHECK (manual_rate BETWEEN 0.00000001 AND 100000000),
	auto_sync INTEGER NOT NULL,
	synced_rate REAL CHECK (synced_rate BETWEEN 0.00000001 AND 100000000),
	synced_at INTEGER NOT NULL DEFAULT 0,
	attempted_at INTEGER NOT NULL DEFAULT 0
);
INSERT OR IGNORE INTO exchange_rates(currency, manual_rate, auto_sync) VALUES ('CNY', 1, 0);
CREATE TABLE IF NOT EXISTS mcp_credentials (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	token_digest BLOB NOT NULL CHECK (length(token_digest) = 32)
);
CREATE TABLE IF NOT EXISTS shipping_marks (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL UNIQUE,
	text TEXT NOT NULL,
	revision INTEGER NOT NULL DEFAULT 1
);
` + marketSchema + skuSchema + purchaseOrderSchema

const skuImagePosition = -2

var errInvalidImages = errors.New("图片不属于当前商品或已被移除，请刷新商品后重试")
var errMissingExchangeRate = errors.New("请先在「汇率」页面添加该币种")
var errMissingCategory = errors.New("分类不存在，请在「商品分类」中确认后重试")
var errDuplicateCategory = errors.New("该分类名称已存在")
var errDuplicateShippingMark = errors.New("该唛头名称已存在")
var errCategoryInUse = errors.New("请先为关联商品更换或清除分类，再删除此分类")
var errProductConflict = errors.New("服务器上的商品已更新，请检查最新版本")

type upload struct {
	mediaType string
	content   []byte
}

type productImageChanges struct {
	cover        *upload
	skus         map[int]upload
	sourceID     int64
	archiveImage func(int64) (upload, error) // resolves a package-local reference, never a database ID
}

type store struct {
	db              *sql.DB
	workspaceID     string
	quoteRateMaxAge time.Duration
}

func init() {
	// SQLite's built-in lower() only handles ASCII. Match the Unicode mapping used for search terms.
	sqlite.MustRegisterDeterministicScalarFunction("farshore_lower", 1, func(_ *sqlite.FunctionContext, args []driver.Value) (driver.Value, error) {
		text, ok := args[0].(string)
		if !ok {
			return nil, nil
		}
		return strings.ToLower(text), nil
	})
}

func openStore(path string) (*store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(absolute), 0700); err != nil {
		return nil, err
	}
	file, err := os.OpenFile(absolute, os.O_CREATE|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: filepath.ToSlash(absolute), RawQuery: "_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if err := initializeStore(db); err != nil {
		db.Close()
		return nil, err
	}
	data := &store{db: db, quoteRateMaxAge: defaultQuoteRateMaxAge}
	if err := db.QueryRow(`SELECT id FROM workspace`).Scan(&data.workspaceID); err != nil {
		db.Close()
		return nil, err
	}
	return data, nil
}

func initializeStore(db *sql.DB) error {
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(schema); err != nil {
		return err
	}
	var legacyShippingMark, shippingMarkRevision, purchasePacking, purchaseSKUNotes, purchaseCarton bool
	var marketFreight, marketDiscount, marketFixedFeeCNY, legacyMarketRate, legacyAutoRate, legacyProductFreight, productLogistics, legacySKUs, legacyCategory, productRevision, purchaseProductID bool
	if err := tx.QueryRow(`SELECT
		EXISTS(SELECT 1 FROM pragma_table_info('markets') WHERE name = 'freight_rate'),
		EXISTS(SELECT 1 FROM pragma_table_info('markets') WHERE name = 'discount_percent'),
		EXISTS(SELECT 1 FROM pragma_table_info('markets') WHERE name = 'fixed_fee_pending'),
		EXISTS(SELECT 1 FROM pragma_table_info('markets') WHERE name = 'exchange_rate'),
		EXISTS(SELECT 1 FROM pragma_table_info('markets') WHERE name = 'auto_exchange_rate'),
		EXISTS(SELECT 1 FROM pragma_table_info('products') WHERE name = 'freight_rate'),
		EXISTS(SELECT 1 FROM pragma_table_info('products') WHERE name = 'logistics'),
		EXISTS(SELECT 1 FROM pragma_table_info('skus') WHERE name = 'variant'),
		EXISTS(SELECT 1 FROM pragma_table_info('products') WHERE name = 'category'),
		EXISTS(SELECT 1 FROM pragma_table_info('products') WHERE name = 'revision'),
		EXISTS(SELECT 1 FROM pragma_table_info('purchase_order_lines') WHERE name = 'product_id'),
		EXISTS(SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'shipping_mark'),
		EXISTS(SELECT 1 FROM pragma_table_info('shipping_marks') WHERE name = 'revision'),
		EXISTS(SELECT 1 FROM pragma_table_info('purchase_order_lines') WHERE name = 'units_per_carton'),
		EXISTS(SELECT 1 FROM pragma_table_info('purchase_order_lines') WHERE name = 'sku_notes'),
		EXISTS(SELECT 1 FROM pragma_table_info('purchase_order_lines') WHERE name = 'carton')`).
		Scan(&marketFreight, &marketDiscount, &marketFixedFeeCNY, &legacyMarketRate, &legacyAutoRate, &legacyProductFreight,
			&productLogistics, &legacySKUs, &legacyCategory, &productRevision, &purchaseProductID, &legacyShippingMark,
			&shippingMarkRevision, &purchasePacking, &purchaseSKUNotes, &purchaseCarton); err != nil {
		return err
	}
	if !shippingMarkRevision {
		if _, err := tx.Exec(`ALTER TABLE shipping_marks ADD COLUMN revision INTEGER NOT NULL DEFAULT 1`); err != nil {
			return err
		}
	}
	if legacyShippingMark {
		if _, err := tx.Exec(`INSERT INTO shipping_marks(name, text)
			SELECT '原有唛头', text FROM shipping_mark WHERE text <> '';
			DROP TABLE shipping_mark;`); err != nil {
			return err
		}
	}
	if !purchaseProductID {
		if _, err := tx.Exec(`ALTER TABLE purchase_order_lines ADD COLUMN product_id INTEGER`); err != nil {
			return err
		}
	}
	if !marketFreight {
		if _, err := tx.Exec(`ALTER TABLE markets ADD COLUMN freight_rate REAL CHECK (freight_rate BETWEEN 0 AND 100000000)`); err != nil {
			return err
		}
	}
	if legacyMarketRate {
		if err := migrateMarketRates(tx, legacyAutoRate); err != nil {
			return err
		}
	}
	if !legacyMarketRate && !marketDiscount {
		if _, err := tx.Exec(`ALTER TABLE markets ADD COLUMN discount_percent REAL NOT NULL DEFAULT 0 CHECK (discount_percent BETWEEN 0 AND 99.99)`); err != nil {
			return err
		}
	}
	if !legacyMarketRate && !marketFixedFeeCNY {
		if _, err := tx.Exec(`ALTER TABLE markets ADD COLUMN fixed_fee_pending INTEGER NOT NULL DEFAULT 0;
			UPDATE markets SET fixed_fee_pending=1 WHERE fixed_fee <> 0 AND currency <> 'CNY';`); err != nil {
			return err
		}
	}
	if err := convertPendingFixedFees(context.Background(), tx); err != nil {
		return err
	}
	if legacyProductFreight {
		if _, err := tx.Exec(`
			CREATE TABLE legacy_product_freight_rates (
				product_id INTEGER PRIMARY KEY REFERENCES products(id) ON DELETE CASCADE,
				freight_rate REAL NOT NULL
			);
			INSERT INTO legacy_product_freight_rates SELECT id, freight_rate FROM products;
			UPDATE markets SET freight_rate = (
				SELECT MIN(freight_rate) FROM products HAVING MIN(freight_rate) = MAX(freight_rate)
			) WHERE freight_rate IS NULL;
			ALTER TABLE products DROP COLUMN freight_rate;
		`); err != nil {
			return err
		}
	}
	if !productLogistics {
		if _, err := tx.Exec(`ALTER TABLE products ADD COLUMN logistics TEXT NOT NULL DEFAULT '{}'`); err != nil {
			return err
		}
	}
	if legacySKUs {
		if err := migrateSKUs(tx); err != nil {
			return err
		}
	}
	if legacyCategory {
		if _, err := tx.Exec(`
			ALTER TABLE products ADD COLUMN category_id INTEGER REFERENCES categories(id);
			INSERT INTO categories(name)
				SELECT DISTINCT trim(category) FROM products WHERE trim(category) <> '' ORDER BY 1;
			UPDATE products SET category_id = (SELECT id FROM categories WHERE name = trim(products.category))
				WHERE trim(category) <> '';
			ALTER TABLE products DROP COLUMN category;
		`); err != nil {
			return err
		}
	}
	if !productRevision {
		if _, err := tx.Exec(`ALTER TABLE products ADD COLUMN revision INTEGER NOT NULL DEFAULT 1`); err != nil {
			return err
		}
	}
	const purchaseSKUMatch = ` FROM skus s JOIN products p ON p.id=s.product_id
		WHERE s.code=line.sku_code AND (p.id=line.product_id OR
			(line.product_id IS NULL AND p.name=line.product_name AND s.name=line.sku_name))
		HAVING COUNT(*)=1`
	if !purchaseSKUNotes {
		if _, err := tx.Exec(`ALTER TABLE purchase_order_lines ADD COLUMN sku_notes TEXT NOT NULL DEFAULT '';
			UPDATE purchase_order_lines AS line SET sku_notes=COALESCE((
				SELECT MAX(s.notes)` + purchaseSKUMatch + `
			), '');`); err != nil {
			return err
		}
	}
	if !purchasePacking {
		if _, err := tx.Exec(`ALTER TABLE purchase_order_lines ADD COLUMN units_per_carton INTEGER NOT NULL DEFAULT 0;
			UPDATE purchase_order_lines AS line SET units_per_carton=COALESCE((
				SELECT MAX(` + skuUnitsPerCartonSQL + `)` + purchaseSKUMatch + `
			), 0);`); err != nil {
			return err
		}
	}
	if !purchaseCarton {
		if _, err := tx.Exec(`ALTER TABLE purchase_order_lines ADD COLUMN carton TEXT NOT NULL DEFAULT '{}';
			UPDATE purchase_order_lines AS line SET carton=COALESCE((
				SELECT MAX(` + skuCartonSQL + `)` + purchaseSKUMatch + `
			), '{}');`); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(`
		CREATE INDEX IF NOT EXISTS products_by_category ON products(category_id);
		CREATE INDEX IF NOT EXISTS products_by_name ON products(name);
		CREATE INDEX IF NOT EXISTS products_by_updated ON products(updated_at DESC, id DESC);
		CREATE INDEX IF NOT EXISTS skus_by_product_code ON skus(product_id, code, position);
		WITH ranked_gallery AS (
			SELECT id, ROW_NUMBER() OVER (PARTITION BY product_id ORDER BY position, id) AS image_rank
			FROM images WHERE position >= 0
		)
		UPDATE images SET position=-3 WHERE id IN (SELECT id FROM ranked_gallery WHERE image_rank > 1);
		CREATE UNIQUE INDEX IF NOT EXISTS images_one_cover ON images(product_id) WHERE position >= 0;
	`); err != nil {
		return err
	}
	return tx.Commit()
}

func migrateMarketRates(tx *sql.Tx, legacyAutoRate bool) error {
	if !legacyAutoRate {
		if _, err := tx.Exec(`ALTER TABLE markets ADD COLUMN auto_exchange_rate INTEGER NOT NULL DEFAULT 0`); err != nil {
			return err
		}
	}
	_, err := tx.Exec(`
		CREATE TABLE legacy_market_exchange_rates (
			market_id INTEGER PRIMARY KEY,
			currency TEXT NOT NULL,
			exchange_rate REAL NOT NULL,
			auto_exchange_rate INTEGER NOT NULL
		);
		INSERT INTO legacy_market_exchange_rates SELECT id, currency, exchange_rate, auto_exchange_rate FROM markets;
		INSERT OR IGNORE INTO exchange_rates(currency, manual_rate, auto_sync)
			SELECT currency, exchange_rate, 1 FROM markets
			WHERE id IN (SELECT MIN(id) FROM markets GROUP BY currency);
		ALTER TABLE markets RENAME TO markets_before_exchange_rates;
	` + marketSchema + `
		INSERT INTO markets(id, name, platform, currency, freight_rate, fee_percent, fixed_fee, fixed_fee_pending, margin, decimals)
			SELECT id, name, platform, currency, freight_rate, fee_percent, fixed_fee,
				fixed_fee <> 0 AND currency <> 'CNY', margin, decimals
			FROM markets_before_exchange_rates;
		UPDATE sqlite_sequence SET seq=MAX(seq, COALESCE(
			(SELECT seq FROM sqlite_sequence WHERE name='markets_before_exchange_rates'), 0
		)) WHERE name='markets';
		DROP TABLE markets_before_exchange_rates;
	`)
	return err
}

func migrateSKUs(tx *sql.Tx) error {
	if _, err := tx.Exec(`ALTER TABLE skus RENAME TO legacy_skus;` + skuSchema); err != nil {
		return err
	}
	rows, err := tx.Query(`SELECT product_id, position, code, COALESCE(NULLIF(variant, ''), code), cost,
		weight, package_length, package_width, package_height, carton_length, carton_width, carton_height, units_per_carton
		FROM legacy_skus ORDER BY product_id, position`)
	if err != nil {
		return err
	}
	defer rows.Close()

	var currentProduct *int64
	var defaults logistics
	for rows.Next() {
		var productID int64
		var position int
		var entry sku
		var values logistics
		if err := rows.Scan(&productID, &position, &entry.Code, &entry.Name, &entry.Cost, &values.Weight,
			&values.Package.Length, &values.Package.Width, &values.Package.Height,
			&values.Carton.Length, &values.Carton.Width, &values.Carton.Height, &values.UnitsPerCarton); err != nil {
			return err
		}
		if currentProduct == nil || productID != *currentProduct {
			currentProduct = &productID
			defaults = values
			encoded, err := json.Marshal(defaults)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(`UPDATE products SET logistics=? WHERE id=?`, string(encoded), productID); err != nil {
				return err
			}
		}
		if values.Weight != defaults.Weight {
			entry.Overrides.Weight = &values.Weight
		}
		if values.Package != defaults.Package {
			entry.Overrides.Package = &values.Package
		}
		if values.Carton != defaults.Carton {
			entry.Overrides.Carton = &values.Carton
		}
		if values.UnitsPerCarton != defaults.UnitsPerCarton {
			entry.Overrides.UnitsPerCarton = &values.UnitsPerCarton
		}
		encoded, err := json.Marshal(entry.Overrides)
		if err != nil {
			return err
		}
		if _, err := tx.Exec(`INSERT INTO skus(product_id, position, code, name, cost, notes, overrides)
			VALUES (?, ?, ?, ?, ?, '', ?)`, productID, position, entry.Code, entry.Name, entry.Cost, string(encoded)); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	_, err = tx.Exec(`DROP TABLE legacy_skus`)
	return err
}

func (data *store) products(ctx context.Context, id int64) ([]product, error) {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	items, err := readProducts(ctx, tx, id)
	if err != nil {
		return nil, err
	}
	return items, tx.Commit()
}

const skuUnitsPerCartonSQL = `COALESCE(json_extract(s.overrides, '$.unitsPerCarton'), json_extract(p.logistics, '$.unitsPerCarton'), 0)`

const skuCartonSQL = `COALESCE(
	CASE WHEN json_type(s.overrides, '$.carton')='object' THEN json_extract(s.overrides, '$.carton') END,
	CASE WHEN json_type(p.logistics, '$.carton')='object' THEN json_extract(p.logistics, '$.carton') END,
	'{}')`

type skuListItem struct {
	Code           string  `json:"code"`
	Name           string  `json:"name"`
	Cost           float64 `json:"cost"`
	UnitsPerCarton int     `json:"unitsPerCarton"`
}

type productListItem struct {
	ID         int64         `json:"id"`
	Name       string        `json:"name"`
	CategoryID int64         `json:"categoryId"`
	Category   string        `json:"category"`
	UpdatedAt  int64         `json:"updatedAt"`
	Revision   int64         `json:"revision"`
	CoverID    int64         `json:"coverId"`
	SKUs       []skuListItem `json:"skus"`
}

func (data *store) productList(ctx context.Context) ([]productListItem, error) {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	items := make([]productListItem, 0)
	positions := make(map[int64]int)
	if err := eachRow(ctx, tx, `SELECT p.id, p.name, COALESCE(p.category_id, 0), COALESCE(c.name, ''), p.updated_at, p.revision,
		COALESCE((SELECT id FROM images WHERE product_id=p.id AND position >= 0), 0)
		FROM products p LEFT JOIN categories c ON c.id=p.category_id ORDER BY p.updated_at DESC, p.id DESC`, nil, func(rows *sql.Rows) error {
		item := productListItem{SKUs: []skuListItem{}}
		if err := rows.Scan(&item.ID, &item.Name, &item.CategoryID, &item.Category, &item.UpdatedAt, &item.Revision, &item.CoverID); err != nil {
			return err
		}
		positions[item.ID] = len(items)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}
	// Scan costs directly. SQLite's JSON formatting can round them across a purchase price boundary.
	if err := eachRow(ctx, tx, `SELECT s.product_id, s.code, s.name, s.cost, `+skuUnitsPerCartonSQL+`
		FROM skus s JOIN products p ON p.id=s.product_id ORDER BY s.product_id, s.position`, nil, func(rows *sql.Rows) error {
		var productID int64
		var entry skuListItem
		if err := rows.Scan(&productID, &entry.Code, &entry.Name, &entry.Cost, &entry.UnitsPerCarton); err != nil {
			return err
		}
		position := positions[productID]
		items[position].SKUs = append(items[position].SKUs, entry)
		return nil
	}); err != nil {
		return nil, err
	}
	return items, tx.Commit()
}

type skuQuotes struct {
	Revision       int64   `json:"revision"`
	CartonCBM      float64 `json:"cartonCbm"`
	UnitsPerCarton int     `json:"unitsPerCarton"`
	PurchaseCost   float64 `json:"purchaseCost"`
	Quotes         []quote `json:"quotes"`
}

type quoteSelection struct {
	code     string
	number   int // One-based within a saved product. Zero keeps the first exact code match.
	revision int64
}

func (data *store) quotesForSKU(ctx context.Context, id int64, selection quoteSelection) (skuQuotes, error) {
	item, profiles, err := data.quoteInputs(ctx, id, selection.revision)
	if err != nil {
		return skuQuotes{}, err
	}
	for i := range item.SKUs {
		if item.SKUs[i].Code == selection.code && (selection.number == 0 || selection.number == i+1) {
			return data.quoteSKU(item.quoteParams(i), profiles, time.Now()), nil
		}
	}
	return skuQuotes{}, sql.ErrNoRows
}

func (data *store) quoteInputs(ctx context.Context, id, revision int64) (product, []market, error) {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return product{}, nil, err
	}
	defer tx.Rollback()
	items, err := readProducts(ctx, tx, id)
	if err != nil {
		return product{}, nil, err
	}
	if len(items) == 0 {
		return product{}, nil, sql.ErrNoRows
	}
	if revision != 0 && revision != items[0].Revision {
		return product{}, nil, errProductConflict
	}
	profiles, err := readMarkets(ctx, tx, 0)
	if err != nil {
		return product{}, nil, err
	}
	return items[0], profiles, tx.Commit()
}

// Only effective values affect pricing. Two SKUs may inherit or override
// the same packing even when their codes and names differ.
type skuQuoteParams struct {
	revision       int64
	cost           float64
	carton         dimensions
	unitsPerCarton int
}

func (item *product) quoteParams(index int) skuQuoteParams {
	entry := &item.SKUs[index]
	packing := entry.Overrides.apply(item.Logistics)
	return skuQuoteParams{
		revision: item.Revision, cost: entry.Cost,
		carton: packing.Carton, unitsPerCarton: packing.UnitsPerCarton,
	}
}

func (data *store) quoteSKU(params skuQuoteParams, profiles []market, now time.Time) skuQuotes {
	volume := cartonVolume(params.carton)
	quotes := make([]quote, 0, len(profiles))
	for _, profile := range profiles {
		result := calculateQuote(params.cost, params.unitsPerCarton, volume, profile)
		result.RateInfo = profile.rate.quoteInfo(profile.ExchangeRate, now, data.quoteRateMaxAge)
		quotes = append(quotes, result)
	}
	return skuQuotes{
		Revision:       params.revision,
		CartonCBM:      floatValue(volume),
		UnitsPerCarton: params.unitsPerCarton,
		PurchaseCost:   params.cost,
		Quotes:         quotes,
	}
}

func readProducts(ctx context.Context, tx *sql.Tx, id int64) ([]product, error) {
	items := make([]product, 0)
	positions := make(map[int64]int)
	productFilter, skuFilter, imageFilter := "", "", "WHERE position >= 0"
	var args []any
	if id != 0 {
		productFilter, skuFilter, imageFilter = "WHERE products.id = ?", "WHERE product_id = ?", "WHERE product_id = ? AND position >= 0"
		args = []any{id}
	}
	if err := eachRow(ctx, tx, `SELECT products.id, products.name, COALESCE(category_id, 0), COALESCE(categories.name, ''),
		description, logistics, updated_at, revision FROM products LEFT JOIN categories ON categories.id=category_id `+
		productFilter+` ORDER BY updated_at DESC, products.id DESC`, args, func(rows *sql.Rows) error {
		item := product{SKUs: []sku{}, Images: []int64{}}
		var encoded string
		if err := rows.Scan(&item.ID, &item.Name, &item.CategoryID, &item.Category, &item.Description, &encoded, &item.UpdatedAt, &item.Revision); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(encoded), &item.Logistics); err != nil {
			return err
		}
		positions[item.ID] = len(items)
		items = append(items, item)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := eachRow(ctx, tx, `SELECT product_id, code, name, cost, notes, COALESCE(image_id, 0), overrides
		FROM skus `+skuFilter+` ORDER BY product_id, position`, args, func(rows *sql.Rows) error {
		var productID int64
		var entry sku
		var encoded string
		if err := rows.Scan(&productID, &entry.Code, &entry.Name, &entry.Cost, &entry.Notes, &entry.ImageID, &encoded); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(encoded), &entry.Overrides); err != nil {
			return err
		}
		position := positions[productID]
		items[position].SKUs = append(items[position].SKUs, entry)
		return nil
	}); err != nil {
		return nil, err
	}
	if err := eachRow(ctx, tx, `SELECT product_id, id FROM images `+imageFilter+` ORDER BY product_id, position`, args, func(rows *sql.Rows) error {
		var productID, imageID int64
		if err := rows.Scan(&productID, &imageID); err != nil {
			return err
		}
		position := positions[productID]
		items[position].Images = append(items[position].Images, imageID)
		return nil
	}); err != nil {
		return nil, err
	}
	return items, nil
}

func eachRow(ctx context.Context, tx *sql.Tx, query string, args []any, scan func(*sql.Rows) error) error {
	rows, err := tx.QueryContext(ctx, query, args...)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		if err := scan(rows); err != nil {
			return err
		}
	}
	return rows.Err()
}

func (data *store) saveProduct(ctx context.Context, item *product, cover *upload, skuUploads map[int]upload) error {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := writeProduct(ctx, tx, item, productImageChanges{cover: cover, skus: skuUploads}); err != nil {
		return err
	}
	return tx.Commit()
}

func (data *store) duplicateProduct(ctx context.Context, sourceID int64) (product, error) {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return product{}, err
	}
	defer tx.Rollback()
	items, err := readProducts(ctx, tx, sourceID)
	if err != nil {
		return product{}, err
	}
	if len(items) == 0 {
		return product{}, sql.ErrNoRows
	}
	item := items[0]
	item.ID = 0
	item.Name, err = productCopyName(ctx, tx, item.Name, item.CategoryID)
	if err != nil {
		return product{}, err
	}
	if err := writeProduct(ctx, tx, &item, productImageChanges{sourceID: sourceID}); err != nil {
		return product{}, err
	}
	return item, tx.Commit()
}

// ZIP imports match by category and name. An uncategorized product has a NULL category_id.
func productCopyName(ctx context.Context, tx *sql.Tx, name string, categoryID int64) (string, error) {
	base := []rune(name)
	for n := 1; ; n++ {
		suffix := "（副本）"
		if n > 1 {
			suffix = "（副本 " + strconv.Itoa(n) + "）"
		}
		limit := maxProductNameLen - len([]rune(suffix))
		candidate := string(base[:min(len(base), limit)]) + suffix
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS(
			SELECT 1 FROM products WHERE name=? AND category_id IS NULLIF(?, 0)
		)`, candidate, categoryID).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return candidate, nil
		}
	}
}

func writeProduct(ctx context.Context, tx *sql.Tx, item *product, images productImageChanges) error {
	var err error
	switch {
	case item.CategoryID != 0:
		err = tx.QueryRowContext(ctx, `SELECT name FROM categories WHERE id=?`, item.CategoryID).Scan(&item.Category)
	case item.Category != "":
		err = tx.QueryRowContext(ctx, `SELECT id FROM categories WHERE name=?`, item.Category).Scan(&item.CategoryID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return errMissingCategory
	}
	if err != nil {
		return err
	}
	defaults, err := json.Marshal(item.Logistics)
	if err != nil {
		return err
	}
	item.UpdatedAt = time.Now().UnixMilli()
	if item.ID == 0 {
		if err := tx.QueryRowContext(ctx, `INSERT INTO products(name, category_id, description, logistics, updated_at)
			VALUES (?, NULLIF(?, 0), ?, ?, ?) RETURNING id, revision`, item.Name, item.CategoryID, item.Description, string(defaults), item.UpdatedAt).
			Scan(&item.ID, &item.Revision); err != nil {
			return err
		}
	} else {
		err := tx.QueryRowContext(ctx, `UPDATE products SET name=?, category_id=NULLIF(?, 0), description=?, logistics=?,
			updated_at=?, revision=revision+1 WHERE id=? AND revision=? RETURNING revision`,
			item.Name, item.CategoryID, item.Description, string(defaults), item.UpdatedAt, item.ID, item.Revision).Scan(&item.Revision)
		if err != nil {
			return productWriteError(ctx, tx, item.ID, err)
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM skus WHERE product_id=?`, item.ID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE images SET position=-1 WHERE product_id=? AND (position >= 0 OR position=?)`,
		item.ID, skuImagePosition); err != nil {
		return err
	}
	if images.cover != nil {
		imageID, err := saveImage(ctx, tx, item.ID, 0, *images.cover)
		if err != nil {
			return err
		}
		item.Images = []int64{imageID}
	} else if len(item.Images) > 0 {
		item.Images[0], err = images.writeReference(ctx, tx, item.ID, item.Images[0], 0)
		if err != nil {
			return err
		}
	}
	for position := range item.SKUs {
		entry := &item.SKUs[position]
		if file, exists := images.skus[position]; exists {
			entry.ImageID, err = saveImage(ctx, tx, item.ID, skuImagePosition, file)
		} else if entry.ImageID != 0 {
			entry.ImageID, err = images.writeReference(ctx, tx, item.ID, entry.ImageID, skuImagePosition)
		}
		if err != nil {
			return err
		}
		overrides, err := json.Marshal(entry.Overrides)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO skus(product_id, position, code, name, cost, notes, image_id, overrides)
			VALUES (?, ?, ?, ?, ?, ?, NULLIF(?, 0), ?)`,
			item.ID, position, entry.Code, entry.Name, entry.Cost, entry.Notes, entry.ImageID, string(overrides)); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM images WHERE product_id=? AND position=-1`, item.ID); err != nil {
		return err
	}
	return nil
}

func (data *store) removeProduct(ctx context.Context, id, revision int64) error {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := changed(tx.ExecContext(ctx, `DELETE FROM products WHERE id=? AND revision=?`, id, revision)); err != nil {
		return productWriteError(ctx, tx, id, err)
	}
	return tx.Commit()
}

func productWriteError(ctx context.Context, tx *sql.Tx, id int64, err error) error {
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT 1 FROM products WHERE id=?`, id).Scan(&exists); err != nil {
		return err
	}
	return errProductConflict
}

func (images productImageChanges) writeReference(ctx context.Context, tx *sql.Tx, productID, imageID int64, position int) (int64, error) {
	if images.archiveImage != nil {
		file, err := images.archiveImage(imageID)
		if err != nil {
			return 0, err
		}
		return saveImage(ctx, tx, productID, position, file)
	}
	var err error
	if images.sourceID == 0 {
		err = changed(tx.ExecContext(ctx, `UPDATE images SET position=? WHERE product_id=? AND id=? AND position=-1`, position, productID, imageID))
	} else {
		err = tx.QueryRowContext(ctx, `INSERT INTO images (product_id, position, media_type, content)
			SELECT ?, ?, media_type, content FROM images WHERE product_id=? AND id=?
			RETURNING id`, productID, position, images.sourceID, imageID).Scan(&imageID)
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, errInvalidImages
	}
	return imageID, err
}

func saveImage(ctx context.Context, tx *sql.Tx, productID int64, position int, file upload) (int64, error) {
	result, err := tx.ExecContext(ctx, `INSERT INTO images(product_id, position, media_type, content) VALUES (?, ?, ?, ?)`,
		productID, position, file.mediaType, file.content)
	if err != nil {
		return 0, err
	}
	return result.LastInsertId()
}

func (data *store) shippingMarks(ctx context.Context) ([]shippingMark, error) {
	rows, err := data.db.QueryContext(ctx, `SELECT id, name, text, revision FROM shipping_marks ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]shippingMark, 0)
	for rows.Next() {
		var item shippingMark
		if err := rows.Scan(&item.ID, &item.Name, &item.Text, &item.Revision); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (data *store) saveShippingMark(ctx context.Context, item *shippingMark) error {
	var err error
	if item.ID == 0 {
		err = data.db.QueryRowContext(ctx, `INSERT INTO shipping_marks(name, text) VALUES (?, ?) RETURNING id, revision`,
			item.Name, item.Text).Scan(&item.ID, &item.Revision)
	} else {
		err = data.db.QueryRowContext(ctx, `UPDATE shipping_marks SET name=?1, text=?2,
			revision=revision+(name<>?1 OR text<>?2) WHERE id=?3 AND (?4=0 OR revision=?4) RETURNING revision`,
			item.Name, item.Text, item.ID, item.Revision).Scan(&item.Revision)
	}
	var constraint *sqlite.Error
	if errors.As(err, &constraint) && constraint.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return errDuplicateShippingMark
	}
	return err
}

func (data *store) categories(ctx context.Context) ([]category, error) {
	rows, err := data.db.QueryContext(ctx, `SELECT id, name FROM categories ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := make([]category, 0)
	for rows.Next() {
		var item category
		if err := rows.Scan(&item.ID, &item.Name); err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

func (data *store) saveCategory(ctx context.Context, item *category) error {
	var err error
	if item.ID == 0 {
		err = data.db.QueryRowContext(ctx, `INSERT INTO categories(name) VALUES (?) RETURNING id`, item.Name).Scan(&item.ID)
	} else {
		err = changed(data.db.ExecContext(ctx, `UPDATE categories SET name=? WHERE id=?`, item.Name, item.ID))
	}
	var constraint *sqlite.Error
	if errors.As(err, &constraint) && constraint.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
		return errDuplicateCategory
	}
	return err
}

func (data *store) removeCategory(ctx context.Context, id int64) error {
	err := changed(data.db.ExecContext(ctx, `DELETE FROM categories WHERE id=?`, id))
	var constraint *sqlite.Error
	if errors.As(err, &constraint) && constraint.Code() == sqlite3.SQLITE_CONSTRAINT_FOREIGNKEY {
		return errCategoryInUse
	}
	return err
}

type catalogQueries interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (data *store) markets(ctx context.Context) ([]market, error) {
	return readMarkets(ctx, data.db, 0)
}

func readMarkets(ctx context.Context, db catalogQueries, id int64) ([]market, error) {
	rows, err := db.QueryContext(ctx, `SELECT markets.id, name, platform, markets.currency, `+effectiveRateSQL+`,
		freight_rate, fee_percent, discount_percent, CASE WHEN fixed_fee_pending=0 THEN fixed_fee ELSE 0 END,
		fixed_fee_pending, margin, decimals, auto_sync, synced_rate, synced_at, attempted_at
		FROM markets JOIN exchange_rates ON markets.currency=exchange_rates.currency
		WHERE (? = 0 OR markets.id = ?) ORDER BY name, platform, markets.id`, id, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	profiles := make([]market, 0)
	for rows.Next() {
		var profile market
		if err := rows.Scan(&profile.ID, &profile.Name, &profile.Platform, &profile.Currency, &profile.ExchangeRate,
			&profile.FreightRate, &profile.FeePercent, &profile.DiscountPercent, &profile.FixedFee, &profile.FixedFeePending,
			&profile.Margin, &profile.Decimals, &profile.rate.AutoSync, &profile.rate.SyncedRate, &profile.rate.SyncedAt, &profile.rate.AttemptedAt); err != nil {
			return nil, err
		}
		profile.rate.Currency = profile.Currency
		profiles = append(profiles, profile)
	}
	return profiles, rows.Err()
}

func (data *store) saveMarket(ctx context.Context, profile *market) error {
	return writeMarket(ctx, data.db, profile)
}

func writeMarket(ctx context.Context, db catalogQueries, profile *market) error {
	err := db.QueryRowContext(ctx, `SELECT `+effectiveRateSQL+` FROM exchange_rates WHERE currency=?`, profile.Currency).
		Scan(&profile.ExchangeRate)
	if errors.Is(err, sql.ErrNoRows) {
		return errMissingExchangeRate
	}
	if err != nil {
		return err
	}
	if profile.ID != 0 {
		return changed(db.ExecContext(ctx, `UPDATE markets SET name=?, platform=?, currency=?,
			freight_rate=?, fee_percent=?, discount_percent=?, fixed_fee=CASE WHEN ? THEN fixed_fee ELSE ? END,
			fixed_fee_pending=?, margin=?, decimals=? WHERE id=?`, profile.Name, profile.Platform,
			profile.Currency, profile.FreightRate, profile.FeePercent, profile.DiscountPercent,
			profile.FixedFeePending, profile.FixedFee, profile.FixedFeePending, profile.Margin, profile.Decimals, profile.ID))
	}
	result, err := db.ExecContext(ctx, `INSERT INTO markets(name, platform, currency, freight_rate, fee_percent, discount_percent, fixed_fee, margin, decimals)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, profile.Name, profile.Platform, profile.Currency,
		profile.FreightRate, profile.FeePercent, profile.DiscountPercent, profile.FixedFee, profile.Margin, profile.Decimals)
	if err != nil {
		return err
	}
	profile.ID, err = result.LastInsertId()
	return err
}

const effectiveRateSQL = `CASE WHEN auto_sync=1 THEN COALESCE(synced_rate, manual_rate) ELSE manual_rate END`

// Pending fees retain their original market-currency amounts until a rate is available.
func convertPendingFixedFees(ctx context.Context, tx *sql.Tx) error {
	type convertedFee struct {
		id  int64
		cny float64
	}
	var fees []convertedFee
	err := eachRow(ctx, tx, `SELECT id, fixed_fee, rate FROM markets
		JOIN (SELECT currency, `+effectiveRateSQL+` AS rate FROM exchange_rates) USING (currency)
		WHERE fixed_fee_pending=1 AND rate > 0`, nil, func(row *sql.Rows) error {
		var id int64
		var fee, rate float64
		if err := row.Scan(&id, &fee, &rate); err != nil {
			return err
		}
		// A floating-point product just above a price boundary can raise the quote by one minor unit.
		amount := decimal(fee)
		amount.Mul(amount, decimal(rate))
		fees = append(fees, convertedFee{id, floatValue(amount)})
		return nil
	})
	if err != nil {
		return err
	}
	for _, fee := range fees {
		if _, err := tx.ExecContext(ctx, `UPDATE markets SET fixed_fee=?, fixed_fee_pending=0 WHERE id=?`, fee.cny, fee.id); err != nil {
			return err
		}
	}
	return nil
}

func (data *store) exchangeRates(ctx context.Context) ([]exchangeRate, error) {
	return readExchangeRates(ctx, data.db, "")
}

func readExchangeRates(ctx context.Context, db catalogQueries, currency string) ([]exchangeRate, error) {
	rows, err := db.QueryContext(ctx, `SELECT currency, manual_rate, auto_sync, synced_rate, synced_at, attempted_at
		FROM exchange_rates WHERE (? = '' OR currency = ?) ORDER BY currency`, currency, currency)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	rates := make([]exchangeRate, 0)
	for rows.Next() {
		var rate exchangeRate
		if err := rows.Scan(&rate.Currency, &rate.ManualRate, &rate.AutoSync, &rate.SyncedRate, &rate.SyncedAt, &rate.AttemptedAt); err != nil {
			return nil, err
		}
		rates = append(rates, rate)
	}
	return rates, rows.Err()
}

func (data *store) saveExchangeRate(ctx context.Context, rate *exchangeRate) error {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := writeExchangeRate(ctx, tx, rate); err != nil {
		return err
	}
	return tx.Commit()
}

func writeExchangeRate(ctx context.Context, tx *sql.Tx, rate *exchangeRate) error {
	err := tx.QueryRowContext(ctx, `INSERT INTO exchange_rates(currency, manual_rate, auto_sync) VALUES (?, ?, ?)
		ON CONFLICT(currency) DO UPDATE SET manual_rate=excluded.manual_rate, auto_sync=excluded.auto_sync
		RETURNING synced_rate, synced_at, attempted_at`, rate.Currency, rate.ManualRate, rate.AutoSync).
		Scan(&rate.SyncedRate, &rate.SyncedAt, &rate.AttemptedAt)
	if err != nil {
		return err
	}
	return convertPendingFixedFees(ctx, tx)
}

func (data *store) recordRateSync(ctx context.Context, rates map[string]float64, attemptedAt int64) error {
	values, err := json.Marshal(rates)
	if err != nil {
		return err
	}
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE exchange_rates SET attempted_at=? WHERE auto_sync=1`, attemptedAt); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE exchange_rates SET synced_rate=feed.value, synced_at=?
		FROM json_each(?) AS feed WHERE currency=feed.key AND auto_sync=1`, attemptedAt, string(values)); err != nil {
		return err
	}
	if err := convertPendingFixedFees(ctx, tx); err != nil {
		return err
	}
	return tx.Commit()
}

func changed(result sql.Result, err error) error {
	if err != nil {
		return err
	}
	count, err := result.RowsAffected()
	if err == nil && count == 0 {
		return sql.ErrNoRows
	}
	return err
}
