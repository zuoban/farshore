package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

const purchaseOrderSchema = `
CREATE TABLE IF NOT EXISTS purchase_orders (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	purchase_date TEXT NOT NULL,
	supplier TEXT NOT NULL,
	notes TEXT NOT NULL,
	revision INTEGER NOT NULL DEFAULT 1
);
CREATE INDEX IF NOT EXISTS purchase_orders_by_date ON purchase_orders(purchase_date DESC, id DESC);
CREATE TABLE IF NOT EXISTS purchase_order_marks (
	order_id INTEGER PRIMARY KEY REFERENCES purchase_orders(id) ON DELETE CASCADE,
	mark_id INTEGER NOT NULL,
	name TEXT NOT NULL,
	text TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS purchase_order_lines (
	order_id INTEGER NOT NULL REFERENCES purchase_orders(id) ON DELETE CASCADE,
	line_number INTEGER NOT NULL,
	product_name TEXT NOT NULL,
	product_id INTEGER,
	sku_code TEXT NOT NULL,
	sku_name TEXT NOT NULL,
	sku_notes TEXT NOT NULL DEFAULT '',
	quantity INTEGER NOT NULL CHECK (quantity BETWEEN 1 AND 1000000),
	units_per_carton INTEGER NOT NULL DEFAULT 0,
	carton TEXT NOT NULL DEFAULT '{}',
	unit_price_10000 INTEGER NOT NULL CHECK (unit_price_10000 BETWEEN 0 AND 1000000000000),
	PRIMARY KEY (order_id, line_number)
);
CREATE TABLE IF NOT EXISTS purchase_line_images (
	order_id INTEGER NOT NULL,
	line_number INTEGER NOT NULL,
	media_type TEXT,
	content BLOB,
	PRIMARY KEY (order_id, line_number),
	FOREIGN KEY (order_id, line_number) REFERENCES purchase_order_lines(order_id, line_number)
		ON UPDATE CASCADE ON DELETE CASCADE
);`

const (
	purchasePageSize     = 50
	maxPurchaseLines     = 100
	maxPurchaseQuantity  = 1_000_000
	maxPurchaseUnitPrice = 1_000_000_000_000 // 100 million CNY in ten-thousandths.
)

var (
	errPurchaseConflict     = errors.New("采购单已在其他窗口更新，请打开最新版本后再编辑")
	errPurchaseSKUConflict  = errors.New("商品或 SKU 已变更，请核对规格、装箱数和单价后再保存")
	errPurchaseMarkConflict = errors.New("所选唛头已变更或删除，请核对唛头配置后重新选择")
	errPurchaseLine         = errors.New("请检查采购明细")
	errPurchaseMark         = errors.New("所选唛头已不存在，请重新选择")
)

type purchaseOrderSummary struct {
	ID         int64  `json:"id"`
	Date       string `json:"date"`
	Supplier   string `json:"supplier"`
	LineCount  int    `json:"lineCount"`
	TotalCents int64  `json:"totalCents,string"`
}

type purchaseOrder struct {
	purchaseOrderSummary
	Notes        string         `json:"notes"`
	ShippingMark *shippingMark  `json:"shippingMark,omitempty"`
	Revision     int64          `json:"revision"`
	Lines        []purchaseLine `json:"lines"`
}

type purchaseLine struct {
	Number         int        `json:"number"`
	ProductID      int64      `json:"productId,omitempty"`
	ProductName    string     `json:"productName"`
	SKUCode        string     `json:"skuCode"`
	SKUName        string     `json:"skuName"`
	SKUNotes       string     `json:"-"`
	Quantity       int64      `json:"quantity"`
	UnitsPerCarton int64      `json:"unitsPerCarton"`
	Carton         dimensions `json:"-"`
	CartonCount    int64      `json:"cartonCount,omitempty"`
	UnitPrice10000 int64      `json:"unitPrice10000"`
	nameSpan       int        // Number of rows sharing a name cell, set on the last row.
}

func (line purchaseLine) subtotalCents() int64 {
	return (line.Quantity*line.UnitPrice10000 + 50) / 100
}

type purchaseOrderInput struct {
	Date                 string              `json:"date"`
	Supplier             string              `json:"supplier"`
	Notes                string              `json:"notes"`
	ShippingMarkID       *int64              `json:"shippingMarkId,omitempty"` // Omitted: keep snapshot. Zero: remove.
	ShippingMarkRevision positiveIntInput    `json:"shippingMarkRevision,omitempty"`
	Revision             int64               `json:"revision"`
	Lines                []purchaseLineInput `json:"lines"`
}

type purchaseLineInput struct {
	Number         int              `json:"number"`
	ProductID      int64            `json:"productId"`
	SKUCode        string           `json:"skuCode"`
	Revision       positiveIntInput `json:"revision,omitempty"` // Product revision for a new line, independent of the order revision.
	Quantity       int64            `json:"quantity"`
	UnitPrice10000 *int64           `json:"unitPrice10000"`
}

func validPurchaseDate(value string) bool {
	_, err := time.Parse(time.DateOnly, value)
	return len(value) == 10 && value >= "0001-01-01" && err == nil
}

func (input *purchaseOrderInput) validate(id int64) error {
	input.Supplier = strings.TrimSpace(input.Supplier)
	input.Notes = strings.TrimSpace(input.Notes)
	if !validPurchaseDate(input.Date) {
		return errors.New("请填写有效的采购日期")
	}
	if input.Supplier == "" || !fits(input.Supplier, 120) || !fits(input.Notes, 2000) {
		return errors.New("请填写供应商名称（最多 120 字），备注最多 2,000 字")
	}
	if (id == 0 && input.Revision != 0) || (id != 0 && input.Revision < 1) {
		return errors.New("采购单版本无效")
	}
	if input.ShippingMarkRevision < 0 {
		return errors.New("唛头版本号须为正整数，且不能重复提供")
	}
	if input.ShippingMarkRevision != 0 && (input.ShippingMarkID == nil || *input.ShippingMarkID < 1) {
		return errors.New("只有选择具体唛头时才能提供唛头版本号")
	}
	if len(input.Lines) == 0 || len(input.Lines) > maxPurchaseLines {
		return errors.New("每张采购单需要 1–100 条 SKU 明细")
	}
	seen := make(map[int]bool)
	for index, line := range input.Lines {
		if line.Quantity < 1 || line.Quantity > maxPurchaseQuantity || line.UnitPrice10000 == nil || *line.UnitPrice10000 < 0 || *line.UnitPrice10000 > maxPurchaseUnitPrice {
			return fmt.Errorf("第 %d 行请填写有效的数量和单价", index+1)
		}
		if line.Number == 0 {
			if line.ProductID <= 0 || line.SKUCode == "" || !fits(line.SKUCode, 80) {
				return fmt.Errorf("第 %d 行请选择商品和 SKU", index+1)
			}
			if line.Revision < 0 {
				return fmt.Errorf("第 %d 行的商品版本号须为正整数，且不能重复提供", index+1)
			}
		} else if id == 0 || line.Number < 1 || line.Number > maxPurchaseLines || seen[line.Number] ||
			line.ProductID != 0 || line.SKUCode != "" || line.Revision != 0 {
			return fmt.Errorf("第 %d 行的原采购明细无效", index+1)
		} else {
			seen[line.Number] = true
		}
	}
	return nil
}

func (data *store) listPurchaseOrders(ctx *gin.Context) {
	search := strings.TrimSpace(ctx.Query("q"))
	from, to := ctx.Query("from"), ctx.Query("to")
	var offset int64
	var err error
	if raw := ctx.Query("offset"); raw != "" {
		offset, err = strconv.ParseInt(raw, 10, 32)
	}
	if err != nil || offset < 0 || !fits(search, 120) || from != "" && !validPurchaseDate(from) ||
		to != "" && !validPurchaseDate(to) || from != "" && to != "" && from > to {
		badRequest(ctx, errors.New("请检查搜索词或采购日期范围"))
		return
	}
	// Keep both bounds indexable. An empty start sorts before every YYYY-MM-DD date.
	if to == "" {
		to = "9999-12-31"
	}
	rows, err := data.db.QueryContext(ctx.Request.Context(), `SELECT p.id, p.purchase_date, p.supplier,
		(SELECT COUNT(*) FROM purchase_order_lines WHERE order_id=p.id),
		(SELECT SUM((quantity * unit_price_10000 + 50) / 100) FROM purchase_order_lines WHERE order_id=p.id)
		FROM purchase_orders p
		WHERE p.purchase_date BETWEEN ?1 AND ?2
		AND (?3='' OR instr(farshore_lower(p.supplier), ?3)>0 OR instr(printf('cg-%06d', p.id), ?3)>0 OR EXISTS (
			SELECT 1 FROM purchase_order_lines WHERE order_id=p.id AND instr(farshore_lower(sku_code), ?3)>0
		))
		ORDER BY p.purchase_date DESC, p.id DESC LIMIT ?4 OFFSET ?5`, from, to, strings.ToLower(search), purchasePageSize+1, offset)
	if err != nil {
		storageError(ctx, err)
		return
	}
	defer rows.Close()
	items := make([]purchaseOrderSummary, 0)
	for rows.Next() {
		var item purchaseOrderSummary
		if err := rows.Scan(&item.ID, &item.Date, &item.Supplier, &item.LineCount, &item.TotalCents); err != nil {
			storageError(ctx, err)
			return
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		storageError(ctx, err)
		return
	}
	hasMore := len(items) > purchasePageSize
	if hasMore {
		items = items[:purchasePageSize]
	}
	ctx.JSON(http.StatusOK, gin.H{"items": items, "hasMore": hasMore})
}

func (data *store) getPurchaseOrder(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	item, err := data.purchaseOrder(ctx.Request.Context(), id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, item)
}

func (data *store) purchaseOrder(ctx context.Context, id int64) (purchaseOrder, error) {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return purchaseOrder{}, err
	}
	defer tx.Rollback()
	item, err := readPurchaseOrder(ctx, tx, id)
	if err != nil {
		return purchaseOrder{}, err
	}
	return item, tx.Commit()
}

// A saved snapshot with no photo must stay empty. Only legacy lines without a
// snapshot row can use a unique match in the current catalog.
const purchaseLineImagesSQL = `SELECT line.line_number, COALESCE(snapshot.media_type, current.media_type, ''),
	COALESCE(snapshot.content, current.content)
	FROM purchase_order_lines line
	LEFT JOIN purchase_line_images snapshot ON snapshot.order_id=line.order_id AND snapshot.line_number=line.line_number
	LEFT JOIN images current ON current.id=CASE WHEN snapshot.order_id IS NULL THEN (
		SELECT MAX(s.image_id) FROM skus s JOIN products p ON p.id=s.product_id
		WHERE p.name=line.product_name AND s.code=line.sku_code AND s.name=line.sku_name
		HAVING COUNT(*)=1
	) END
	WHERE line.order_id=? ORDER BY line.line_number`

func readPurchaseOrder(ctx context.Context, tx *sql.Tx, id int64) (purchaseOrder, error) {
	var item purchaseOrder
	item.ID = id
	var mark shippingMark
	err := tx.QueryRowContext(ctx, `SELECT p.purchase_date, p.supplier, p.notes, p.revision,
		COALESCE(m.mark_id, 0), COALESCE(m.name, ''), COALESCE(m.text, '')
		FROM purchase_orders p LEFT JOIN purchase_order_marks m ON m.order_id=p.id WHERE p.id=?`, id).
		Scan(&item.Date, &item.Supplier, &item.Notes, &item.Revision, &mark.ID, &mark.Name, &mark.Text)
	if err != nil {
		return item, err
	}
	if mark.ID != 0 {
		item.ShippingMark = &mark
	}
	err = eachRow(ctx, tx, `SELECT line_number, COALESCE(product_id, 0), product_name, sku_code, sku_name, sku_notes, quantity, unit_price_10000, units_per_carton, carton
		FROM purchase_order_lines WHERE order_id=? ORDER BY line_number`, []any{id}, func(row *sql.Rows) error {
		var line purchaseLine
		var cartonJSON string
		if err := row.Scan(&line.Number, &line.ProductID, &line.ProductName, &line.SKUCode, &line.SKUName, &line.SKUNotes, &line.Quantity, &line.UnitPrice10000, &line.UnitsPerCarton, &cartonJSON); err != nil {
			return err
		}
		if err := json.Unmarshal([]byte(cartonJSON), &line.Carton); err != nil {
			return err
		}
		if line.UnitsPerCarton > 0 {
			line.CartonCount = (line.Quantity + line.UnitsPerCarton - 1) / line.UnitsPerCarton
		}
		item.Lines = append(item.Lines, line)
		item.TotalCents += line.subtotalCents()
		return nil
	})
	item.LineCount = len(item.Lines)
	item.Lines = groupPurchaseLines(item.Lines)
	return item, err
}

func groupPurchaseLines(lines []purchaseLine) []purchaseLine {
	type productKey struct {
		id   int64
		name string
	}
	idsByName := make(map[string]int64)
	for _, line := range lines {
		if line.ProductID == 0 {
			continue
		}
		if id, exists := idsByName[line.ProductName]; !exists || id == line.ProductID {
			idsByName[line.ProductName] = line.ProductID
		} else {
			idsByName[line.ProductName] = -1
		}
	}

	positions := make(map[productKey]int)
	var groups [][]purchaseLine
	for _, line := range lines {
		key := productKey{id: line.ProductID}
		if key.id == 0 {
			// Legacy lines can join a known product only when its name identifies a single group.
			if id := idsByName[line.ProductName]; id > 0 {
				key.id = id
			} else {
				key.name = line.ProductName
			}
		}
		position, exists := positions[key]
		if !exists {
			position = len(groups)
			positions[key] = position
			groups = append(groups, nil)
		}
		groups[position] = append(groups[position], line)
	}
	grouped := lines[:0]
	for _, group := range groups {
		// Lines added before and after a rename belong together but need separate name cells.
		start := 0
		for i := range group {
			if i+1 == len(group) || group[i].ProductName != group[i+1].ProductName {
				group[i].nameSpan = i + 1 - start
				start = i + 1
			}
		}
		grouped = append(grouped, group...)
	}
	return grouped
}

func (data *store) writePurchaseOrder(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	for _, name := range []string{"revision", "shippingMarkRevision"} {
		if _, present := ctx.GetQuery(name); present {
			badRequest(ctx, fmt.Errorf("保存采购单时请在 JSON 中提供 %s", name))
			return
		}
	}
	var request struct {
		purchaseOrderInput
		Revision revisionInput `json:"revision"`
	}
	if err := readJSON(ctx, &request); err != nil {
		badRequest(ctx, err)
		return
	}
	input := &request.purchaseOrderInput
	input.Revision = request.Revision.value
	if err := input.validate(id); err != nil {
		badRequest(ctx, err)
		return
	}
	savedID, err := data.savePurchaseOrder(ctx.Request.Context(), id, *input)
	switch {
	case errors.Is(err, errPurchaseMarkConflict):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error(), "field": "shippingMarkId"})
	case errors.Is(err, errPurchaseConflict), errors.Is(err, errPurchaseSKUConflict):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, errPurchaseLine), errors.Is(err, errPurchaseMark):
		badRequest(ctx, err)
	case err != nil:
		storageError(ctx, err)
	case id == 0:
		ctx.JSON(http.StatusCreated, gin.H{"id": savedID})
	default:
		ctx.JSON(http.StatusOK, gin.H{"id": savedID})
	}
}

func validateNewPurchaseSKUs(lines []purchaseLine) error {
	type skuKey struct {
		id         int64
		name, code string
	}
	occupied := make(map[skuKey]int, len(lines))
	// Reserve retained snapshots first, regardless of submission order. Historical
	// duplicates are not new additions and must not prevent unrelated edits.
	for i, line := range lines {
		if line.Number == 0 {
			continue
		}
		key := skuKey{id: line.ProductID, code: line.SKUCode}
		if key.id == 0 {
			key.name = line.ProductName
		}
		occupied[key] = i + 1
	}
	for i, line := range lines {
		if line.Number != 0 {
			continue
		}
		key := skuKey{id: line.ProductID, code: line.SKUCode}
		other := occupied[key]
		if other == 0 {
			other = occupied[skuKey{name: line.ProductName, code: line.SKUCode}]
		}
		if other != 0 {
			return fmt.Errorf("%w：第 %d 行的 SKU「%s」与第 %d 行重复，请修改已有明细的数量", errPurchaseLine, i+1, line.SKUCode, other)
		}
		occupied[key] = i + 1
	}
	return nil
}

// Legacy catalogs can repeat a code. Snapshot both the details and the photo
// from the first SKU in catalog order, even when that SKU has no photo.
const purchaseSKUFilterSQL = `WHERE s.product_id=? AND s.code=? ORDER BY s.position LIMIT 1`

func (data *store) savePurchaseOrder(ctx context.Context, id int64, input purchaseOrderInput) (int64, error) {
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var previous map[int]purchaseLine
	if id != 0 {
		item, err := readPurchaseOrder(ctx, tx, id)
		if err != nil {
			return 0, err
		}
		if item.Revision != input.Revision {
			return 0, errPurchaseConflict
		}
		previous = make(map[int]purchaseLine, len(item.Lines))
		for _, line := range item.Lines {
			previous[line.Number] = line
		}
	}

	lines := make([]purchaseLine, 0, len(input.Lines))
	for index, entry := range input.Lines {
		line, err := purchaseLineSnapshot(ctx, tx, entry, previous)
		if errors.Is(err, sql.ErrNoRows) {
			if entry.Revision != 0 {
				return 0, fmt.Errorf("第 %d 行的%w", index+1, errPurchaseSKUConflict)
			}
			return 0, fmt.Errorf("%w：第 %d 行的商品或 SKU 已不存在，请重新选择", errPurchaseLine, index+1)
		}
		if err != nil {
			return 0, err
		}
		lines = append(lines, line)
	}
	if err := validateNewPurchaseSKUs(lines); err != nil {
		return 0, err
	}

	if id == 0 {
		err = tx.QueryRowContext(ctx, `INSERT INTO purchase_orders(purchase_date, supplier, notes) VALUES (?, ?, ?) RETURNING id`,
			input.Date, input.Supplier, input.Notes).Scan(&id)
	} else {
		err = changed(tx.ExecContext(ctx, `UPDATE purchase_orders SET purchase_date=?, supplier=?, notes=?, revision=revision+1
			WHERE id=? AND revision=?`, input.Date, input.Supplier, input.Notes, id, input.Revision))
		if errors.Is(err, sql.ErrNoRows) {
			return 0, errPurchaseConflict
		}
	}
	if err != nil {
		return 0, err
	}
	if selected := input.ShippingMarkID; selected != nil {
		if *selected == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM purchase_order_marks WHERE order_id=?`, id)
		} else {
			err = changed(tx.ExecContext(ctx, `INSERT INTO purchase_order_marks(order_id, mark_id, name, text)
				SELECT ?1, id, name, text FROM shipping_marks WHERE id=?2 AND (?3=0 OR revision=?3)
				ON CONFLICT(order_id) DO UPDATE SET mark_id=excluded.mark_id, name=excluded.name, text=excluded.text`,
				id, *selected, input.ShippingMarkRevision))
			if errors.Is(err, sql.ErrNoRows) {
				if input.ShippingMarkRevision != 0 {
					return 0, errPurchaseMarkConflict
				}
				return 0, errPurchaseMark
			}
		}
		if err != nil {
			return 0, err
		}
	}
	if len(previous) > 0 {
		if err := updateExistingPurchaseLines(ctx, tx, id, previous, lines); err != nil {
			return 0, err
		}
	}
	for index, line := range lines {
		if line.Number != 0 {
			continue
		}
		cartonJSON, err := json.Marshal(line.Carton)
		if err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO purchase_order_lines
			(order_id, line_number, product_id, product_name, sku_code, sku_name, sku_notes, quantity, unit_price_10000, units_per_carton, carton) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			id, index+1, line.ProductID, line.ProductName, line.SKUCode, line.SKUName, line.SKUNotes, line.Quantity, line.UnitPrice10000, line.UnitsPerCarton, string(cartonJSON)); err != nil {
			return 0, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO purchase_line_images(order_id, line_number, media_type, content)
			SELECT ?, ?, i.media_type, i.content FROM skus s LEFT JOIN images i ON i.id=s.image_id
			`+purchaseSKUFilterSQL, id, index+1, line.ProductID, line.SKUCode); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func updateExistingPurchaseLines(ctx context.Context, tx *sql.Tx, id int64, previous map[int]purchaseLine, lines []purchaseLine) error {
	moved := false
	for index, line := range lines {
		if line.Number == 0 {
			continue
		}
		old := previous[line.Number]
		delete(previous, line.Number)
		target := index + 1
		if target != line.Number {
			// Reserve only moved rows at their negative destinations. Renumbering cascades to image snapshots.
			target = -target
			moved = true
		} else if line.Quantity == old.Quantity && line.UnitPrice10000 == old.UnitPrice10000 {
			continue
		}
		if _, err := tx.ExecContext(ctx, `UPDATE purchase_order_lines SET line_number=?, quantity=?, unit_price_10000=?
			WHERE order_id=? AND line_number=?`, target, line.Quantity, line.UnitPrice10000, id, line.Number); err != nil {
			return err
		}
	}
	for number := range previous {
		if _, err := tx.ExecContext(ctx, `DELETE FROM purchase_order_lines WHERE order_id=? AND line_number=?`, id, number); err != nil {
			return err
		}
	}
	if moved {
		_, err := tx.ExecContext(ctx, `UPDATE purchase_order_lines SET line_number=-line_number WHERE order_id=? AND line_number<0`, id)
		return err
	}
	return nil
}

func purchaseLineSnapshot(ctx context.Context, tx *sql.Tx, entry purchaseLineInput, previous map[int]purchaseLine) (purchaseLine, error) {
	var line purchaseLine
	if entry.Number != 0 {
		var exists bool
		line, exists = previous[entry.Number]
		if !exists {
			return line, sql.ErrNoRows
		}
	} else {
		var cartonJSON string
		if err := tx.QueryRowContext(ctx, `SELECT p.id, p.name, s.code, s.name, s.notes, `+skuUnitsPerCartonSQL+`, `+skuCartonSQL+`
		FROM skus s JOIN products p ON p.id=s.product_id AND (?1=0 OR p.revision=?1)
		`+purchaseSKUFilterSQL, entry.Revision, entry.ProductID, entry.SKUCode).
			Scan(&line.ProductID, &line.ProductName, &line.SKUCode, &line.SKUName, &line.SKUNotes, &line.UnitsPerCarton, &cartonJSON); err != nil {
			return line, err
		}
		if err := json.Unmarshal([]byte(cartonJSON), &line.Carton); err != nil {
			return line, err
		}
	}
	line.Quantity = entry.Quantity
	line.UnitPrice10000 = *entry.UnitPrice10000
	return line, nil
}
