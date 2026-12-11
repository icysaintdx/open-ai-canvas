package handler

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/model"
	"yingce/backend/internal/service"
)

const (
	idempotencyHeader      = "Idempotency-Key"
	idempotencyTTL         = 24 * time.Hour
	idempotencyMaxBody     = 2 << 20
	idempotencyMaxResponse = 2 << 20
)

var idempotencyLocks sync.Map

// IdempotencyMiddleware 对带 Idempotency-Key 的写请求做结果重放。
// 它只缓存 2xx 的有限大小 JSON/文本响应；SSE、文件流和 5xx 不缓存。
func IdempotencyMiddleware(svc *service.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		method := strings.ToUpper(c.Request.Method)
		if method != http.MethodPost && method != http.MethodPut && method != http.MethodPatch {
			c.Next()
			return
		}
		key := strings.TrimSpace(c.GetHeader(idempotencyHeader))
		if key == "" {
			c.Next()
			return
		}
		if len(key) < 8 || len(key) > 128 {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "Idempotency-Key 长度需在 8-128 之间"})
			return
		}
		if isStreamingPath(c.Request.URL.Path) {
			c.Next()
			return
		}
		body, err := io.ReadAll(io.LimitReader(c.Request.Body, idempotencyMaxBody+1))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "读取请求体失败"})
			return
		}
		if len(body) > idempotencyMaxBody {
			c.AbortWithStatusJSON(http.StatusRequestEntityTooLarge, gin.H{"error": "带幂等键的请求体不能超过 2MB"})
			return
		}
		c.Request.Body = io.NopCloser(bytes.NewReader(body))
		bodyHash := sha256Hex(body)
		fingerprint := sha256Hex([]byte(method + "\n" + c.Request.URL.Path + "\n" + requestIdentity(c) + "\n" + key))

		lockValue, _ := idempotencyLocks.LoadOrStore(fingerprint, &sync.Mutex{})
		lock := lockValue.(*sync.Mutex)
		lock.Lock()
		defer lock.Unlock()

		record, lookupErr := svc.IdempotencyRecord(c.Request.Context(), fingerprint)
		if lookupErr != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "幂等记录读取失败"})
			return
		}
		if record != nil && time.Now().Before(record.ExpiresAt) {
			if record.BodyHash != bodyHash {
				c.AbortWithStatusJSON(http.StatusConflict, gin.H{"error": "同一个 Idempotency-Key 不能用于不同请求体"})
				return
			}
			replayIdempotentResponse(c, record)
			return
		}

		original := c.Writer
		capture := &idempotencyWriter{ResponseWriter: original}
		c.Writer = capture
		c.Next()
		c.Writer = original

		status := capture.status
		if status == 0 {
			status = original.Status()
		}
		if status < 200 || status >= 300 || capture.truncated {
			return
		}
		contentType := original.Header().Get("Content-Type")
		if strings.Contains(strings.ToLower(contentType), "text/event-stream") {
			return
		}
		headers := map[string]string{}
		for _, name := range []string{"Content-Type", "Content-Encoding", "Cache-Control"} {
			if value := original.Header().Get(name); value != "" {
				headers[name] = value
			}
		}
		headerJSON, _ := json.Marshal(headers)
		now := time.Now()
		_ = svc.SaveIdempotencyRecord(c.Request.Context(), &model.IdempotencyRecord{
			Fingerprint:     fingerprint,
			Method:          method,
			Path:            c.Request.URL.Path,
			IdentityHash:    sha256Hex([]byte(requestIdentity(c))),
			BodyHash:        bodyHash,
			Status:          status,
			ResponseType:    contentType,
			ResponseHeaders: string(headerJSON),
			ResponseBody:    capture.body.String(),
			CreatedAt:       now,
			ExpiresAt:       now.Add(idempotencyTTL),
		})
	}
}

type idempotencyWriter struct {
	gin.ResponseWriter
	body      bytes.Buffer
	status    int
	truncated bool
}

func (w *idempotencyWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *idempotencyWriter) Write(data []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	if !w.truncated {
		if w.body.Len()+len(data) > idempotencyMaxResponse {
			w.truncated = true
			w.body.Reset()
		} else {
			_, _ = w.body.Write(data)
		}
	}
	return w.ResponseWriter.Write(data)
}

func (w *idempotencyWriter) WriteString(value string) (int, error) {
	return w.Write([]byte(value))
}

func replayIdempotentResponse(c *gin.Context, record *model.IdempotencyRecord) {
	var headers map[string]string
	_ = json.Unmarshal([]byte(record.ResponseHeaders), &headers)
	for name, value := range headers {
		c.Header(name, value)
	}
	c.Header("Idempotency-Replayed", "true")
	c.Status(record.Status)
	_, _ = c.Writer.Write([]byte(record.ResponseBody))
	c.Abort()
}

func requestIdentity(c *gin.Context) string {
	if value := strings.TrimSpace(c.GetHeader("Authorization")); value != "" {
		return value
	}
	if cookie, err := c.Cookie("uh_token"); err == nil && strings.TrimSpace(cookie) != "" {
		return cookie
	}
	if value := strings.TrimSpace(c.GetHeader("X-Canvas-Expected-User")); value != "" {
		return value
	}
	return c.ClientIP()
}

func isStreamingPath(path string) bool {
	lower := strings.ToLower(path)
	for _, marker := range []string{"/events", "/stream", "/sse", "/realtime"} {
		if strings.Contains(lower, marker) {
			return true
		}
	}
	return false
}

func sha256Hex(value []byte) string {
	sum := sha256.Sum256(value)
	return hex.EncodeToString(sum[:])
}
