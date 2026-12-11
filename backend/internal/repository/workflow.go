package repository

import (
	"time"

	"gorm.io/gorm"

	"yingce/backend/internal/model"
)

func (r *Repository) WorkflowDefinitions(userID string) ([]model.WorkflowDefinition, error) {
	var items []model.WorkflowDefinition
	return items, r.db.Where("user_id = ?", userID).Order("updated_at DESC").Find(&items).Error
}

func (r *Repository) WorkflowDefinition(userID, id string) (*model.WorkflowDefinition, error) {
	var item model.WorkflowDefinition
	if err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&item).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &item, nil
}

func (r *Repository) SaveWorkflowDefinition(item *model.WorkflowDefinition) error {
	return r.db.Save(item).Error
}

func (r *Repository) DeleteWorkflowDefinition(userID, id string) error {
	return r.db.Where("id = ? AND user_id = ?", id, userID).Delete(&model.WorkflowDefinition{}).Error
}

func (r *Repository) CreateWorkflowRun(run *model.WorkflowRun) error {
	return r.db.Create(run).Error
}

func (r *Repository) SaveWorkflowRun(run *model.WorkflowRun) error {
	return r.db.Save(run).Error
}

func (r *Repository) WorkflowRun(userID, id string) (*model.WorkflowRun, error) {
	var run model.WorkflowRun
	if err := r.db.Where("id = ? AND user_id = ?", id, userID).First(&run).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &run, nil
}

func (r *Repository) WorkflowRuns(userID, definitionID string, limit int) ([]model.WorkflowRun, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var runs []model.WorkflowRun
	query := r.db.Where("user_id = ?", userID)
	if definitionID != "" {
		query = query.Where("definition_id = ?", definitionID)
	}
	return runs, query.Order("created_at DESC").Limit(limit).Find(&runs).Error
}

func (r *Repository) RecoverInterruptedWorkflowRuns(now time.Time) error {
	return r.db.Model(&model.WorkflowRun{}).
		Where("status IN ?", []string{"queued", "running"}).
		Updates(map[string]any{"status": "failed", "error": "服务重启，执行已中断", "updated_at": now}).Error
}
