package handler

import (
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
	"yingce/backend/internal/service"
)

func RegisterWorkflowRoutes(r *gin.RouterGroup, svc *service.Service) {
	r.GET("/workflows", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		list, err := svc.ListWorkflows(user.ID)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, list)
	})

	r.POST("/workflows", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var req service.WorkflowDefinitionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.SaveWorkflow(user.ID, "", req)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		ok(c, item)
	})

	r.PATCH("/workflows/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var req service.WorkflowDefinitionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		item, err := svc.SaveWorkflow(user.ID, c.Param("id"), req)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		ok(c, item)
	})

	r.DELETE("/workflows/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		if err := svc.DeleteWorkflow(user.ID, c.Param("id")); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		ok(c, gin.H{"ok": true})
	})

	r.POST("/workflows/:id/run", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		var req struct {
			Input string `json:"input"`
		}
		if err := c.ShouldBindJSON(&req); err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		run, err := svc.StartWorkflow(user.ID, c.Param("id"), req.Input)
		if err != nil {
			fail(c, http.StatusBadRequest, err)
			return
		}
		ok(c, run)
	})

	r.GET("/workflow-runs/:id", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		run, err := svc.WorkflowRun(user.ID, c.Param("id"))
		if err != nil {
			fail(c, http.StatusNotFound, err)
			return
		}
		ok(c, run)
	})

	r.GET("/workflows/:id/runs", func(c *gin.Context) {
		user, err := currentUser(c, svc)
		if err != nil {
			failService(c, err)
			return
		}
		limit, _ := strconv.Atoi(c.DefaultQuery("limit", "20"))
		runs, err := svc.ListWorkflowRuns(user.ID, c.Param("id"), limit)
		if err != nil {
			failService(c, err)
			return
		}
		ok(c, runs)
	})
}
