package main

import (
	"database/sql"
	"path/filepath"
	"testing"
)

func TestMigrateMarketDiscount(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	profile := market{Name: "美国", Platform: "商店", Currency: "CNY"}
	if err := data.saveMarket(t.Context(), &profile); err != nil {
		t.Fatal(err)
	}
	if _, err := data.db.Exec(`ALTER TABLE markets DROP COLUMN discount_percent`); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	profiles, err := data.markets(t.Context())
	if err != nil || len(profiles) != 1 || profiles[0].ID != profile.ID || profiles[0].DiscountPercent != 0 {
		t.Fatalf("expected the existing market to default to zero discount: %+v, %v", profiles, err)
	}
}

func TestMigrateMarketFixedFee(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	if _, err := data.db.Exec(`
		ALTER TABLE markets DROP COLUMN fixed_fee_pending;
		INSERT INTO exchange_rates(currency, manual_rate, synced_rate, auto_sync) VALUES
			('USD', 8, 7, 1), ('JPY', NULL, NULL, 1);
		INSERT INTO markets(id, name, platform, currency, fee_percent, fixed_fee, margin, decimals) VALUES
			(1, '01', '商店', 'USD', 0, 1.10, 0, 2),
			(2, '02', '商店', 'JPY', 0, 7, 0, 0),
			(3, '03', '商店', 'CNY', 0, 6, 0, 2);
	`); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	checkFees := func(fees [3]float64, pendingJPY bool) {
		t.Helper()
		profiles, err := data.markets(t.Context())
		if err != nil || len(profiles) != len(fees) {
			t.Fatalf("unexpected markets: %+v, %v", profiles, err)
		}
		for index, fee := range fees {
			if profiles[index].FixedFee != fee || profiles[index].FixedFeePending != (index == 1 && pendingJPY) {
				t.Fatalf("unexpected fixed fee for %s: %+v", profiles[index].Currency, profiles[index])
			}
		}
	}
	checkFees([3]float64{7.70, 0, 6}, true)
	if err := data.recordRateSync(t.Context(), map[string]float64{"USD": 9, "JPY": 0.05}, 1); err != nil {
		t.Fatal(err)
	}
	checkFees([3]float64{7.70, 0.35, 6}, false)
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	checkFees([3]float64{7.70, 0.35, 6}, false)
}

func TestPendingFixedFeeQuotesAfterManualRate(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "legacy.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	if _, err := data.db.Exec(`
		INSERT INTO exchange_rates(currency, auto_sync) VALUES ('USD', 1);
		INSERT INTO markets(name, platform, currency, freight_rate, fee_percent, fixed_fee, fixed_fee_pending, margin, decimals) VALUES
			('美国', 'A', 'USD', 0, 0, 0.10, 1, 0, 2),
			('美国', 'B', 'USD', 0, 0, 0.001, 1, 0, 3);
	`); err != nil {
		t.Fatal(err)
	}
	if err := data.saveExchangeRate(t.Context(), &exchangeRate{Currency: "USD", ManualRate: new(7.0)}); err != nil {
		t.Fatal(err)
	}
	profiles, err := data.markets(t.Context())
	if err != nil || len(profiles) != 2 {
		t.Fatalf("unexpected markets: %+v, %v", profiles, err)
	}
	volume := cartonVolume(dimensions{10, 10, 10})
	for index, want := range []string{"1.10", "1.001"} {
		profile := profiles[index]
		amounts := calculateQuote(7, 1, volume, profile).Amounts
		if amounts == nil || amounts.Display.Price != want {
			t.Fatalf("platform %s: expected %s USD after fee conversion, got %+v", profile.Platform, want, amounts)
		}
	}
}

func TestMigrateProductFreight(t *testing.T) {
	tests := []struct {
		name        string
		rates       []float64
		migratedFee *float64
	}{
		{"shared rate", []float64{500, 500}, new(500.0)},
		{"shared zero rate", []float64{0}, new(0.0)},
		{"different rates", []float64{500, 1000}, nil},
		{"no products", nil, nil},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "legacy.sqlite")
			legacy, err := sql.Open("sqlite", path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { legacy.Close() })
			if _, err := legacy.Exec(`
				CREATE TABLE products (
					id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, category TEXT NOT NULL,
					description TEXT NOT NULL, freight_rate REAL NOT NULL, updated_at INTEGER NOT NULL
				);
				CREATE TABLE markets (
					id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, platform TEXT NOT NULL,
					currency TEXT NOT NULL, exchange_rate REAL NOT NULL, fee_percent REAL NOT NULL,
					fixed_fee REAL NOT NULL, margin REAL NOT NULL, decimals INTEGER NOT NULL
				);
				INSERT INTO markets VALUES (1, '美国', '商店', 'USD', 7, 15, 1.5, 20, 2);
			`); err != nil {
				t.Fatal(err)
			}
			for _, rate := range test.rates {
				if _, err := legacy.Exec(`INSERT INTO products(name, category, description, freight_rate, updated_at)
					VALUES ('商品', '', '', ?, 1)`, rate); err != nil {
					t.Fatal(err)
				}
			}
			if err := legacy.Close(); err != nil {
				t.Fatal(err)
			}

			data, err := openStore(path)
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { data.db.Close() })
			if err := initializeStore(data.db); err != nil {
				t.Fatalf("migration must be safe to run again: %v", err)
			}
			profiles, err := data.markets(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if len(profiles) != 1 || profiles[0].ExchangeRate == nil || *profiles[0].ExchangeRate != 7 {
				t.Fatalf("expected the original manual rate after migration: %+v", profiles)
			}
			got := profiles[0].FreightRate
			if test.migratedFee == nil && got != nil ||
				test.migratedFee != nil && (got == nil || *got != *test.migratedFee) {
				t.Fatalf("unexpected migrated rate: %v", got)
			}
			items, err := data.products(t.Context(), 0)
			if err != nil || len(items) != len(test.rates) {
				t.Fatalf("unexpected migrated products: %v, %v", items, err)
			}
			for index, want := range test.rates {
				var rate float64
				if err := data.db.QueryRow(`SELECT freight_rate FROM legacy_product_freight_rates WHERE product_id=?`, index+1).
					Scan(&rate); err != nil || rate != want {
					t.Fatalf("unexpected archived rate for product %d: %v, %v", index+1, rate, err)
				}
			}
		})
	}
}

func TestMigrateSharedExchangeRates(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { legacy.Close() })
	if _, err := legacy.Exec(`
		CREATE TABLE markets (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, platform TEXT NOT NULL,
			currency TEXT NOT NULL, exchange_rate REAL NOT NULL, freight_rate REAL, fee_percent REAL NOT NULL,
			fixed_fee REAL NOT NULL, margin REAL NOT NULL, decimals INTEGER NOT NULL, auto_exchange_rate INTEGER NOT NULL
		);
		INSERT INTO markets VALUES
			(1, '美国', '商店', 'USD', 7, 500, 15, 1.5, 20, 2, 0),
			(2, '美国', '平台', 'USD', 8, 1000, 15, 1.5, 20, 2, 1),
			(9, '美国', '已删除', 'USD', 6, 500, 15, 1.5, 20, 2, 0);
		DELETE FROM markets WHERE id=9;
	`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}
	data, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	rates, err := data.exchangeRates(t.Context())
	if err != nil || len(rates) != 2 || rates[1].Currency != "USD" || !rates[1].AutoSync ||
		rates[1].ManualRate == nil || *rates[1].ManualRate != 7 {
		t.Fatalf("expected the earliest USD profile's fallback: %+v, %v", rates, err)
	}
	var archivedRate float64
	var archivedAuto bool
	if err := data.db.QueryRow(`SELECT exchange_rate, auto_exchange_rate FROM legacy_market_exchange_rates WHERE market_id=2`).
		Scan(&archivedRate, &archivedAuto); err != nil || archivedRate != 8 || !archivedAuto {
		t.Fatalf("expected the second platform's original rate and sync flag: %v, %v, %v", archivedRate, archivedAuto, err)
	}
	if _, err := data.db.Exec(`UPDATE markets SET currency='JPY' WHERE id=2`); err == nil {
		t.Fatal("migrated market schema must enforce the currency foreign key")
	}
	profile := market{Name: "美国", Platform: "新平台", Currency: "USD"}
	if err := data.saveMarket(t.Context(), &profile); err != nil || profile.ID != 10 {
		t.Fatalf("expected the market ID sequence to be preserved: %d, %v", profile.ID, err)
	}
}

func TestMigrateSKULogistics(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { legacy.Close() })
	if _, err := legacy.Exec(`
		CREATE TABLE products (
			id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, category TEXT NOT NULL,
			description TEXT NOT NULL, updated_at INTEGER NOT NULL
		);
		CREATE TABLE skus (
			product_id INTEGER NOT NULL REFERENCES products(id) ON DELETE CASCADE,
			position INTEGER NOT NULL, code TEXT NOT NULL, variant TEXT NOT NULL, cost REAL NOT NULL,
			weight REAL NOT NULL, package_length REAL NOT NULL, package_width REAL NOT NULL, package_height REAL NOT NULL,
			carton_length REAL NOT NULL, carton_width REAL NOT NULL, carton_height REAL NOT NULL,
			units_per_carton INTEGER NOT NULL, PRIMARY KEY (product_id, position)
		);
		INSERT INTO products VALUES
			(1, '收纳盒', '家居', '', 1),
			(2, '置物架', ' 家居 ', '', 2),
			(3, '样品', '', '', 3);
		INSERT INTO skus VALUES
			(1, 3, 'BOX-L', '', 35, 0.4, 25, 10, 5, 80, 40, 50, 10),
			(1, 0, 'BOX-S', '小号', 25, 0.12345678901234567, 15, 10, 5, 60, 40, 50, 20),
			(1, 1, 'BOX-M', '中号', 30, 0.12345678901234567, 15, 10, 5, 60, 40, 50, 20);
	`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	if err := initializeStore(data.db); err != nil {
		t.Fatalf("migration must be safe to run again: %v", err)
	}
	categories, err := data.categories(t.Context())
	if err != nil || len(categories) != 1 || categories[0].Name != "家居" {
		t.Fatalf("expected one shared category after migration: %+v, %v", categories, err)
	}
	migrated, err := data.products(t.Context(), 0)
	if err != nil || len(migrated) != 3 || migrated[0].CategoryID != 0 ||
		migrated[1].CategoryID != categories[0].ID || migrated[2].CategoryID != categories[0].ID {
		t.Fatalf("expected original category assignments after migration: %+v, %v", migrated, err)
	}
	items, err := data.products(t.Context(), 1)
	if err != nil || len(items) != 1 {
		t.Fatalf("unexpected migrated products: %v, %v", items, err)
	}
	item := items[0]
	defaults := logistics{Weight: 0.12345678901234567, Package: dimensions{15, 10, 5}, Carton: dimensions{60, 40, 50}, UnitsPerCarton: 20}
	if item.Logistics != defaults || len(item.SKUs) != 3 {
		t.Fatalf("unexpected migrated product: %+v", item)
	}
	if item.SKUs[0] != (sku{Code: "BOX-S", Name: "小号", Cost: 25}) ||
		item.SKUs[1] != (sku{Code: "BOX-M", Name: "中号", Cost: 30}) {
		t.Fatalf("expected SKUs with matching logistics to inherit the defaults: %+v", item.SKUs)
	}
	large := item.SKUs[2]
	want := logistics{Weight: 0.4, Package: dimensions{25, 10, 5}, Carton: dimensions{80, 40, 50}, UnitsPerCarton: 10}
	if large.Code != "BOX-L" || large.Name != large.Code || large.Cost != 35 || large.Overrides.apply(defaults) != want {
		t.Fatalf("expected migrated name and overrides: %+v", large)
	}
}

func TestProductListSKUs(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	// These costs round to different four-decimal purchase prices.
	item := product{Name: "收纳盒", Logistics: logistics{UnitsPerCarton: 12}, SKUs: []sku{
		{Code: "S", Name: "小号", Cost: 1.2345499999999998},
		{Code: "L", Name: "大号", Cost: 1.23455, Overrides: logisticsOverrides{UnitsPerCarton: new(6)}},
	}}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	// Older catalogs can also contain products without SKUs.
	empty := product{Name: "样品"}
	if err := data.saveProduct(t.Context(), &empty, nil, nil); err != nil {
		t.Fatal(err)
	}
	list, err := data.productList(t.Context())
	if err != nil || len(list) != 2 || list[0].ID != empty.ID || list[0].SKUs == nil || len(list[0].SKUs) != 0 ||
		list[1].ID != item.ID || len(list[1].SKUs) != 2 {
		t.Fatalf("unexpected product summaries: %+v, %v", list, err)
	}
	if got := list[1].SKUs; got[0] != (skuListItem{Code: "S", Name: "小号", Cost: item.SKUs[0].Cost, UnitsPerCarton: 12}) ||
		got[1] != (skuListItem{Code: "L", Name: "大号", Cost: item.SKUs[1].Cost, UnitsPerCarton: 6}) {
		t.Fatalf("summary changed SKU order, costs or packing: %+v", got)
	}
}

func TestMigrateSingleCover(t *testing.T) {
	path := filepath.Join(t.TempDir(), "legacy.sqlite")
	legacy, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { legacy.Close() })
	if _, err := legacy.Exec(schema + `
		INSERT INTO products(id, name, description, updated_at) VALUES (1, '收纳盒', '', 1);
		INSERT INTO images VALUES
			(1, 1, 1, 'image/png', x'01'),
			(2, 1, 0, 'image/png', x'02'),
			(3, 1, -2, 'image/png', x'03');
		INSERT INTO skus(product_id, position, code, name, cost, notes, image_id)
		VALUES (1, 0, 'BOX', '收纳盒', 25, '', 3);
	`); err != nil {
		t.Fatal(err)
	}
	if err := legacy.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := openStore(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	if err := initializeStore(data.db); err != nil {
		t.Fatalf("migration must be safe to run again: %v", err)
	}
	items, err := data.products(t.Context(), 1)
	if err != nil || len(items) != 1 {
		t.Fatalf("unexpected migrated products: %v, %v", items, err)
	}
	item := items[0]
	if len(item.Images) != 1 || item.Images[0] != 2 || len(item.SKUs) != 1 || item.SKUs[0].ImageID != 3 {
		t.Fatalf("expected the first gallery image as the cover and the SKU image retained: %+v", item)
	}
	if err := data.saveProduct(t.Context(), &item, nil, nil); err != nil {
		t.Fatal(err)
	}
	var archived string
	if err := data.db.QueryRow(`SELECT hex(content) FROM images WHERE id=1 AND position=-3`).Scan(&archived); err != nil || archived != "01" {
		t.Fatalf("expected archived gallery image after saving: %q, %v", archived, err)
	}
}

func TestMigrateShippingMark(t *testing.T) {
	for _, tc := range []struct{ name, text string }{
		{"configured", "  MANILA / 菲律宾\nC/NO. 1–8  "},
		{"cleared", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "legacy.sqlite"))
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() { db.Close() })
			if _, err := db.Exec(`CREATE TABLE shipping_mark (id INTEGER PRIMARY KEY CHECK (id = 1), text TEXT NOT NULL);
				INSERT INTO shipping_mark VALUES (1, ?)`, tc.text); err != nil {
				t.Fatal(err)
			}
			for range 2 {
				if err := initializeStore(db); err != nil {
					t.Fatal(err)
				}
			}
			items, err := (&store{db: db}).shippingMarks(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if tc.text == "" {
				if len(items) != 0 {
					t.Fatalf("cleared legacy text created marks: %+v", items)
				}
			} else if len(items) != 1 || items[0].Name != "原有唛头" || items[0].Text != tc.text || items[0].Revision < 1 {
				t.Fatalf("legacy shipping mark not preserved: %+v", items)
			}
		})
	}
}

func TestShippingMarksIndependentEdits(t *testing.T) {
	data, err := openStore(filepath.Join(t.TempDir(), "marks.sqlite"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { data.db.Close() })
	ph := shippingMark{Name: "菲律宾唛头", Text: "MANILA\nC/NO. 1–8"}
	th := shippingMark{Name: "泰国唛头", Text: "BANGKOK"}
	for _, item := range []*shippingMark{&ph, &th} {
		if err := data.saveShippingMark(t.Context(), item); err != nil {
			t.Fatal(err)
		}
	}
	// Existing multi-mark databases predate revisions.
	if _, err := data.db.Exec(`ALTER TABLE shipping_marks DROP COLUMN revision`); err != nil {
		t.Fatal(err)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	original := th.Revision
	if err := data.saveShippingMark(t.Context(), &th); err != nil || th.Revision != original {
		t.Fatalf("unchanged mark invalidated the selection: %+v, %v", th, err)
	}
	th.Name, th.Text = "泰国海运唛头", "  BANGKOK\nC/NO. 3  "
	if err := data.saveShippingMark(t.Context(), &th); err != nil {
		t.Fatal(err)
	}
	if th.Revision <= original {
		t.Fatalf("edited mark kept its old revision: %+v", th)
	}
	if err := initializeStore(data.db); err != nil {
		t.Fatal(err)
	}
	conflict := shippingMark{ID: th.ID, Name: ph.Name, Text: "不应保存"}
	if err := data.saveShippingMark(t.Context(), &conflict); err != errDuplicateShippingMark {
		t.Fatalf("duplicate rename: got %v, want name conflict", err)
	}
	items, err := data.shippingMarks(t.Context())
	if err != nil || len(items) != 2 || items[0] != ph || items[1] != th {
		t.Fatalf("independent marks after edits: %+v, %v", items, err)
	}
}
