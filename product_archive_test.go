package main

import (
	"archive/zip"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"io"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestProductArchiveTransfer(t *testing.T) {
	ctx := t.Context()
	device := func() (*store, http.Handler) {
		t.Helper()
		db, err := openStore(filepath.Join(t.TempDir(), "catalog.sqlite"))
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { db.db.Close() })
		router, err := newRouter(db, newAccess("", false), &exchangeRates{data: db}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		return db, router
	}
	source, exporter := device()
	destination, importer := device()
	categoryID := func(db *store, name string) int64 {
		t.Helper()
		group := category{Name: name}
		if err := db.saveCategory(ctx, &group); err != nil {
			t.Fatal(err)
		}
		return group.ID
	}
	shared := categoryID(source, "家居")
	newGroup := categoryID(source, "旅行")
	local := categoryID(destination, "仅本机")
	reused := categoryID(destination, "家居")

	var coverBytes bytes.Buffer
	if err := png.Encode(&coverBytes, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	cover := upload{"image/png", coverBytes.Bytes()}
	webp, err := hex.DecodeString(losslessWebPHex)
	if err != nil {
		t.Fatal(err)
	}
	skuImage := upload{"image/webp", webp}
	makeItem := func(name string, group int64) product {
		return product{Name: name, CategoryID: group, Description: "跨设备保留的说明",
			Logistics: logistics{Weight: 1.2, Package: dimensions{10, 8, 6}, Carton: dimensions{50, 40, 30}, UnitsPerCarton: 16},
			SKUs: []sku{{Code: "BLUE", Name: "蓝色", Cost: 17.5, Notes: "分两层装箱", Overrides: logisticsOverrides{UnitsPerCarton: new(8)}},
				{Code: "AMBER", Name: "琥珀色", Cost: 22.25}},
		}
	}
	selected := makeItem("收纳盒", shared)
	other := makeItem("旅行袋", newGroup)
	other.SKUs[0].Cost = 0
	skipped := makeItem("不要导出", 0)
	existing := makeItem("收纳盒", local)
	existing.Description = "不可被覆盖"
	for _, p := range []*product{&selected, &other, &skipped} {
		if err := source.saveProduct(ctx, p, &cover, map[int]upload{1: skuImage}); err != nil {
			t.Fatal(err)
		}
	}
	if err := destination.saveProduct(ctx, &existing, nil, nil); err != nil {
		t.Fatal(err)
	}

	post := func(handler http.Handler, path, media string, body io.Reader, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/api/products/"+path, body)
		req.Header.Set("Content-Type", media)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s: got %d, want %d: %s", path, res.Code, want, res.Body)
		}
		return res
	}
	for _, ids := range []string{"[]", "[0]", "[1,1]"} {
		post(exporter, "export", "application/json", strings.NewReader(`{"ids":`+ids+`}`), http.StatusBadRequest)
	}
	post(exporter, "export", "application/json", strings.NewReader(`{"ids":[1,999]}`), http.StatusNotFound)

	// An invalid legacy record must stop the download even after a valid product was packed.
	checkInvalid := func(item product, cover *upload, photos map[int]upload, reason string) {
		t.Helper()
		if err := source.saveProduct(ctx, &item, cover, photos); err != nil {
			t.Fatal(err)
		}
		selection := fmt.Sprintf(`{"ids":[%d,%d]}`, selected.ID, item.ID)
		res := post(exporter, "export", "application/json", strings.NewReader(selection), http.StatusBadRequest)
		var problem struct{ Error string }
		if err := json.Unmarshal(res.Body.Bytes(), &problem); err != nil || res.Header().Get("Content-Disposition") != "" ||
			!strings.Contains(problem.Error, item.Name) || !strings.Contains(problem.Error, reason) {
			t.Fatalf("expected the failed product and reason instead of a ZIP: %s, %v", res.Body, err)
		}
	}
	duplicate := makeItem("旧款收纳盒", shared)
	duplicate.SKUs[1].Code = "blue"
	checkInvalid(duplicate, nil, nil, "重复")
	unpacked := makeItem("样品", 0)
	unpacked.Logistics.UnitsPerCarton = 0
	checkInvalid(unpacked, nil, nil, "装箱数")
	checkInvalid(makeItem("旅行箱", categoryID(source, strings.Repeat("长", 81))), nil, nil, "分类")
	badImage := upload{"image/png", []byte("not a PNG")}
	checkInvalid(makeItem("背包", 0), &badImage, nil, "封面")
	checkInvalid(makeItem("旧款旅行袋", newGroup), &cover, map[int]upload{1: badImage}, "AMBER")

	exported := post(exporter, "export", "application/json", strings.NewReader(
		fmt.Sprintf(`{"ids":[%d,%d]}`, other.ID, selected.ID)), http.StatusOK)
	if exported.Header().Get("Content-Type") != "application/zip" || !strings.Contains(exported.Header().Get("Content-Disposition"), "attachment") {
		t.Fatal("expected a downloadable ZIP")
	}
	submitZIP := func(path string, data []byte, status int, policies ...string) *httptest.ResponseRecorder {
		t.Helper()
		var body bytes.Buffer
		form := multipart.NewWriter(&body)
		for _, policy := range policies {
			if err := form.WriteField("onConflict", policy); err != nil {
				t.Fatal(err)
			}
		}
		part, err := form.CreateFormFile("archive", "商品.zip")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := part.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := form.Close(); err != nil {
			t.Fatal(err)
		}
		return post(importer, path, form.FormDataContentType(), &body, status)
	}
	importZIP := func(data []byte, policy string, status int, wantError ...string) archiveImportResult {
		t.Helper()
		var policies []string
		if policy != "" {
			policies = []string{policy}
		}
		res := submitZIP("import?workspace="+destination.workspaceID, data, status, policies...)
		for _, detail := range wantError {
			if !strings.Contains(res.Body.String(), detail) {
				t.Fatalf("import with %q: expected %q in error: %s", policy, detail, res.Body)
			}
		}
		var counts archiveImportResult
		if status < 300 {
			if err := json.Unmarshal(res.Body.Bytes(), &counts); err != nil {
				t.Fatal(err)
			}
		}
		return counts
	}

	// Damage the second product. A late error must undo earlier writes,
	// including when the damaged product would have been skipped.
	raw := exported.Body.Bytes()
	z, err := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	if err != nil {
		t.Fatal(err)
	}
	meta, err := z.Open(archiveProductName(2))
	if err != nil {
		t.Fatal(err)
	}
	var damaged struct {
		archivedProduct
		SKUs []map[string]any `json:"skus"`
	}
	err = json.NewDecoder(meta).Decode(&damaged)
	meta.Close()
	if err != nil {
		t.Fatal(err)
	}
	rewrite := func(name string, replacement any) []byte {
		t.Helper()
		var buf bytes.Buffer
		w := zip.NewWriter(&buf)
		for _, f := range z.File {
			if f.Name != name {
				if err := w.Copy(f); err != nil {
					t.Fatal(err)
				}
			} else if replacement != nil {
				part, err := w.Create(name)
				if err != nil {
					t.Fatal(err)
				}
				if err := json.NewEncoder(part).Encode(replacement); err != nil {
					t.Fatal(err)
				}
			}
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	missingCover := rewrite(archiveImageName(damaged.CoverID), nil)
	importZIP(missingCover, "", http.StatusBadRequest)
	var products, categories, images int
	if err := destination.db.QueryRow(`SELECT (SELECT count(*) FROM products), (SELECT count(*) FROM categories), (SELECT count(*) FROM images)`).
		Scan(&products, &categories, &images); err != nil || products != 1 || categories != 2 || images != 0 {
		t.Fatalf("partial import: products=%d categories=%d images=%d err=%v", products, categories, images, err)
	}

	if got := importZIP(raw, "", http.StatusCreated); got != (archiveImportResult{Created: 2, Imported: 2}) {
		t.Fatalf("first transfer: %+v", got)
	}
	items, err := destination.products(ctx, 0)
	if err != nil || len(items) != 3 {
		t.Fatalf("destination catalog: %+v, %v", items, err)
	}
	checkImage := func(id int64, want upload) {
		t.Helper()
		var got upload
		if err := destination.db.QueryRow(`SELECT media_type,content FROM images WHERE id=?`, id).Scan(&got.mediaType, &got.content); err != nil ||
			got.mediaType != want.mediaType || !bytes.Equal(got.content, want.content) {
			t.Fatalf("wrong restored image %d (%s): %v", id, got.mediaType, err)
		}
	}
	wantByName := map[string]product{selected.Name: selected, other.Name: other}
	var localSelected, localOther product
	for _, got := range items {
		if got.ID == existing.ID {
			if got.Description != existing.Description || got.CategoryID != local || got.Revision != existing.Revision || len(got.Images) != 0 {
				t.Fatalf("pre-existing product changed: %+v", got)
			}
			continue
		}
		want, ok := wantByName[got.Name]
		if !ok || got.Category != want.Category || got.Description != want.Description || got.Logistics != want.Logistics ||
			len(got.Images) != 1 || len(got.SKUs) != len(want.SKUs) || got.Revision != 1 {
			t.Fatalf("wrong imported product: %+v", got)
		}
		delete(wantByName, got.Name)
		if got.Category == selected.Category && got.CategoryID != reused {
			t.Fatalf("did not reuse local category: %+v", got)
		}
		if got.Name == selected.Name {
			localSelected = got
		} else {
			localOther = got
		}
		checkImage(got.Images[0], cover)
		for i, entry := range got.SKUs {
			if i == 1 {
				checkImage(entry.ImageID, skuImage)
				entry.ImageID = want.SKUs[i].ImageID
			}
			if !reflect.DeepEqual(entry, want.SKUs[i]) {
				t.Fatalf("SKU %d: got %+v, want %+v", i, entry, want.SKUs[i])
			}
		}
	}
	if len(wantByName) != 0 {
		t.Fatalf("missing products: %v", wantByName)
	}
	// The destination has edited its copy since the first transfer.
	localSelected.Description = "本机留存的说明"
	localSelected.Logistics.Weight = 9
	localSelected.SKUs = []sku{{Code: "LOCAL", Name: "本机规格", Cost: 2}}
	if err := destination.saveProduct(ctx, &localSelected, &skuImage, map[int]upload{0: cover}); err != nil {
		t.Fatal(err)
	}
	catalog := func() []product {
		t.Helper()
		items, err := destination.products(ctx, 0)
		if err != nil {
			t.Fatal(err)
		}
		return items
	}
	get := func(id int64) product {
		t.Helper()
		items, err := destination.products(ctx, id)
		if err != nil || len(items) != 1 {
			t.Fatalf("product %d: %+v, %v", id, items, err)
		}
		return items[0]
	}
	unchanged := func(data []byte, policy string, status int, wantError ...string) archiveImportResult {
		t.Helper()
		before := catalog()
		counts := importZIP(data, policy, status, wantError...)
		if !reflect.DeepEqual(before, catalog()) {
			t.Fatalf("import with %q unexpectedly changed the catalog", policy)
		}
		return counts
	}
	if got := unchanged(raw, "", http.StatusOK); got != (archiveImportResult{Skipped: 2}) {
		t.Fatalf("default must skip existing products: %+v", got)
	}
	unchanged(raw, "unknown", http.StatusBadRequest)
	before := catalog()
	submitZIP("import", raw, http.StatusBadRequest, "overwrite", "skip")
	submitZIP("import", raw, http.StatusBadRequest, "skip", "overwrite")
	submitZIP("import", raw, http.StatusBadRequest, "overwrite", "overwrite")
	submitZIP("import", raw, http.StatusBadRequest, "")
	submitZIP("import?onConflict=overwrite", raw, http.StatusBadRequest)
	submitZIP("import?onConflict=skip", raw, http.StatusBadRequest, "overwrite")
	if !reflect.DeepEqual(before, catalog()) {
		t.Fatal("an invalid conflict policy changed the local catalog")
	}
	delete(damaged.SKUs[1], "cost")
	missingCost := rewrite(archiveProductName(2), damaged)
	damaged.SKUs[1]["cost"] = nil
	nullCost := rewrite(archiveProductName(2), damaged)
	for _, policy := range []string{"skip", "overwrite"} {
		unchanged(missingCover, policy, http.StatusBadRequest)
		for _, invalid := range [][]byte{missingCost, nullCost} {
			unchanged(invalid, policy, http.StatusBadRequest, "第 2 个商品", "第 2 个 SKU", "采购成本")
		}
	}

	// Each policy applies only to matches; a new record in the same package
	// must still be inserted.
	if err := destination.removeProduct(ctx, localOther.ID, localOther.Revision); err != nil {
		t.Fatal(err)
	}
	if got := importZIP(raw, "skip", http.StatusCreated); got != (archiveImportResult{Created: 1, Skipped: 1, Imported: 1}) {
		t.Fatalf("mixed skip: %+v", got)
	}
	if got := get(localSelected.ID); !reflect.DeepEqual(got, localSelected) {
		t.Fatalf("skipped product or revision changed: %+v", got)
	}
	checkImage(localSelected.Images[0], skuImage)
	checkImage(localSelected.SKUs[0].ImageID, cover)

	exportPair := func(first, second int64) []byte {
		t.Helper()
		return post(exporter, "export", "application/json", strings.NewReader(
			fmt.Sprintf(`{"ids":[%d,%d]}`, first, second)), http.StatusOK).Body.Bytes()
	}
	mixed := exportPair(skipped.ID, selected.ID) // new uncategorized product, then a match
	if got := importZIP(mixed, "overwrite", http.StatusCreated); got != (archiveImportResult{Created: 1, Overwritten: 1, Imported: 2}) {
		t.Fatalf("mixed overwrite: %+v", got)
	}
	replaced := get(localSelected.ID)
	if replaced.Revision != localSelected.Revision+1 || replaced.CategoryID != reused || replaced.Description != selected.Description ||
		replaced.Logistics != selected.Logistics || len(replaced.Images) != 1 || len(replaced.SKUs) != len(selected.SKUs) {
		t.Fatalf("did not overwrite in place: %+v", replaced)
	}
	checkImage(replaced.Images[0], cover)
	checkImage(replaced.SKUs[1].ImageID, skuImage)
	replaced.SKUs[1].ImageID = selected.SKUs[1].ImageID // compare contents, not device-local image IDs
	if !reflect.DeepEqual(replaced.SKUs, selected.SKUs) {
		t.Fatalf("wrong replacement SKUs: %+v", replaced.SKUs)
	}
	var oldImages int
	if err := destination.db.QueryRow(`SELECT count(*) FROM images WHERE id IN (?,?)`,
		localSelected.Images[0], localSelected.SKUs[0].ImageID).Scan(&oldImages); err != nil || oldImages != 0 {
		t.Fatalf("superseded images still present: %d, %v", oldImages, err)
	}
	if got := get(existing.ID); got.Revision != existing.Revision || got.Description != existing.Description {
		t.Fatalf("overwrote a namesake from a different category: %+v", got)
	}
	if got := unchanged(mixed, "skip", http.StatusOK); got.Skipped != 2 {
		t.Fatalf("uncategorized match not skipped: %+v", got)
	}

	// Neither two source records nor two local candidates may cause an
	// arbitrary overwrite. No earlier records in the ZIP can be committed.
	twin := makeItem(selected.Name, shared)
	if err := source.saveProduct(ctx, &twin, nil, nil); err != nil {
		t.Fatal(err)
	}
	unchanged(exportPair(selected.ID, twin.ID), "overwrite", http.StatusConflict)
	twin = makeItem(selected.Name, reused)
	if err := destination.saveProduct(ctx, &twin, nil, nil); err != nil {
		t.Fatal(err)
	}
	unchanged(raw, "overwrite", http.StatusConflict)
	if got := unchanged(raw, "skip", http.StatusOK); got != (archiveImportResult{Skipped: 2}) {
		t.Fatalf("ambiguous local names should be safe to skip: %+v", got)
	}

	// Repeated copies must survive a transfer even under the default skip policy.
	copyID := func(sourceID int64, wantName string) int64 {
		t.Helper()
		res := post(exporter, fmt.Sprintf("%d/copy", sourceID), "", nil, http.StatusCreated)
		var copied product
		if err := json.Unmarshal(res.Body.Bytes(), &copied); err != nil || copied.Name != wantName {
			t.Fatalf("copy of %d: got %q, want %q, err=%v", sourceID, copied.Name, wantName, err)
		}
		return copied.ID
	}
	first := copyID(selected.ID, "收纳盒（副本）")
	second := copyID(selected.ID, "收纳盒（副本 2）")
	if got := importZIP(exportPair(first, second), "", http.StatusCreated); got != (archiveImportResult{Created: 2, Imported: 2}) {
		t.Fatalf("lost a copy during transfer: %+v", got)
	}

	uncategorized := makeItem(selected.Name, 0)
	reserved := makeItem("收纳盒（副本 3）", 0)
	prefix := strings.Repeat("箱", 116)
	blue := makeItem(prefix+"蓝色大号", shared)
	red := makeItem(prefix+"红色大号", shared)
	for _, item := range []*product{&uncategorized, &reserved, &blue, &red} {
		if err := source.saveProduct(ctx, item, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	copyID(uncategorized.ID, "收纳盒（副本）")
	copyID(uncategorized.ID, "收纳盒（副本 2）")
	copyID(uncategorized.ID, "收纳盒（副本 4）")

	// Different source names can collide once the suffix displaces their last characters.
	copyID(blue.ID, prefix+"（副本）")
	for n := 2; n <= 9; n++ {
		copyID(red.ID, strings.Repeat("箱", 114)+fmt.Sprintf("（副本 %d）", n))
	}
	copyID(red.ID, strings.Repeat("箱", 113)+"（副本 10）")
}
