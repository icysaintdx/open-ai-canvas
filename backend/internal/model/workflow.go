package model

import "time"

// WorkflowDefinition 是用户私有的线性自动化工作流。
// 步骤只保存意图，执行时由服务端按当前模型目录重新解析，不冻结渠道和价格。
type WorkflowDefinition struct {
	ID          string    `json:"id" gorm:"primaryKey;size:36"`
	UserID      string    `json:"userId" gorm:"index;size:36"`
	Name        string    `json:"name" gorm:"size:120"`
	Description string    `json:"description" gorm:"type:text"`
	StepsJSON   string    `json:"-" gorm:"type:text"`
	Enabled     bool      `json:"enabled" gorm:"not null;default:true"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

func (WorkflowDefinition) TableName() string { return "workflow_definitions" }

// WorkflowRun 是一次工作流执行。StepResultsJSON 保存每一步的输入、输出和任务 ID，
// 用于前端恢复现场，不作为计费凭据。
type WorkflowRun struct {
	ID              string    `json:"id" gorm:"primaryKey;size:36"`
	DefinitionID    string    `json:"definitionId" gorm:"index;size:36"`
	UserID          string    `json:"userId" gorm:"index;size:36"`
	Status          string    `json:"status" gorm:"index;size:24"`
	InputJSON       string    `json:"-" gorm:"type:text"`
	StepResultsJSON string    `json:"-" gorm:"type:text"`
	Error           string    `json:"error" gorm:"type:text"`
	CreatedAt       time.Time `json:"createdAt"`
	UpdatedAt       time.Time `json:"updatedAt"`
}

func (WorkflowRun) TableName() string { return "workflow_runs" }
