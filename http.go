package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"io/fs"
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func newRouter(data *store, gate *access, rates *exchangeRates, mcpToken string, devFiles fs.FS) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	router.Use(gin.Recovery(), requestHeaders)
	if err := registerWebAssets(router, devFiles); err != nil {
		return nil, err
	}
	api := router.Group("/api")
	api.Use(func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		ctx.Next()
	})
	api.GET("/session", func(ctx *gin.Context) {
		authenticated := gate.authenticated(ctx)
		status := gin.H{"required": gate.required, "authenticated": authenticated}
		if authenticated {
			status["workspaceId"] = data.workspaceID
		}
		ctx.JSON(http.StatusOK, status)
	})
	api.POST("/session", gate.login)
	api.DELETE("/session", gate.logout)

	private := api.Group("")
	private.Use(gate.protect, data.checkQuery)
	private.GET("/products", uniqueQueryParams("summary"), data.listProducts)
	private.POST("/products", data.writeProduct)
	private.POST("/products/export", data.exportProductArchive)
	private.POST("/products/import", data.importProductArchive)
	private.GET("/products/:id", data.getProduct)
	private.PUT("/products/:id", data.writeProduct)
	private.DELETE("/products/:id", data.deleteProduct)
	private.POST("/products/:id/copy", data.copyProduct)
	private.GET("/products/:id/quotes", uniqueQueryParams("sku", "skuNumber"), data.productQuotes)
	private.GET("/products/:id/quotes.csv", data.exportProductQuotes)
	private.GET("/sku-label-qr", uniqueQueryParams("code", "size"), skuLabelQR)
	private.POST("/order-profit", data.calculateOrderProfit)
	private.GET("/purchase-orders", uniqueQueryParams("q", "from", "to", "offset"), data.listPurchaseOrders)
	private.POST("/purchase-orders", data.writePurchaseOrder)
	private.POST("/purchase-orders/customs.xlsx", data.exportPurchaseCustomsBatch)
	private.GET("/purchase-orders/:id", data.getPurchaseOrder)
	private.GET("/purchase-orders/:id/labels.xlsx", data.exportPurchaseLabels)
	private.GET("/purchase-orders/:id/customs.xlsx", data.exportPurchaseCustoms)
	private.PUT("/purchase-orders/:id", data.writePurchaseOrder)
	private.GET("/categories", data.listCategories)
	private.POST("/categories", data.writeCategory)
	private.PUT("/categories/:id", data.writeCategory)
	private.DELETE("/categories/:id", data.deleteCategory)
	private.GET("/images/:id", data.getImage)
	private.GET("/markets", data.listMarkets)
	private.POST("/markets", data.writeMarket)
	private.PUT("/markets/:id", data.writeMarket)
	private.DELETE("/markets/:id", data.deleteMarket)
	private.GET("/exchange-rates", data.listExchangeRates)
	private.PUT("/exchange-rates/:currency", data.writeExchangeRate)
	private.POST("/exchange-rates/sync", rates.syncExchangeRates)
	private.GET("/shipping-marks", data.listShippingMarks)
	private.POST("/shipping-marks", data.writeShippingMark)
	private.PUT("/shipping-marks/:id", data.writeShippingMark)
	private.DELETE("/shipping-marks/:id", data.deleteShippingMark)
	registerMCP(router, private, data, rates, mcpToken)
	return router, nil
}

// URL.Query silently drops malformed pairs, including workspace and revision guards.
func (data *store) checkQuery(ctx *gin.Context) {
	query, err := url.ParseQuery(ctx.Request.URL.RawQuery)
	if err != nil {
		ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "查询参数格式有误"})
		return
	}
	for _, name := range []string{"workspace", "revision"} {
		if len(query[name]) > 1 {
			ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "查询参数 " + name + " 不能重复"})
			return
		}
	}
	if ids, present := query["workspace"]; present && ids[0] != data.workspaceID {
		ctx.AbortWithStatusJSON(http.StatusPreconditionFailed, gin.H{"error": "工作台已切换数据库，请刷新页面后重试"})
		return
	}
	ctx.Next()
}

// Gin's scalar query helpers take the first value even when later values disagree.
func uniqueQueryParams(names ...string) gin.HandlerFunc {
	return func(ctx *gin.Context) {
		for _, name := range names {
			if len(ctx.QueryArray(name)) > 1 {
				ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "查询参数 " + name + " 不能重复"})
				return
			}
		}
		ctx.Next()
	}
}

// After checkQuery, (0, true) means omitted. Explicit zero is always invalid.
func queryRevision(ctx *gin.Context) (int64, bool) {
	raw, present := ctx.GetQuery("revision")
	if !present {
		return 0, true
	}
	revision, err := strconv.ParseInt(raw, 10, 64)
	return revision, err == nil && revision > 0
}

func requestHeaders(ctx *gin.Context) {
	ctx.Header("X-Content-Type-Options", "nosniff")
	ctx.Header("Referrer-Policy", "same-origin")
	ctx.Header("Content-Security-Policy", "default-src 'self'; img-src 'self' blob:; object-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action 'self'")
	switch ctx.Request.Method {
	case http.MethodPost, http.MethodPut, http.MethodDelete:
		if origin := ctx.GetHeader("Origin"); origin != "" {
			parsed, err := url.Parse(origin)
			if err != nil || !strings.EqualFold(parsed.Host, ctx.Request.Host) ||
				(parsed.Scheme != "https" && parsed.Scheme != "http") {
				ctx.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "请求来源不匹配"})
				return
			}
		}
	}
	ctx.Next()
}

func (data *store) listProducts(ctx *gin.Context) {
	if ctx.Query("summary") == "1" {
		items, err := data.productList(ctx.Request.Context())
		if err != nil {
			storageError(ctx, err)
			return
		}
		ctx.JSON(http.StatusOK, items)
		return
	}
	items, err := data.products(ctx.Request.Context(), 0)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, items)
}

func (data *store) getProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	items, err := data.products(ctx.Request.Context(), id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	if len(items) == 0 {
		storageError(ctx, sql.ErrNoRows)
		return
	}
	ctx.JSON(http.StatusOK, items[0])
}

func (data *store) copyProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	item, err := data.duplicateProduct(ctx.Request.Context(), id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusCreated, item)
}

// ParseMultipartForm merges query and body values into Form. Only the multipart
// text field may supply product data or authorize an archive overwrite.
func multipartText(r *http.Request, name, fallback string) (string, error) {
	values := r.MultipartForm.Value[name]
	if len(r.Form[name]) != len(values) || len(values) > 1 || len(r.MultipartForm.File[name]) != 0 {
		return "", fmt.Errorf("请仅在表单中提交一个 %s 文本字段", name)
	}
	if len(values) == 0 {
		return fallback, nil
	}
	return values[0], nil
}

func (data *store) writeProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxProductFormSize)
	if err := ctx.Request.ParseMultipartForm(8 << 20); err != nil {
		var tooLarge *http.MaxBytesError
		if errors.As(err, &tooLarge) {
			ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "商品表单超出 50 MiB，请减少本次上传的图片"})
			return
		}
		badRequest(ctx, errors.New("无法读取商品表单，请检查图片数量和大小"))
		return
	}
	form := ctx.Request.MultipartForm
	defer form.RemoveAll()
	if len(ctx.Request.Form["revision"]) != 0 || len(form.File["revision"]) != 0 {
		badRequest(ctx, errors.New("保存商品时请只在 product 的 JSON 中提供 revision"))
		return
	}
	payload, err := multipartText(ctx.Request, "product", "")
	if err != nil {
		badRequest(ctx, err)
		return
	}
	var input struct {
		product
		CategoryID *int64        `json:"categoryId"`
		SKUs       []skuInput    `json:"skus"`
		Revision   revisionInput `json:"revision"`
	}
	if len(payload) > maxProductJSONSize || decodeJSON(strings.NewReader(payload), &input) != nil {
		badRequest(ctx, errors.New("无法读取商品信息"))
		return
	}
	item := input.product
	if input.CategoryID != nil {
		item.CategoryID = *input.CategoryID
		item.Category = ""
	}
	item.ID = id
	item.Revision = input.Revision.value
	if id == 0 && item.Revision != 0 {
		badRequest(ctx, errors.New("新增商品时请省略版本号，或只传一次 0"))
		return
	}
	if item.Revision < 0 {
		badRequest(ctx, errors.New("商品版本号须为正整数，且不能重复提供"))
		return
	}
	if id != 0 && item.Revision == 0 {
		ctx.JSON(http.StatusPreconditionRequired, gin.H{"error": "请先读取最新商品，保存时须提供其版本号"})
		return
	}
	item.SKUs, err = parseSKUs(input.SKUs)
	if err != nil {
		badRequest(ctx, err)
		return
	}
	if item.Images == nil {
		item.Images = []int64{}
	}
	if err := item.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	var imageBytes int64
	for _, uploads := range form.File {
		for _, file := range uploads {
			imageBytes += file.Size
		}
	}
	if imageBytes > maxProductImages {
		ctx.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": "本次上传的图片合计不能超过 48 MiB"})
		return
	}
	files := form.File["images"]
	if len(item.Images)+len(files) > 1 {
		badRequest(ctx, errors.New("每个 SPU 最多保存一张封面"))
		return
	}
	var cover *upload
	if len(files) == 1 {
		uploaded, err := readUpload(files[0])
		if err != nil {
			badRequest(ctx, err)
			return
		}
		cover = &uploaded
	}
	skuUploads := make(map[int]upload)
	for field, files := range form.File {
		if field == "images" {
			continue
		}
		index, err := strconv.Atoi(strings.TrimPrefix(field, "sku-image-"))
		if err != nil || index < 0 || index >= len(item.SKUs) || field != "sku-image-"+strconv.Itoa(index) ||
			len(files) != 1 || item.SKUs[index].ImageID != 0 {
			badRequest(ctx, errors.New("每个 SKU 最多保留或上传一张图片"))
			return
		}
		uploaded, err := readUpload(files[0])
		if err != nil {
			badRequest(ctx, err)
			return
		}
		skuUploads[index] = uploaded
	}
	if err := data.saveProduct(ctx.Request.Context(), &item, cover, skuUploads); err != nil {
		if errors.Is(err, errInvalidImages) || errors.Is(err, errMissingCategory) {
			badRequest(ctx, err)
			return
		}
		storageError(ctx, err)
		return
	}
	ctx.JSON(writeStatus(id), item)
}

func readUpload(header *multipart.FileHeader) (upload, error) {
	if header.Size > maxImageSize {
		return upload{}, errors.New("单张图片最多 5 MB")
	}
	file, err := header.Open()
	if err != nil {
		return upload{}, errors.New("无法读取上传的图片")
	}
	defer file.Close()
	return readProductImage(file)
}

func readProductImage(file io.Reader) (upload, error) {
	content, err := io.ReadAll(io.LimitReader(file, maxImageSize+1))
	if err != nil {
		return upload{}, errors.New("无法读取图片")
	}
	format, err := productImageFormat(content)
	if err != nil {
		return upload{}, err
	}
	return upload{"image/" + format, content}, nil
}

func productImageFormat(content []byte) (string, error) {
	if len(content) > maxImageSize {
		return "", errors.New("单张图片最多 5 MB")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if format == "webp" {
		// Use the full WebP container validation for both still and animated uploads.
		err = image.ErrFormat
	}
	if err == image.ErrFormat {
		if width, height := webPDimensions(content); width > 0 && height > 0 {
			config.Width, config.Height, format, err = width, height, "webp", nil
		}
	}
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16000 || config.Height > 16000 ||
		int64(config.Width)*int64(config.Height) > 40_000_000 {
		return "", errors.New("请上传 JPG、PNG、GIF 或 WebP 图片，且像素总数不超过 4000 万")
	}
	return format, nil
}

func (data *store) deleteProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	revision, valid := queryRevision(ctx)
	if !valid || revision == 0 {
		ctx.JSON(http.StatusPreconditionRequired, gin.H{"error": "请先读取最新商品，删除时须提供其版本号"})
		return
	}
	if err := data.removeProduct(ctx.Request.Context(), id, revision); err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (data *store) getImage(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	var file upload
	err := data.db.QueryRowContext(ctx.Request.Context(), `SELECT media_type, content FROM images WHERE id=?`, id).
		Scan(&file.mediaType, &file.content)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Data(http.StatusOK, file.mediaType, file.content)
}

func (data *store) listCategories(ctx *gin.Context) {
	items, err := data.categories(ctx.Request.Context())
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, items)
}

func (data *store) writeCategory(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	var item category
	if err := readJSON(ctx, &item); err != nil {
		badRequest(ctx, err)
		return
	}
	item.ID = id
	if err := item.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := data.saveCategory(ctx.Request.Context(), &item); err != nil {
		if errors.Is(err, errDuplicateCategory) {
			ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		} else {
			storageError(ctx, err)
		}
		return
	}
	ctx.JSON(writeStatus(id), item)
}

func (data *store) deleteCategory(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	if err := data.removeCategory(ctx.Request.Context(), id); err != nil {
		if errors.Is(err, errCategoryInUse) {
			ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		} else {
			storageError(ctx, err)
		}
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (data *store) listMarkets(ctx *gin.Context) {
	profiles, err := data.markets(ctx.Request.Context())
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, profiles)
}

func (data *store) writeMarket(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	var input struct {
		market
		FixedFee *float64 `json:"fixedFee"`
	}
	if err := readJSON(ctx, &input); err != nil {
		badRequest(ctx, err)
		return
	}
	// Until conversion, GET exposes zero instead of the original foreign-currency fee.
	if input.FixedFeePending {
		badRequest(ctx, errors.New("请重新读取固定成本的折算结果，或移除 fixedFeePending 并在 fixedFee 中填写人民币金额"))
		return
	}
	profile := &input.market
	profile.ID = id
	if input.FixedFee != nil {
		profile.FixedFee = *input.FixedFee
	} else if id != 0 {
		badRequest(ctx, errors.New("更新市场平台时请填写单件固定成本（fixedFee，CNY），无固定成本请填 0"))
		return
	}
	if err := profile.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := data.saveMarket(ctx.Request.Context(), profile); err != nil {
		if errors.Is(err, errMissingExchangeRate) {
			badRequest(ctx, err)
		} else {
			storageError(ctx, err)
		}
		return
	}
	ctx.JSON(writeStatus(id), profile)
}

func (data *store) listExchangeRates(ctx *gin.Context) {
	rates, err := data.exchangeRates(ctx.Request.Context())
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, rates)
}

func (data *store) writeExchangeRate(ctx *gin.Context) {
	var rate exchangeRate
	if err := readJSON(ctx, &rate); err != nil {
		badRequest(ctx, err)
		return
	}
	rate.Currency = ctx.Param("currency")
	if err := rate.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := data.saveExchangeRate(ctx.Request.Context(), &rate); err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, rate)
}

func (service *exchangeRates) syncExchangeRates(ctx *gin.Context) {
	err := service.sync(ctx.Request.Context())
	switch {
	case errors.Is(err, errExchangeSyncBusy):
		ctx.JSON(http.StatusConflict, gin.H{"error": errExchangeSyncBusy.Error()})
	case errors.Is(err, errExchangeUnavailable):
		ctx.JSON(http.StatusBadGateway, gin.H{"error": errExchangeUnavailable.Error()})
	case err != nil:
		storageError(ctx, err)
	default:
		service.data.listExchangeRates(ctx)
	}
}

func (data *store) deleteMarket(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	if err := changed(data.db.ExecContext(ctx.Request.Context(), `DELETE FROM markets WHERE id=?`, id)); err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func (data *store) productQuotes(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	selection := quoteSelection{code: ctx.Query("sku")}
	if raw, supplied := ctx.GetQuery("skuNumber"); supplied {
		number, err := strconv.Atoi(raw)
		if err != nil || number < 1 {
			badRequest(ctx, errors.New("SKU 序号须为正整数"))
			return
		}
		selection.number = number
	}
	revision, valid := queryRevision(ctx)
	if !valid || (selection.number != 0 && revision == 0) {
		ctx.JSON(http.StatusPreconditionRequired, gin.H{"error": "请先读取最新商品，按序号报价时须提供其版本号"})
		return
	}
	selection.revision = revision
	result, err := data.quotesForSKU(ctx.Request.Context(), id, selection)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, result)
}

func (data *store) listShippingMarks(ctx *gin.Context) {
	items, err := data.shippingMarks(ctx.Request.Context())
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, items)
}

func (data *store) writeShippingMark(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	if _, present := ctx.GetQuery("revision"); present {
		badRequest(ctx, errors.New("编辑唛头时请在 JSON 中提供版本号"))
		return
	}
	var input struct {
		Name     string           `json:"name"`
		Text     *string          `json:"text"`
		Revision positiveIntInput `json:"revision"`
	}
	if err := readJSON(ctx, &input); err != nil {
		badRequest(ctx, err)
		return
	}
	input.Name = strings.TrimSpace(input.Name)
	if input.Name == "" || !fits(input.Name, 80) {
		badRequest(ctx, errors.New("请输入有效的唛头名称（最多 80 字）"))
		return
	}
	if input.Text == nil {
		badRequest(ctx, errors.New("请提供唛头文本"))
		return
	}
	if id == 0 && input.Revision != 0 {
		badRequest(ctx, errors.New("新增唛头时请勿提供版本号"))
		return
	}
	if input.Revision < 0 {
		badRequest(ctx, errors.New("唛头版本号须为正整数，且不能重复提供"))
		return
	}
	item := shippingMark{ID: id, Name: input.Name, Text: *input.Text, Revision: int64(input.Revision)}
	if err := data.saveShippingMark(ctx.Request.Context(), &item); err != nil {
		shippingMarkWriteError(ctx, item.Revision, err)
		return
	}
	ctx.JSON(writeStatus(id), item)
}

func (data *store) deleteShippingMark(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	// Accept empty legacy JSON bodies, but never silently ignore a revision in the body.
	if ctx.Request.ContentLength != 0 && readJSON(ctx, &struct{}{}) != nil {
		badRequest(ctx, errors.New("删除唛头时请在查询参数中提供版本号，请求体不能包含字段"))
		return
	}
	revision, valid := queryRevision(ctx)
	if !valid {
		badRequest(ctx, errors.New("唛头版本号须为正整数"))
		return
	}
	if err := changed(data.db.ExecContext(ctx.Request.Context(),
		`DELETE FROM shipping_marks WHERE id=?1 AND (?2=0 OR revision=?2)`, id, revision)); err != nil {
		shippingMarkWriteError(ctx, revision, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}

func shippingMarkWriteError(ctx *gin.Context, revision int64, err error) {
	switch {
	case revision > 0 && errors.Is(err, sql.ErrNoRows):
		ctx.JSON(http.StatusConflict, gin.H{"error": "唛头已更新或删除，请核对最新配置", "field": "revision"})
	case errors.Is(err, errDuplicateShippingMark):
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	default:
		storageError(ctx, err)
	}
}

// Product and purchase forms can send zero on creation. Track presence
// separately so a second revision cannot replace even an explicit zero.
type revisionInput struct {
	value int64
	seen  bool
}

func (r *revisionInput) UnmarshalJSON(raw []byte) error {
	value, err := strconv.ParseInt(string(raw), 10, 64)
	if r.seen || err != nil {
		value = -1
	}
	r.value, r.seen = value, true
	return nil
}

// Zero means omitted. Keep malformed or repeated values distinct so validation
// can report the affected field and line instead of silently using a default.
type positiveIntInput int64

func (n *positiveIntInput) UnmarshalJSON(raw []byte) error {
	value, err := strconv.ParseInt(string(raw), 10, 64)
	// The decoder calls this method again for each repeated field.
	if err != nil || value < 1 || *n != 0 {
		*n = -1
	} else {
		*n = positiveIntInput(value)
	}
	return nil
}

func readJSON(ctx *gin.Context, target any) error {
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxJSONSize)
	if err := decodeJSON(ctx.Request.Body, target); err != nil {
		return errors.New("请求数据格式有误或超出大小限制")
	}
	return nil
}

func decodeJSON(source io.Reader, target any) error {
	decoder := json.NewDecoder(source)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return errors.New("JSON 必须只有一个值")
	}
	return nil
}

func writeID(ctx *gin.Context) (int64, bool) {
	value := ctx.Param("id")
	if value == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(value, 10, 64)
	if err != nil || id < 1 {
		badRequest(ctx, errors.New("记录编号无效"))
		return 0, false
	}
	return id, true
}

func writeStatus(id int64) int {
	if id == 0 {
		return http.StatusCreated
	}
	return http.StatusOK
}

func badRequest(ctx *gin.Context, err error) {
	ctx.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
}

func storageError(ctx *gin.Context, err error) {
	if errors.Is(err, errProductConflict) {
		ctx.JSON(http.StatusConflict, gin.H{"error": err.Error()})
		return
	}
	if errors.Is(err, sql.ErrNoRows) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "未找到记录"})
		return
	}
	log.Print(fmt.Errorf("%s %s: %w", ctx.Request.Method, ctx.FullPath(), err))
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "处理请求失败，请稍后重试"})
}
