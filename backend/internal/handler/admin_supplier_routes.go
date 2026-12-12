package handler

import (
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

// RegisterAdminSupplierRoutes 注册 OHLao 只读供给同步与能力矩阵接口。
// 权限统一在 service.RequireAdmin 校验，handler 只做参数和响应封装。
func RegisterAdminSupplierRoutes(r *gin.RouterGroup, svc *service.Service) {
	admin := func(c *gin.Context) bool {
		actor, err := currentUser(c, svc)
		if err == nil {
			err = svc.RequireAdmin(actor)
		}
		if err != nil {
			failService(c, err)
			return false
		}
		return true
	}

	r.POST("/admin/supplier/ohlao/sync", func(c *gin.Context) {
		if !admin(c) {
			return
		}
		var req struct {
			BaseURL  string `json:"baseUrl"`
			Token    string `json:"token"`
			Username string `json:"username"`
			Password string `json:"password"`
		}
		_ = c.ShouldBindJSON(&req)
		baseURL := strings.TrimSpace(req.BaseURL)
		if baseURL == "" {
			baseURL = strings.TrimSpace(os.Getenv("OHLAO_BASE_URL"))
		}
		token := strings.TrimSpace(req.Token)
		username := strings.TrimSpace(req.Username)
		if username == "" {
			username = strings.TrimSpace(os.Getenv("OHLAO_USERNAME"))
		}
		password := req.Password
		if password == "" {
			password = os.Getenv("OHLAO_PASSWORD")
		}
		// 有账号密码时优先现场换新 token，避免环境里旧 token 过期导致同步失败。
		if token == "" && (username == "" || password == "") {
			token = strings.TrimSpace(os.Getenv("OHLAO_TOKEN"))
		}
		if baseURL == "" || (token == "" && (username == "" || password == "")) {
			fail(c, http.StatusBadRequest, errText("请填写 OHLao 地址和 Token（或账号密码），或配置 OHLAO_BASE_URL / OHLAO_TOKEN / OHLAO_USERNAME / OHLAO_PASSWORD"))
			return
		}
		snapshot, err := svc.SyncOHLaoSupplierWithCredentials(c.Request.Context(), baseURL, token, username, password)
		if err != nil {
			fail(c, http.StatusBadGateway, err)
			return
		}
		ok(c, snapshot)
	})

	r.GET("/admin/supplier/latest", func(c *gin.Context) {
		if !admin(c) {
			return
		}
		snapshot, err := svc.LatestSupplierSnapshot(c.Request.Context())
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, snapshot)
	})

	r.GET("/admin/supplier/snapshots", func(c *gin.Context) {
		if !admin(c) {
			return
		}
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
		list, err := svc.ListSupplierSnapshots(c.Request.Context(), limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, list)
	})

	r.GET("/admin/model-capabilities", func(c *gin.Context) {
		if !admin(c) {
			return
		}
		actor, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		list, err := svc.AdminModelCapabilities(actor, c.Query("capability"))
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, list)
	})
}

type errText string

func (e errText) Error() string { return string(e) }
