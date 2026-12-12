package main

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type productLookup struct {
	ProductID int64 `json:"productId" jsonschema:"Farshore SPU ID"`
}

type skuLookup struct {
	productLookup
	SKUCode string `json:"skuCode" jsonschema:"Exact SKU code within the product"`
}

type productSearch struct {
	Query  string `json:"query,omitempty" jsonschema:"Case-insensitive substring of the product name or any SKU code or name"`
	Limit  int    `json:"limit,omitempty" jsonschema:"Page size from 1 to 100. Defaults to 25"`
	Offset int    `json:"offset,omitempty" jsonschema:"Offset returned by the previous page"`
}

type productSummary struct {
	ID         int64  `json:"id"`
	Name       string `json:"name"`
	CategoryID int64  `json:"categoryId"`
	Category   string `json:"category"`
}

type productSearchResult struct {
	Items      []productSummary `json:"items"`
	NextOffset *int             `json:"nextOffset,omitempty"`
}

type newSKU struct {
	Code      string             `json:"code"`
	Name      string             `json:"name"`
	Cost      float64            `json:"cost" jsonschema:"Unit purchase cost in CNY"`
	Notes     string             `json:"notes,omitempty"`
	Overrides logisticsOverrides `json:"overrides,omitempty" jsonschema:"Optional logistics overrides. Omitted values inherit from the SPU"`
}

func (input newSKU) sku() sku {
	return sku{Code: input.Code, Name: input.Name, Cost: input.Cost, Notes: input.Notes, Overrides: input.Overrides}
}

type newProduct struct {
	Name        string    `json:"name"`
	CategoryID  int64     `json:"categoryId,omitempty" jsonschema:"Category ID. Zero means uncategorized"`
	Description string    `json:"description,omitempty"`
	Logistics   logistics `json:"logistics" jsonschema:"Default logistics. Weight is in kg, dimensions are in cm"`
	SKUs        []newSKU  `json:"skus" jsonschema:"One to 100 SKUs"`
}

type productPrecondition struct {
	Revision *int64 `json:"revision,omitempty" jsonschema:"Expected product revision from get_product or the last successful write. Supply it to prevent overwriting newer changes"`
}

type productChanges struct {
	productLookup
	productPrecondition
	Name        *string             `json:"name,omitempty"`
	CategoryID  *int64              `json:"categoryId,omitempty" jsonschema:"Set zero to clear the category"`
	Description *string             `json:"description,omitempty"`
	Logistics   *logisticsOverrides `json:"logistics,omitempty" jsonschema:"Default logistics fields to change. Weight is in kg, dimensions are in cm"`
}

type skuAddition struct {
	productLookup
	productPrecondition
	SKU newSKU `json:"sku"`
}

type skuChanges struct {
	skuLookup
	productPrecondition
	SKUNumber      *int                `json:"skuNumber,omitempty" jsonschema:"One-based position in the full skus array from get_product. Required for repeated codes. Supply revision with it"`
	Code           *string             `json:"code,omitempty" jsonschema:"New SKU code when renaming"`
	Name           *string             `json:"name,omitempty"`
	Cost           *float64            `json:"cost,omitempty" jsonschema:"Unit purchase cost in CNY"`
	Notes          *string             `json:"notes,omitempty"`
	Overrides      *logisticsOverrides `json:"overrides,omitempty" jsonschema:"SKU logistics fields to override. Weight is in kg, dimensions are in cm"`
	ClearOverrides []string            `json:"clearOverrides,omitempty" jsonschema:"Restore SPU inheritance for each listed field: weight, package, carton, unitsPerCarton. Clearing takes precedence over setting the same field"`
}

type categoryChanges struct {
	CategoryID int64  `json:"categoryId,omitempty" jsonschema:"Omit to create a category. Supply an existing ID to rename it"`
	Name       string `json:"name"`
}

func registerProductTools(server *mcp.Server, data *store) {
	addMCPTool(server, "search_products", "Search Farshore products by name or SKU. Use get_product for the full details.", true, data.searchMCPProducts)
	addMCPTool(server, "get_product", "Get a product by ID, including its SKUs, logistics and image IDs.", true, data.getMCPProduct)
	addMCPTool(server, "create_product", "Create a product with default logistics and at least one SKU.", false, data.createMCPProduct)
	addMCPTool(server, "update_product", "Update selected product fields. Omitted fields are preserved.", false, data.updateMCPProduct)
	addMCPTool(server, "add_sku", "Add a SKU to an existing product.", false, data.addMCPSKU)
	addMCPTool(server, "update_sku", "Update selected fields of an existing SKU. Omitted fields are preserved. For repeated codes, supply skuNumber and revision from get_product and rename the selected SKU so all codes are unique.", false, data.updateMCPSKU)
	addMCPTool(server, "list_categories", "List product categories and their IDs.", true, listMCPItems(data.categories))
	addMCPTool(server, "save_category", "Create or rename a product category.", false, data.saveMCPCategory)
}

func (data *store) searchMCPProducts(ctx context.Context, input productSearch) (productSearchResult, error) {
	if input.Limit == 0 {
		input.Limit = 25
	}
	if input.Limit < 1 || input.Limit > 100 || input.Offset < 0 {
		return productSearchResult{}, errors.New("每页须为 1–100 条，偏移量须为非负数")
	}
	query := strings.ToLower(strings.TrimSpace(input.Query))
	rows, err := data.db.QueryContext(ctx, `SELECT p.id, p.name, COALESCE(p.category_id, 0), COALESCE(c.name, '')
		FROM products p LEFT JOIN categories c ON c.id=p.category_id
		WHERE ?1='' OR instr(farshore_lower(p.name), ?1) > 0 OR EXISTS (
			SELECT 1 FROM skus s WHERE s.product_id=p.id
				AND (instr(farshore_lower(s.code), ?1) > 0 OR instr(farshore_lower(s.name), ?1) > 0)
		)
		ORDER BY p.id LIMIT ?2 OFFSET ?3`, query, input.Limit+1, input.Offset)
	if err != nil {
		return productSearchResult{}, mcpStorageError(err)
	}
	defer rows.Close()
	result := productSearchResult{Items: make([]productSummary, 0, input.Limit)}
	for rows.Next() {
		if len(result.Items) == input.Limit {
			next := input.Offset + input.Limit
			result.NextOffset = &next
			break
		}
		var item productSummary
		if err := rows.Scan(&item.ID, &item.Name, &item.CategoryID, &item.Category); err != nil {
			return productSearchResult{}, mcpStorageError(err)
		}
		result.Items = append(result.Items, item)
	}
	return result, mcpStorageError(rows.Err())
}

func (data *store) getMCPProduct(ctx context.Context, input productLookup) (product, error) {
	if err := validMCPID(input.ProductID); err != nil {
		return product{}, err
	}
	items, err := data.products(ctx, input.ProductID)
	if err != nil {
		return product{}, mcpStorageError(err)
	}
	if len(items) == 0 {
		return product{}, mcpStorageError(sql.ErrNoRows)
	}
	return items[0], nil
}

func (data *store) createMCPProduct(ctx context.Context, input newProduct) (product, error) {
	item := product{
		Name: input.Name, CategoryID: input.CategoryID, Description: input.Description,
		Logistics: input.Logistics, Images: []int64{}, SKUs: make([]sku, 0, len(input.SKUs)),
	}
	for _, entry := range input.SKUs {
		item.SKUs = append(item.SKUs, entry.sku())
	}
	if err := item.validate(); err != nil {
		return product{}, err
	}
	err := data.saveProduct(ctx, &item, nil, nil)
	return item, mcpStorageError(err)
}

func (data *store) changeMCPProduct(ctx context.Context, id int64, revision *int64, edit func(*product) error) (product, error) {
	if err := validMCPID(id); err != nil {
		return product{}, err
	}
	if revision != nil && *revision < 1 {
		return product{}, errors.New("商品版本号须为正整数")
	}
	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return product{}, mcpStorageError(err)
	}
	defer tx.Rollback()
	items, err := readProducts(ctx, tx, id)
	if err != nil {
		return product{}, mcpStorageError(err)
	}
	if len(items) == 0 {
		return product{}, mcpStorageError(sql.ErrNoRows)
	}
	item := items[0]
	if revision != nil && *revision != item.Revision {
		return product{}, errProductConflict
	}
	if err := edit(&item); err != nil {
		return product{}, err
	}
	if err := item.validate(); err != nil {
		return product{}, err
	}
	if err := writeProduct(ctx, tx, &item, productImageChanges{}); err != nil {
		return product{}, mcpStorageError(err)
	}
	return item, mcpStorageError(tx.Commit())
}

func (data *store) updateMCPProduct(ctx context.Context, input productChanges) (product, error) {
	return data.changeMCPProduct(ctx, input.ProductID, input.Revision, func(item *product) error {
		assignIfSet(&item.Name, input.Name)
		assignIfSet(&item.Description, input.Description)
		if input.CategoryID != nil {
			item.CategoryID, item.Category = *input.CategoryID, ""
		}
		if input.Logistics != nil {
			item.Logistics = input.Logistics.apply(item.Logistics)
		}
		return nil
	})
}

func (data *store) addMCPSKU(ctx context.Context, input skuAddition) (product, error) {
	return data.changeMCPProduct(ctx, input.ProductID, input.Revision, func(item *product) error {
		item.SKUs = append(item.SKUs, input.SKU.sku())
		return nil
	})
}

func (input skuChanges) targetSKU(skus []sku) (*sku, error) {
	if input.SKUNumber != nil {
		n := *input.SKUNumber
		if n < 1 || n > len(skus) || skus[n-1].Code != input.SKUCode {
			return nil, errors.New("未找到匹配的 SKU，请用 get_product 核对 SKU 序号和编码")
		}
		return &skus[n-1], nil
	}
	var match *sku
	for i := range skus {
		if skus[i].Code != input.SKUCode {
			continue
		}
		if match != nil {
			return nil, errors.New("SKU 编码重复，请用 get_product 核对目标规格后提供 skuNumber 和 revision")
		}
		match = &skus[i]
	}
	if match == nil {
		return nil, mcpStorageError(sql.ErrNoRows)
	}
	return match, nil
}

func (data *store) updateMCPSKU(ctx context.Context, input skuChanges) (product, error) {
	if input.SKUNumber != nil && input.Revision == nil {
		return product{}, errors.New("按 SKU 序号修改时，请提供 get_product 返回的商品版本号（revision）")
	}
	return data.changeMCPProduct(ctx, input.ProductID, input.Revision, func(item *product) error {
		entry, err := input.targetSKU(item.SKUs)
		if err != nil {
			return err
		}
		assignIfSet(&entry.Code, input.Code)
		assignIfSet(&entry.Name, input.Name)
		assignIfSet(&entry.Cost, input.Cost)
		assignIfSet(&entry.Notes, input.Notes)
		return updateMCPSKUOverrides(&entry.Overrides, input.Overrides, input.ClearOverrides)
	})
}

func updateMCPSKUOverrides(current, changes *logisticsOverrides, clear []string) error {
	if changes != nil {
		if changes.Weight != nil {
			current.Weight = changes.Weight
		}
		if changes.Package != nil {
			current.Package = changes.Package
		}
		if changes.Carton != nil {
			current.Carton = changes.Carton
		}
		if changes.UnitsPerCarton != nil {
			current.UnitsPerCarton = changes.UnitsPerCarton
		}
	}
	for _, field := range clear {
		switch field {
		case "weight":
			current.Weight = nil
		case "package":
			current.Package = nil
		case "carton":
			current.Carton = nil
		case "unitsPerCarton":
			current.UnitsPerCarton = nil
		default:
			return errors.New("物流覆盖字段须为 weight、package、carton 或 unitsPerCarton")
		}
	}
	return nil
}

func (data *store) saveMCPCategory(ctx context.Context, input categoryChanges) (category, error) {
	if input.CategoryID != 0 {
		if err := validMCPID(input.CategoryID); err != nil {
			return category{}, err
		}
	}
	item := category{ID: input.CategoryID, Name: input.Name}
	if err := item.validate(); err != nil {
		return category{}, err
	}
	err := data.saveCategory(ctx, &item)
	return item, mcpStorageError(err)
}
