package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
)

const (
	sessionCookie = "farshore_session"
	sessionAge    = 12 * time.Hour
)

type access struct {
	required   bool
	secure     bool
	code       [32]byte
	mu         sync.Mutex
	sessions   map[string]time.Time
	retryAfter time.Time
}

func newAccess(code string, secure bool) *access {
	return &access{
		required: code != "", secure: secure, code: sha256.Sum256([]byte(code)), sessions: make(map[string]time.Time),
	}
}

func (gate *access) authenticated(ctx *gin.Context) bool {
	if !gate.required {
		return true
	}
	token, err := ctx.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	gate.mu.Lock()
	defer gate.mu.Unlock()
	expiry := gate.sessions[token]
	if time.Now().Before(expiry) {
		return true
	}
	delete(gate.sessions, token)
	return false
}

func (gate *access) protect(ctx *gin.Context) {
	if !gate.authenticated(ctx) {
		ctx.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "请输入访问码"})
		return
	}
	ctx.Next()
}

func (gate *access) status(ctx *gin.Context) {
	ctx.JSON(http.StatusOK, gin.H{"required": gate.required, "authenticated": gate.authenticated(ctx)})
}

func (gate *access) login(ctx *gin.Context) {
	if !gate.required {
		ctx.Status(http.StatusNoContent)
		return
	}
	var input struct {
		Code string `json:"code"`
	}
	if err := readJSON(ctx, &input); err != nil {
		badRequest(ctx, err)
		return
	}
	digest := sha256.Sum256([]byte(input.Code))
	gate.mu.Lock()
	defer gate.mu.Unlock()
	now := time.Now()
	if now.Before(gate.retryAfter) {
		ctx.Header("Retry-After", "1")
		ctx.JSON(http.StatusTooManyRequests, gin.H{"error": "请稍等一秒再试"})
		return
	}
	if subtle.ConstantTimeCompare(digest[:], gate.code[:]) != 1 {
		gate.retryAfter = now.Add(time.Second)
		ctx.JSON(http.StatusUnauthorized, gin.H{"error": "访问码不正确"})
		return
	}
	var random [32]byte
	if _, err := rand.Read(random[:]); err != nil {
		storageError(ctx, err)
		return
	}
	for token, expiry := range gate.sessions {
		if !now.Before(expiry) {
			delete(gate.sessions, token)
		}
	}
	if previous, err := ctx.Cookie(sessionCookie); err == nil {
		delete(gate.sessions, previous)
	}
	token := hex.EncodeToString(random[:])
	gate.sessions[token] = now.Add(sessionAge)
	gate.setCookie(ctx, token, int(sessionAge.Seconds()))
	ctx.Status(http.StatusNoContent)
}

func (gate *access) logout(ctx *gin.Context) {
	if token, err := ctx.Cookie(sessionCookie); err == nil {
		gate.mu.Lock()
		delete(gate.sessions, token)
		gate.mu.Unlock()
	}
	gate.setCookie(ctx, "", -1)
	ctx.Status(http.StatusNoContent)
}

func (gate *access) setCookie(ctx *gin.Context, token string, maxAge int) {
	ctx.SetSameSite(http.SameSiteStrictMode)
	ctx.SetCookie(sessionCookie, token, maxAge, "/", "", gate.secure || ctx.Request.TLS != nil, true)
}
