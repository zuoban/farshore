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
	"log"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func newRouter(data *store, gate *access, rates *exchangeRates) (*gin.Engine, error) {
	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	if err := router.SetTrustedProxies(nil); err != nil {
		return nil, err
	}
	router.Use(gin.Recovery(), requestHeaders)
	for _, asset := range []struct{ route, file, mediaType string }{
		{"/", "web/index.html", "text/html; charset=utf-8"},
		{"/app.css", "web/app.css", "text/css; charset=utf-8"},
		{"/app.js", "web/app.js", "text/javascript; charset=utf-8"},
	} {
		content, err := webFiles.ReadFile(asset.file)
		if err != nil {
			return nil, err
		}
		router.Match([]string{http.MethodGet, http.MethodHead}, asset.route, func(ctx *gin.Context) {
			ctx.Header("Cache-Control", "no-cache")
			ctx.Data(http.StatusOK, asset.mediaType, content)
		})
	}
	api := router.Group("/api")
	api.Use(func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		ctx.Next()
	})
	api.GET("/session", gate.status)
	api.POST("/session", gate.login)
	api.DELETE("/session", gate.logout)

	private := api.Group("")
	private.Use(gate.protect)
	private.GET("/products", data.listProducts)
	private.POST("/products", data.writeProduct)
	private.PUT("/products/:id", data.writeProduct)
	private.DELETE("/products/:id", data.deleteProduct)
	private.GET("/products/:id/quotes", data.productQuotes)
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
	return router, nil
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
	items, err := data.products(ctx.Request.Context(), 0)
	if err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, items)
}

func (data *store) writeProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	ctx.Request.Body = http.MaxBytesReader(ctx.Writer, ctx.Request.Body, maxProductFormSize)
	if err := ctx.Request.ParseMultipartForm(8 << 20); err != nil {
		badRequest(ctx, errors.New("无法读取商品表单，请检查图片数量和大小"))
		return
	}
	form := ctx.Request.MultipartForm
	defer form.RemoveAll()
	payload := ctx.Request.FormValue("product")
	var input struct {
		product
		CategoryID *int64 `json:"categoryId"`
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
	if item.Images == nil {
		item.Images = []int64{}
	}
	if err := item.validate(); err != nil {
		badRequest(ctx, err)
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
	content, err := io.ReadAll(io.LimitReader(file, maxImageSize+1))
	if err != nil || len(content) > maxImageSize {
		return upload{}, errors.New("无法读取图片或图片超过 5 MB")
	}
	config, format, err := image.DecodeConfig(bytes.NewReader(content))
	if err != nil || config.Width < 1 || config.Height < 1 || config.Width > 16000 || config.Height > 16000 ||
		int64(config.Width)*int64(config.Height) > 40_000_000 {
		return upload{}, errors.New("请上传 JPG、PNG 或 GIF 图片，且像素总数不超过 4000 万")
	}
	return upload{"image/" + format, content}, nil
}

func (data *store) deleteProduct(ctx *gin.Context) {
	id, ok := writeID(ctx)
	if !ok {
		return
	}
	if err := changed(data.db.ExecContext(ctx.Request.Context(), `DELETE FROM products WHERE id=?`, id)); err != nil {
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
	var profile market
	if err := readJSON(ctx, &profile); err != nil {
		badRequest(ctx, err)
		return
	}
	profile.ID = id
	if err := profile.validate(); err != nil {
		badRequest(ctx, err)
		return
	}
	if err := data.saveMarket(ctx.Request.Context(), &profile); err != nil {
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
	request := ctx.Request.Context()
	items, err := data.products(request, id)
	if err != nil {
		storageError(ctx, err)
		return
	}
	if len(items) == 0 {
		storageError(ctx, sql.ErrNoRows)
		return
	}
	item := items[0]
	code := ctx.Query("sku")
	for _, entry := range item.SKUs {
		if entry.Code == code {
			profiles, err := data.markets(request)
			if err != nil {
				storageError(ctx, err)
				return
			}
			logistics := entry.Overrides.apply(item.Logistics)
			volume := cartonVolume(logistics.Carton)
			quotes := make([]quote, 0, len(profiles))
			for _, profile := range profiles {
				quotes = append(quotes, calculateQuote(entry.Cost, logistics.UnitsPerCarton, volume, profile))
			}
			ctx.JSON(http.StatusOK, gin.H{
				"cartonCbm": floatValue(volume), "unitsPerCarton": logistics.UnitsPerCarton,
				"purchaseCost": entry.Cost, "quotes": quotes,
			})
			return
		}
	}
	storageError(ctx, sql.ErrNoRows)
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
	if errors.Is(err, sql.ErrNoRows) {
		ctx.JSON(http.StatusNotFound, gin.H{"error": "未找到记录"})
		return
	}
	log.Print(fmt.Errorf("%s %s: %w", ctx.Request.Method, ctx.FullPath(), err))
	ctx.JSON(http.StatusInternalServerError, gin.H{"error": "处理请求失败，请稍后重试"})
}
