package handler

import (
	"net/http"
	"time"

	"yingce/backend/internal/service"

	"github.com/gin-gonic/gin"
)

// RegisterInspirationFeedRoutes 注册灵感上新：公开读取上新条目（匿名访客也能看到灵感大厅），管理员查看状态、开关与立即同步。
func RegisterInspirationFeedRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/public/inspirations/feed", func(c *gin.Context) {
		if !enforceRateLimit(c, "public-inspirations:"+c.ClientIP(), 120, time.Minute) {
			return
		}
		feed, err := svc.InspirationFeed()
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, feed)
	})
	// 灵感上新封面统一由服务端拉取并缓存，避免国内访客浏览器直连 GitHub / 外部图床。
	r.GET("/public/inspirations/image", func(c *gin.Context) {
		if !enforceRateLimit(c, "public-inspiration-image:"+c.ClientIP(), 600, time.Minute) {
			return
		}
		path, contentType, err := svc.PublicImageCache(c.Request.Context(), c.Query("url"))
		if err != nil {
			failService(c, err)
			return
		}
		c.Header("Cache-Control", "public, max-age=2592000, immutable")
		c.Header("Content-Type", contentType)
		c.File(path)
	})
	r.GET("/admin/settings/inspiration-feed", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		status, err := svc.AdminInspirationFeed(user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"status": status})
	})
	r.PATCH("/admin/settings/inspiration-feed", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		c.Request.Body = http.MaxBytesReader(c.Writer, c.Request.Body, 4<<10)
		var input service.InspirationFeedSettingsUpdate
		if err := c.ShouldBindJSON(&input); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		status, err := svc.UpdateInspirationFeedSettings(user, input)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"status": status})
	})
	r.POST("/admin/settings/inspiration-feed/sync", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		status, err := svc.SyncInspirationFeed(c.Request.Context(), user)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, gin.H{"status": status})
	})
}
