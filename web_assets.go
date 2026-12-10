package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"io/fs"
	"net/http"

	"github.com/gin-gonic/gin"
)

const webBundle = "dist/app.js"
const webStylesheet = "dist/app.css"

func registerWebAssets(router *gin.Engine, devFiles fs.FS) error {
	files := devFiles
	if files == nil {
		embedded, err := fs.Sub(webFiles, "web")
		if err != nil {
			return err
		}
		files = embedded
	}
	for _, asset := range []struct{ route, file, mediaType string }{
		{"/", "index.html", "text/html; charset=utf-8"},
		{"/app.css", webStylesheet, "text/css; charset=utf-8"},
		{"/app.js", webBundle, "text/javascript; charset=utf-8"},
	} {
		content, err := fs.ReadFile(files, asset.file)
		if err != nil {
			return err
		}
		router.Match([]string{http.MethodGet, http.MethodHead}, asset.route, func(ctx *gin.Context) {
			if devFiles == nil {
				ctx.Header("Cache-Control", "no-cache")
				ctx.Data(http.StatusOK, asset.mediaType, content)
				return
			}
			ctx.Header("Cache-Control", "no-store")
			updated, err := readDevAsset(devFiles, asset.file)
			if err != nil {
				ctx.Status(http.StatusServiceUnavailable)
				return
			}
			ctx.Data(http.StatusOK, asset.mediaType, updated)
		})
	}
	if devFiles != nil {
		return registerDevReload(router, devFiles)
	}
	return nil
}

type webVersion struct {
	Page string `json:"page"`
	CSS  string `json:"css"`
}

func readDevPage(files fs.FS) ([]byte, webVersion, error) {
	page, err := fs.ReadFile(files, "index.html")
	if err != nil {
		return nil, webVersion{}, err
	}
	script, err := fs.ReadFile(files, webBundle)
	if err != nil {
		return nil, webVersion{}, err
	}
	style, err := fs.ReadFile(files, webStylesheet)
	if err != nil {
		return nil, webVersion{}, err
	}
	return page, webVersion{
		Page: fmt.Sprintf("%x-%x", sha256.Sum256(page), sha256.Sum256(script)),
		CSS:  fmt.Sprintf("%x", sha256.Sum256(style)),
	}, nil
}

func readDevAsset(files fs.FS, name string) ([]byte, error) {
	if name != "index.html" {
		return fs.ReadFile(files, name)
	}
	page, version, err := readDevPage(files)
	if err != nil {
		return nil, err
	}
	reloadTag := fmt.Sprintf(`  <script defer src="/_dev/reload.js" data-page="%s" data-css="%s"></script>
</head>`, version.Page, version.CSS)
	return bytes.Replace(page, []byte("</head>"), []byte(reloadTag), 1), nil
}

func registerDevReload(router *gin.Engine, files fs.FS) error {
	script, err := webFiles.ReadFile("web/dev-reload.js")
	if err != nil {
		return err
	}
	dev := router.Group("/_dev", func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
	})
	dev.GET("/reload.js", func(ctx *gin.Context) {
		ctx.Data(http.StatusOK, "text/javascript; charset=utf-8", script)
	})
	dev.GET("/version", func(ctx *gin.Context) {
		_, version, err := readDevPage(files)
		if err != nil {
			ctx.Status(http.StatusServiceUnavailable)
			return
		}
		ctx.JSON(http.StatusOK, version)
	})
	return nil
}
