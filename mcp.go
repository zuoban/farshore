package main

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"errors"
	"log"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func registerMCP(router *gin.Engine, private *gin.RouterGroup, data *store, rates *exchangeRates, token string) {
	credentials := mcpCredentials{data: data}
	if token != "" {
		digest := sha256.Sum256([]byte(token))
		credentials.environment = digest[:]
	}
	private.GET("/mcp/config", credentials.status)
	private.POST("/mcp/token", credentials.rotate)
	private.DELETE("/mcp/token", credentials.revoke)

	server := mcp.NewServer(&mcp.Implementation{Name: "farshore", Version: "1.0.0"}, nil)
	registerProductTools(server, data)
	registerPricingTools(server, data, rates)
	handler := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server {
		return server
	}, &mcp.StreamableHTTPOptions{Stateless: true, JSONResponse: true, MaxRequestBodyBytes: maxProductJSONSize})

	router.Any("/mcp", func(ctx *gin.Context) {
		ctx.Header("Cache-Control", "no-store")
		expected, err := credentials.digest(ctx.Request.Context())
		if err != nil {
			storageError(ctx, err)
			return
		}
		if expected == nil {
			ctx.Status(http.StatusNotFound)
			return
		}
		auth := strings.Fields(ctx.GetHeader("Authorization"))
		if len(auth) == 2 && strings.EqualFold(auth[0], "Bearer") {
			actual := sha256.Sum256([]byte(auth[1]))
			if subtle.ConstantTimeCompare(expected, actual[:]) == 1 {
				handler.ServeHTTP(ctx.Writer, ctx.Request)
				return
			}
		}
		ctx.Header("WWW-Authenticate", `Bearer realm="Farshore MCP"`)
		ctx.AbortWithStatus(http.StatusUnauthorized)
	})
}

func addMCPTool[In, Out any](server *mcp.Server, name, description string, readOnly bool, handler func(context.Context, In) (Out, error)) {
	mcp.AddTool(server, &mcp.Tool{
		Name: name, Description: description,
		Annotations: &mcp.ToolAnnotations{ReadOnlyHint: readOnly},
	}, func(ctx context.Context, _ *mcp.CallToolRequest, input In) (*mcp.CallToolResult, Out, error) {
		result, err := handler(ctx, input)
		return nil, result, err
	})
}

type mcpItems[T any] struct {
	Items []T `json:"items"`
}

func listMCPItems[T any](read func(context.Context) ([]T, error)) func(context.Context, struct{}) (mcpItems[T], error) {
	return func(ctx context.Context, _ struct{}) (mcpItems[T], error) {
		items, err := read(ctx)
		return mcpItems[T]{Items: items}, mcpStorageError(err)
	}
}

func mcpStorageError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, sql.ErrNoRows):
		return errors.New("未找到记录，请检查 ID 或 SKU 编码")
	case errors.Is(err, errExchangeUnavailable):
		return errExchangeUnavailable
	case errors.Is(err, errProductConflict), errors.Is(err, errMissingCategory), errors.Is(err, errDuplicateCategory),
		errors.Is(err, errMissingExchangeRate), errors.Is(err, errExchangeSyncBusy), errors.Is(err, errInvalidImages):
		return err
	default:
		log.Printf("Farshore MCP: %v", err)
		return errors.New("处理请求失败，请稍后重试")
	}
}

func assignIfSet[T any](target *T, value *T) {
	if value != nil {
		*target = *value
	}
}

func validMCPID(id int64) error {
	if id <= 0 {
		return errors.New("ID 须为正整数")
	}
	return nil
}
