package handler

import (
	"errors"
	"net/http"
	"strings"

	"yingce/backend/internal/model"
	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

const (
	canvasAPITokenUserKey   = "canvasAPITokenUser"
	canvasAPITokenIDKey     = "canvasAPITokenID"
	canvasAPITokenScopesKey = "canvasAPITokenScopes"
	canvasAPITokenNameKey   = "canvasAPITokenName"
)

// CanvasAPITokenMiddleware 允许外部 Agent 使用个人 API Token（Authorization: Bearer yc_...）
// 访问白名单内的画布/资源/任务/模型接口。登录 Cookie 请求完全不受影响。
func CanvasAPITokenMiddleware(svc *service.Service) gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := bearerCanvasAPIToken(c.GetHeader("Authorization"))
		if raw == "" {
			c.Next()
			return
		}
		user, token, scopes, err := svc.AuthenticateCanvasAPIToken(raw)
		if err != nil {
			failService(c, err)
			c.Abort()
			return
		}
		if tokenAllows, required := canvasAPITokenPathAllowed(c.Request.Method, c.Request.URL.Path, scopes); !tokenAllows {
			if required == "session" {
				fail(c, http.StatusForbidden, errors.New("API Token 只能访问画布、资源、任务和模型接口；管理 Token 请使用账号登录"))
			} else {
				fail(c, http.StatusForbidden, errors.New("当前 API Token 缺少权限："+required))
			}
			c.Abort()
			return
		}
		c.Set(canvasAPITokenUserKey, user)
		c.Set(canvasAPITokenIDKey, token.ID)
		c.Set(canvasAPITokenScopesKey, scopes)
		c.Set(canvasAPITokenNameKey, token.Name)
		c.Next()
	}
}

func bearerCanvasAPIToken(header string) string {
	header = strings.TrimSpace(header)
	if len(header) < 7 || !strings.EqualFold(header[:7], "bearer ") {
		return ""
	}
	value := strings.TrimSpace(header[7:])
	if strings.HasPrefix(value, service.CanvasAPITokenPrefix) {
		return value
	}
	return ""
}

func canvasAPITokenPathAllowed(method, path string, scopes []string) (bool, string) {
	route := strings.TrimPrefix(path, "/api")
	route = strings.TrimSuffix(route, "/")
	if route == "" {
		return true, ""
	}
	allow := func(required string) (bool, string) {
		if service.CanvasAPITokenAllows(scopes, required) {
			return true, required
		}
		return false, required
	}
	if route == "/external/mcp" {
		return true, ""
	}
	if strings.HasPrefix(route, "/api-tokens") {
		return false, "session"
	}
	switch method {
	case http.MethodGet:
		switch {
		case route == "/canvas-projects" || strings.HasPrefix(route, "/canvas-projects/"):
			return allow(service.CanvasAPIScopeCanvasRead)
		case strings.HasPrefix(route, "/resources/"):
			return allow(service.CanvasAPIScopeCanvasRead)
		case strings.HasPrefix(route, "/assets/"):
			return allow(service.CanvasAPIScopeCanvasRead)
		case route == "/tasks" || strings.HasPrefix(route, "/tasks/"):
			return allow(service.CanvasAPIScopeTaskRead)
		case route == "/model-catalog":
			return allow(service.CanvasAPIScopeCanvasRead)
		}
	case http.MethodPost:
		switch {
		case route == "/tasks":
			return allow(service.CanvasAPIScopeMediaGenerate)
		case route == "/model-catalog/quote" || route == "/model-catalog/available":
			return allow(service.CanvasAPIScopeCanvasRead)
		case route == "/resources/access":
			return allow(service.CanvasAPIScopeCanvasRead)
		case route == "/resources/uploads" || strings.HasPrefix(route, "/resources/uploads/"):
			return allow(service.CanvasAPIScopeCanvasWrite)
		case strings.HasPrefix(route, "/canvas-projects/") && strings.HasSuffix(route, "/edit-lease"):
			return allow(service.CanvasAPIScopeCanvasWrite)
		}
	case http.MethodPut:
		if strings.HasPrefix(route, "/resources/uploads/") {
			return allow(service.CanvasAPIScopeCanvasWrite)
		}
		if strings.HasPrefix(route, "/assets/") {
			return allow(service.CanvasAPIScopeCanvasWrite)
		}
	case http.MethodPatch:
		if strings.HasPrefix(route, "/canvas-projects/") && strings.HasSuffix(route, "/operations") {
			return allow(service.CanvasAPIScopeCanvasWrite)
		}
	}
	return false, "canvas:read / canvas:write / media:generate / task:read"
}

func canvasAPITokenUser(c *gin.Context) (*model.User, string, []string, bool) {
	value, exists := c.Get(canvasAPITokenUserKey)
	if !exists {
		return nil, "", nil, false
	}
	user, ok := value.(*model.User)
	if !ok || user == nil {
		return nil, "", nil, false
	}
	tokenID, _ := c.GetString(canvasAPITokenIDKey), ""
	scopes, _ := c.Get(canvasAPITokenScopesKey)
	scopeList, _ := scopes.([]string)
	return user, tokenID, scopeList, true
}

func RegisterCanvasAPITokenRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/api-tokens", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		tokens, err := svc.CanvasAPITokens(user.ID)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"tokens": tokens})
	})
	r.POST("/api-tokens", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var input service.CanvasAPITokenCreateInput
		if err := c.ShouldBindJSON(&input); err != nil {
			fail(c, http.StatusBadRequest, errors.New("Token 请求格式错误"))
			return
		}
		created, err := svc.CreateCanvasAPIToken(user, input)
		if err != nil {
			failService(c, err)
			return
		}
		c.Header("Cache-Control", "no-store")
		ok(c, created)
	})
	r.DELETE("/api-tokens/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.RevokeCanvasAPIToken(user.ID, c.Param("id")); err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"deleted": true})
	})
}