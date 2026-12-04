package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"
)

type mcpCredentials struct {
	data        *store
	environment []byte
}

func (credentials mcpCredentials) digest(ctx context.Context) ([]byte, error) {
	if credentials.environment != nil {
		return credentials.environment, nil
	}
	var digest []byte
	err := credentials.data.db.QueryRowContext(ctx, `SELECT token_digest FROM mcp_credentials WHERE id=1`).Scan(&digest)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	return digest, err
}

func (credentials mcpCredentials) status(ctx *gin.Context) {
	source := "disabled"
	if credentials.environment != nil {
		source = "environment"
	} else {
		digest, err := credentials.digest(ctx.Request.Context())
		if err != nil {
			storageError(ctx, err)
			return
		}
		if digest != nil {
			source = "managed"
		}
	}
	ctx.JSON(http.StatusOK, gin.H{"source": source})
}

func (credentials mcpCredentials) allowChange(ctx *gin.Context) bool {
	if credentials.environment == nil {
		return true
	}
	ctx.JSON(http.StatusConflict, gin.H{"error": "当前 token 由 MCP_TOKEN 环境变量管理"})
	return false
}

func (credentials mcpCredentials) rotate(ctx *gin.Context) {
	if !credentials.allowChange(ctx) {
		return
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		storageError(ctx, err)
		return
	}
	token := hex.EncodeToString(random[:])
	digest := sha256.Sum256([]byte(token))
	if _, err := credentials.data.db.ExecContext(ctx.Request.Context(), `INSERT INTO mcp_credentials(id, token_digest) VALUES (1, ?)
		ON CONFLICT(id) DO UPDATE SET token_digest=excluded.token_digest`, digest[:]); err != nil {
		storageError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, gin.H{"source": "managed", "token": token})
}

func (credentials mcpCredentials) revoke(ctx *gin.Context) {
	if !credentials.allowChange(ctx) {
		return
	}
	if _, err := credentials.data.db.ExecContext(ctx.Request.Context(), `DELETE FROM mcp_credentials WHERE id=1`); err != nil {
		storageError(ctx, err)
		return
	}
	ctx.Status(http.StatusNoContent)
}
