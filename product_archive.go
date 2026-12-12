package main

import (
	"archive/zip"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/gin-gonic/gin"
)

const (
	archiveManifestName   = "farshore-products.json"
	productArchiveVersion = 1
	maxArchiveProducts    = 1000
	maxArchiveBytes       = 512 << 20
)

var (
	errInvalidArchive  = errors.New("商品包无效")
	errArchiveProduct  = errors.New("无法导出商品")
	errArchiveTooLarge = errors.New("商品包超过 512 MiB，请分批导出")
	errArchiveConflict = errors.New("无法确定要覆盖的商品")
)

type archiveManifest struct {
	Version      int `json:"version"`
	ProductCount int `json:"productCount"`
}

// Only portable fields go on the wire. CoverID and SKU image IDs refer to ZIP
// members, not rows in either device's database.
type archivedProduct struct {
	Name        string    `json:"name"`
	Category    string    `json:"category,omitempty"`
	Description string    `json:"description,omitempty"`
	Logistics   logistics `json:"logistics"`
	SKUs        []sku     `json:"skus"`
	CoverID     int64     `json:"coverId,omitempty"`
}

func (record *archivedProduct) visitImages(visit func(ref *int64, skuCode string) error) error {
	if record.CoverID != 0 {
		if err := visit(&record.CoverID, ""); err != nil {
			return err
		}
	}
	for i := range record.SKUs {
		if ref := &record.SKUs[i].ImageID; *ref != 0 {
			if err := visit(ref, record.SKUs[i].Code); err != nil {
				return err
			}
		}
	}
	return nil
}

func archiveProductName(n int) string  { return "products/" + strconv.Itoa(n) + ".json" }
func archiveImageName(id int64) string { return "images/" + strconv.FormatInt(id, 10) }

func (data *store) exportProductArchive(c *gin.Context) {
	var selection struct {
		IDs []int64 `json:"ids"`
	}
	if err := readJSON(c, &selection); err != nil {
		badRequest(c, err)
		return
	}
	if len(selection.IDs) == 0 || len(selection.IDs) > maxArchiveProducts {
		badRequest(c, fmt.Errorf("每次请选择 1–%d 个商品", maxArchiveProducts))
		return
	}
	seen := make(map[int64]bool, len(selection.IDs))
	for _, id := range selection.IDs {
		if id <= 0 || seen[id] {
			badRequest(c, errors.New("所选商品编号无效或重复"))
			return
		}
		seen[id] = true
	}

	// Finish the snapshot before sending headers: a missing product or a size
	// limit must not produce a successful download of a partial ZIP.
	file, err := os.CreateTemp("", "farshore-products-*.zip")
	if err != nil {
		storageError(c, err)
		return
	}
	defer os.Remove(file.Name())
	defer file.Close()
	if err := data.writeProductArchive(c.Request.Context(), file, selection.IDs); err != nil {
		archiveError(c, err)
		return
	}
	info, err := file.Stat()
	if err != nil {
		storageError(c, err)
		return
	}
	if info.Size() > maxArchiveBytes {
		archiveError(c, errArchiveTooLarge)
		return
	}
	c.Header("Content-Type", "application/zip")
	c.Header("Content-Disposition", `attachment; filename="farshore-products.zip"`)
	http.ServeContent(c.Writer, c.Request, "farshore-products.zip", info.ModTime(), file)
}

func (data *store) writeProductArchive(ctx context.Context, dst io.Writer, ids []int64) error {
	tx, err := data.db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return err
	}
	defer tx.Rollback()
	w := zip.NewWriter(dst)
	remaining := int64(maxArchiveBytes)
	add := func(name string, method uint16, content []byte) error {
		remaining -= int64(len(content))
		if remaining < 0 {
			return errArchiveTooLarge
		}
		entry, err := w.CreateHeader(&zip.FileHeader{Name: name, Method: method})
		if err != nil {
			return err
		}
		_, err = entry.Write(content)
		return err
	}
	addJSON := func(name string, value any) error {
		content, err := json.Marshal(value)
		if err != nil {
			return err
		}
		return add(name, zip.Deflate, content)
	}
	if err := addJSON(archiveManifestName, archiveManifest{Version: productArchiveVersion, ProductCount: len(ids)}); err != nil {
		return err
	}
	var imageKey int64
	for pos, id := range ids {
		items, err := readProducts(ctx, tx, id)
		if err != nil {
			return err
		}
		if len(items) == 0 {
			return sql.ErrNoRows
		}
		p := items[0]
		// Legacy records can predate today's validation. Import resolves categories by name alone.
		p.CategoryID = 0
		if err := p.validate(); err != nil {
			return fmt.Errorf("%w「%s」（编号 %d）。%v", errArchiveProduct, p.Name, id, err)
		}
		record := archivedProduct{Name: p.Name, Category: p.Category, Description: p.Description, Logistics: p.Logistics, SKUs: p.SKUs}
		if len(p.Images) > 0 {
			record.CoverID = p.Images[0]
		}
		if err := record.visitImages(func(ref *int64, code string) error {
			var content []byte
			if err := tx.QueryRowContext(ctx, `SELECT content FROM images WHERE product_id=? AND id=?`, id, *ref).Scan(&content); err != nil {
				return err
			}
			if _, err := productImageFormat(content); err != nil {
				field := "封面"
				if code != "" {
					field = "SKU「" + code + "」的图片"
				}
				return fmt.Errorf("%w「%s」（编号 %d），请更换%s。%v", errArchiveProduct, p.Name, id, field, err)
			}
			imageKey++
			*ref = imageKey
			return add(archiveImageName(imageKey), zip.Store, content)
		}); err != nil {
			return err
		}
		if err := addJSON(archiveProductName(pos+1), record); err != nil {
			return err
		}
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	return w.Close()
}

type archiveImportResult struct {
	Created     int `json:"created"`
	Overwritten int `json:"overwritten"`
	Skipped     int `json:"skipped"`
	Imported    int `json:"imported"` // records written (created + overwritten)
}

func (data *store) importProductArchive(c *gin.Context) {
	c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, maxArchiveBytes+(1<<20))
	if err := c.Request.ParseMultipartForm(1 << 20); err != nil {
		var limit *http.MaxBytesError
		if errors.As(err, &limit) {
			archiveError(c, errArchiveTooLarge)
		} else {
			badRequest(c, errors.New("无法读取上传的 ZIP 商品包"))
		}
		return
	}
	defer c.Request.MultipartForm.RemoveAll()
	archives := c.Request.MultipartForm.File["archive"]
	if len(archives) != 1 {
		badRequest(c, errors.New("请选择一个 ZIP 商品包"))
		return
	}
	policy, err := multipartText(c.Request, "onConflict", "skip")
	if err != nil {
		badRequest(c, err)
		return
	}
	if policy != "skip" && policy != "overwrite" {
		badRequest(c, errors.New("已有商品的处理方式须为 skip（跳过）或 overwrite（覆盖）"))
		return
	}
	file, err := archives[0].Open()
	if err != nil {
		storageError(c, err)
		return
	}
	defer file.Close()
	result, err := data.restoreProductArchive(c.Request.Context(), file, archives[0].Size, policy == "overwrite")
	if err != nil {
		archiveError(c, err)
		return
	}
	status := http.StatusOK
	if result.Created > 0 {
		status = http.StatusCreated
	}
	c.JSON(status, result)
}

// Members are consumed exactly once, by generated names only. Nothing from the
// archive is extracted to a filesystem path.
type archiveMembers map[string]*zip.File

func (files archiveMembers) take(name string, limit uint64) (io.ReadCloser, error) {
	file := files[name]
	if file == nil || file.UncompressedSize64 > limit {
		return nil, fmt.Errorf("%w：%s 缺失、重复引用或过大", errInvalidArchive, name)
	}
	delete(files, name)
	r, err := file.Open()
	if err != nil {
		return nil, fmt.Errorf("%w：无法打开 %s", errInvalidArchive, name)
	}
	return r, nil
}

func (files archiveMembers) readJSON(name string, value any) error {
	r, err := files.take(name, maxProductJSONSize)
	if err != nil {
		return err
	}
	defer r.Close()
	if err := decodeJSON(r, value); err != nil {
		return fmt.Errorf("%w：无法读取 %s", errInvalidArchive, name)
	}
	return nil
}

func (files archiveMembers) image(id int64) (upload, error) {
	r, err := files.take(archiveImageName(id), maxImageSize)
	if err != nil {
		return upload{}, err
	}
	defer r.Close()
	file, err := readProductImage(r)
	if err != nil {
		return upload{}, fmt.Errorf("%w：%v", errInvalidArchive, err)
	}
	return file, nil
}

func (data *store) restoreProductArchive(ctx context.Context, src io.ReaderAt, size int64, overwrite bool) (*archiveImportResult, error) {
	if size > maxArchiveBytes {
		return nil, errArchiveTooLarge
	}
	z, err := zip.NewReader(src, size)
	if err != nil || len(z.File) > 1+maxArchiveProducts*(maxSKUs+2) {
		return nil, fmt.Errorf("%w：请选择从「商品档案」导出的 ZIP 文件", errInvalidArchive)
	}
	files := make(archiveMembers, len(z.File))
	remaining := uint64(maxArchiveBytes)
	for _, f := range z.File {
		if f.UncompressedSize64 > remaining {
			return nil, errArchiveTooLarge
		}
		remaining -= f.UncompressedSize64
		if files[f.Name] != nil || !f.Mode().IsRegular() {
			return nil, errInvalidArchive
		}
		files[f.Name] = f
	}
	var index archiveManifest
	if err := files.readJSON(archiveManifestName, &index); err != nil {
		return nil, err
	}
	if index.Version != productArchiveVersion {
		return nil, fmt.Errorf("%w：不支持版本 %d，请确认两台设备的远岸版本兼容", errInvalidArchive, index.Version)
	}
	if index.ProductCount < 1 || index.ProductCount > maxArchiveProducts {
		return nil, fmt.Errorf("%w：商品数量须为 1–%d", errInvalidArchive, maxArchiveProducts)
	}

	tx, err := data.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	var result archiveImportResult
	var written map[int64]bool
	if overwrite {
		written = make(map[int64]bool, index.ProductCount)
	}
	for n := 1; n <= index.ProductCount; n++ {
		var input struct {
			archivedProduct
			SKUs []skuInput `json:"skus"`
		}
		if err := files.readJSON(archiveProductName(n), &input); err != nil {
			return nil, err
		}
		record := input.archivedProduct
		record.SKUs, err = parseSKUs(input.SKUs)
		if err != nil {
			return nil, fmt.Errorf("%w：第 %d 个商品：%v", errInvalidArchive, n, err)
		}
		item := product{Name: record.Name, Category: record.Category, Description: record.Description, Logistics: record.Logistics, SKUs: record.SKUs}
		if record.CoverID != 0 {
			item.Images = []int64{record.CoverID}
		}
		if err := item.validate(); err != nil {
			return nil, fmt.Errorf("%w：第 %d 个商品：%v", errInvalidArchive, n, err)
		}
		// Device-local IDs are not portable. A second match is enough to rule
		// out a safe overwrite; never choose one of several local namesakes.
		var matches int
		err := eachRow(ctx, tx, `SELECT p.id, p.revision FROM products p
			LEFT JOIN categories c ON c.id=p.category_id
			WHERE p.name=? AND COALESCE(c.name, '')=? LIMIT 2`,
			[]any{item.Name, item.Category}, func(rows *sql.Rows) error {
				matches++
				return rows.Scan(&item.ID, &item.Revision)
			})
		if err != nil {
			return nil, err
		}
		switch {
		case matches == 0:
			result.Created++
		case !overwrite:
			// A skipped record still has to belong to a complete, valid ZIP.
			if err := record.visitImages(func(ref *int64, _ string) error {
				_, err := files.image(*ref)
				return err
			}); err != nil {
				return nil, err
			}
			result.Skipped++
			continue
		case matches > 1 || written[item.ID]:
			return nil, fmt.Errorf("%w：本机或商品包内有多条同分类的「%s」。本次未导入，请区分重名商品或选择跳过", errArchiveConflict, item.Name)
		default:
			result.Overwritten++
		}
		if item.ID == 0 && item.Category != "" {
			if _, err := tx.ExecContext(ctx, `INSERT INTO categories(name) VALUES (?) ON CONFLICT(name) DO NOTHING`, item.Category); err != nil {
				return nil, err
			}
		}
		if err := writeProduct(ctx, tx, &item, productImageChanges{archiveImage: files.image}); err != nil {
			return nil, err
		}
		if overwrite {
			written[item.ID] = true
		}
	}
	if len(files) != 0 {
		return nil, fmt.Errorf("%w：包含未引用的文件", errInvalidArchive)
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	result.Imported = result.Created + result.Overwritten
	return &result, nil
}

func archiveError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errArchiveConflict):
		c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
	case errors.Is(err, errArchiveTooLarge):
		c.JSON(http.StatusRequestEntityTooLarge, gin.H{"error": err.Error()})
	case errors.Is(err, errInvalidArchive), errors.Is(err, errArchiveProduct):
		badRequest(c, err)
	default:
		storageError(c, err)
	}
}
