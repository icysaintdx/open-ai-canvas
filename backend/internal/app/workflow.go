package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"yingce/backend/internal/model"
)

const (
	WorkflowRunQueued    = "queued"
	WorkflowRunRunning   = "running"
	WorkflowRunSucceeded = "succeeded"
	WorkflowRunFailed    = "failed"
	workflowPollInterval = 2 * time.Second
	workflowPollTimeout  = 15 * time.Minute
)

type WorkflowStep struct {
	ID                    string `json:"id"`
	Name                  string `json:"name"`
	LogicalModelID        string `json:"logicalModelId"`
	Prompt                string `json:"prompt"`
	MaxChargeMicrocredits *int64 `json:"maxChargeMicrocredits,omitempty"`
}

type WorkflowDefinitionView struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Enabled     bool           `json:"enabled"`
	Steps       []WorkflowStep `json:"steps"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

type WorkflowDefinitionRequest struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Enabled     *bool          `json:"enabled,omitempty"`
	Steps       []WorkflowStep `json:"steps"`
}

type WorkflowStepRun struct {
	ID            string `json:"id"`
	Name          string `json:"name"`
	Status        string `json:"status"`
	TaskID        string `json:"taskId,omitempty"`
	Prompt        string `json:"prompt"`
	Text          string `json:"text,omitempty"`
	Error         string `json:"error,omitempty"`
	LogicalModelID string `json:"logicalModelId,omitempty"`
}

type WorkflowRunView struct {
	ID           string          `json:"id"`
	DefinitionID string          `json:"definitionId"`
	Status       string          `json:"status"`
	Input        string          `json:"input"`
	Steps        []WorkflowStepRun `json:"steps"`
	ResultText   string          `json:"resultText,omitempty"`
	Error        string          `json:"error,omitempty"`
	CreatedAt    time.Time       `json:"createdAt"`
	UpdatedAt    time.Time       `json:"updatedAt"`
}

func (s *Service) ListWorkflows(userID string) ([]WorkflowDefinitionView, error) {
	records, err := s.repo.WorkflowDefinitions(userID)
	if err != nil {
		return nil, err
	}
	result := make([]WorkflowDefinitionView, 0, len(records))
	for _, record := range records {
		result = append(result, workflowDefinitionView(record))
	}
	return result, nil
}

func (s *Service) SaveWorkflow(userID, id string, req WorkflowDefinitionRequest) (*WorkflowDefinitionView, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errors.New("工作流名称不能为空")
	}
	if len(req.Steps) == 0 {
		return nil, errors.New("至少添加一个步骤")
	}
	if len(req.Steps) > 20 {
		return nil, errors.New("一个工作流最多 20 个步骤")
	}
	seen := map[string]bool{}
	steps := make([]WorkflowStep, 0, len(req.Steps))
	for index, raw := range req.Steps {
		step := raw
		step.ID = strings.TrimSpace(step.ID)
		if step.ID == "" {
			step.ID = fmt.Sprintf("step%d", index+1)
		}
		if seen[step.ID] {
			return nil, fmt.Errorf("步骤 ID 重复：%s", step.ID)
		}
		seen[step.ID] = true
		step.Name = strings.TrimSpace(step.Name)
		if step.Name == "" {
			step.Name = fmt.Sprintf("步骤 %d", index+1)
		}
		step.LogicalModelID = strings.TrimSpace(step.LogicalModelID)
		if step.LogicalModelID == "" {
			return nil, fmt.Errorf("%s 未选择逻辑模型", step.Name)
		}
		if strings.TrimSpace(step.Prompt) == "" {
			return nil, fmt.Errorf("%s 的提示词不能为空", step.Name)
		}
		steps = append(steps, step)
	}
	payload, err := json.Marshal(steps)
	if err != nil {
		return nil, err
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	now := time.Now()
	record := &model.WorkflowDefinition{
		ID:          strings.TrimSpace(id),
		UserID:      userID,
		Name:        name,
		Description: strings.TrimSpace(req.Description),
		StepsJSON:   string(payload),
		Enabled:     enabled,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if record.ID == "" {
		record.ID, err = s.repo.NextPrefixedID("wf")
		if err != nil {
			return nil, err
		}
	} else {
		existing, err := s.repo.WorkflowDefinition(userID, record.ID)
		if err != nil {
			return nil, err
		}
		if existing == nil {
			return nil, errors.New("工作流不存在")
		}
		record.CreatedAt = existing.CreatedAt
	}
	if err := s.repo.SaveWorkflowDefinition(record); err != nil {
		return nil, err
	}
	view := workflowDefinitionView(*record)
	return &view, nil
}

func (s *Service) DeleteWorkflow(userID, id string) error {
	record, err := s.repo.WorkflowDefinition(userID, id)
	if err != nil {
		return err
	}
	if record == nil {
		return errors.New("工作流不存在")
	}
	return s.repo.DeleteWorkflowDefinition(userID, id)
}

func (s *Service) StartWorkflow(userID, id, input string) (*WorkflowRunView, error) {
	definition, err := s.repo.WorkflowDefinition(userID, id)
	if err != nil {
		return nil, err
	}
	if definition == nil {
		return nil, errors.New("工作流不存在")
	}
	if !definition.Enabled {
		return nil, errors.New("工作流已停用")
	}
	steps, err := decodeWorkflowSteps(definition.StepsJSON)
	if err != nil {
		return nil, err
	}
	if len(steps) == 0 {
		return nil, errors.New("工作流没有可执行步骤")
	}
	now := time.Now()
	runID, err := s.repo.NextPrefixedID("wfr")
	if err != nil {
		return nil, err
	}
	stepRuns := make([]WorkflowStepRun, 0, len(steps))
	for _, step := range steps {
		stepRuns = append(stepRuns, WorkflowStepRun{ID: step.ID, Name: step.Name, Status: WorkflowRunQueued, LogicalModelID: step.LogicalModelID})
	}
	stepsJSON, _ := json.Marshal(stepRuns)
	run := &model.WorkflowRun{
		ID:              runID,
		DefinitionID:    id,
		UserID:          userID,
		Status:          WorkflowRunQueued,
		InputJSON:       input,
		StepResultsJSON: string(stepsJSON),
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	if err := s.repo.CreateWorkflowRun(run); err != nil {
		return nil, err
	}
	go s.executeWorkflow(run.ID, userID, steps, input)
	view := workflowRunView(*run)
	return &view, nil
}

func (s *Service) WorkflowRun(userID, id string) (*WorkflowRunView, error) {
	run, err := s.repo.WorkflowRun(userID, id)
	if err != nil {
		return nil, err
	}
	if run == nil {
		return nil, errors.New("执行记录不存在")
	}
	view := workflowRunView(*run)
	return &view, nil
}

func (s *Service) ListWorkflowRuns(userID, definitionID string, limit int) ([]WorkflowRunView, error) {
	runs, err := s.repo.WorkflowRuns(userID, definitionID, limit)
	if err != nil {
		return nil, err
	}
	result := make([]WorkflowRunView, 0, len(runs))
	for _, run := range runs {
		result = append(result, workflowRunView(run))
	}
	return result, nil
}

func (s *Service) executeWorkflow(runID, userID string, steps []WorkflowStep, input string) {
	run, err := s.repo.WorkflowRun(userID, runID)
	if err != nil || run == nil {
		return
	}
	run.Status = WorkflowRunRunning
	run.UpdatedAt = time.Now()
	_ = s.repo.SaveWorkflowRun(run)
	stepRuns := decodeWorkflowStepRuns(run.StepResultsJSON)
	outputs := map[string]string{"input": input}
	for index := range steps {
		step := steps[index]
		prompt := renderWorkflowTemplate(step.Prompt, input, outputs)
		stepRuns[index].Prompt = prompt
		stepRuns[index].Status = WorkflowRunRunning
		s.persistWorkflowStepRuns(run, stepRuns)
		task, createErr := s.CreateTask(userID, CreateTaskRequest{
			Type:                  "text",
			Prompt:                prompt,
			LogicalModelID:        step.LogicalModelID,
			MaxChargeMicrocredits: step.MaxChargeMicrocredits,
			Input:                 map[string]any{"workflowRunId": runID, "workflowStepId": step.ID},
		})
		if createErr != nil {
			s.failWorkflowRun(run, stepRuns, index, fmt.Sprintf("%s：%v", step.Name, createErr))
			return
		}
		stepRuns[index].TaskID = task.ID
		s.persistWorkflowStepRuns(run, stepRuns)
		text, waitErr := s.waitWorkflowTask(userID, task.ID)
		if waitErr != nil {
			s.failWorkflowRun(run, stepRuns, index, fmt.Sprintf("%s：%v", step.Name, waitErr))
			return
		}
		stepRuns[index].Status = WorkflowRunSucceeded
		stepRuns[index].Text = text
		outputs[step.ID] = text
		s.persistWorkflowStepRuns(run, stepRuns)
	}
	run.Status = WorkflowRunSucceeded
	run.Error = ""
	run.UpdatedAt = time.Now()
	_ = s.repo.SaveWorkflowRun(run)
}

func (s *Service) waitWorkflowTask(userID, taskID string) (string, error) {
	deadline := time.Now().Add(workflowPollTimeout)
	for {
		status, err := s.repo.TaskStatus(taskID)
		if err != nil {
			return "", err
		}
		switch status {
		case model.TaskStatusSucceeded:
			task, err := s.repo.Task(taskID)
			if err != nil {
				return "", err
			}
			if task == nil || task.UserID != userID {
				return "", errors.New("任务结果不存在")
			}
			var result map[string]any
			if err := json.Unmarshal([]byte(task.ResultJSON), &result); err != nil {
				return "", errors.New("任务结果格式错误")
			}
			text := strings.TrimSpace(fmt.Sprint(result["text"]))
			if text == "" {
				return "", errors.New("模型没有返回文本")
			}
			return text, nil
		case model.TaskStatusFailed:
			task, _ := s.repo.Task(taskID)
			if task != nil && strings.TrimSpace(task.Error) != "" {
				return "", errors.New(task.Error)
			}
			return "", errors.New("模型任务失败")
		case model.TaskStatusCancelled:
			return "", errors.New("模型任务已取消")
		}
		if time.Now().After(deadline) {
			return "", errors.New("模型任务超时")
		}
		time.Sleep(workflowPollInterval)
	}
}

func (s *Service) failWorkflowRun(run *model.WorkflowRun, stepRuns []WorkflowStepRun, index int, message string) {
	if index >= 0 && index < len(stepRuns) {
		stepRuns[index].Status = WorkflowRunFailed
		stepRuns[index].Error = message
	}
	run.Status = WorkflowRunFailed
	run.Error = message
	run.UpdatedAt = time.Now()
	s.persistWorkflowStepRuns(run, stepRuns)
}

func (s *Service) persistWorkflowStepRuns(run *model.WorkflowRun, stepRuns []WorkflowStepRun) {
	payload, _ := json.Marshal(stepRuns)
	run.StepResultsJSON = string(payload)
	run.UpdatedAt = time.Now()
	_ = s.repo.SaveWorkflowRun(run)
}

func renderWorkflowTemplate(template, input string, outputs map[string]string) string {
	result := strings.ReplaceAll(template, "{{input}}", input)
	for key, value := range outputs {
		result = strings.ReplaceAll(result, "{{steps."+key+"}}", value)
		result = strings.ReplaceAll(result, "{{steps."+key+".text}}", value)
	}
	return result
}

func decodeWorkflowSteps(payload string) ([]WorkflowStep, error) {
	var steps []WorkflowStep
	if strings.TrimSpace(payload) == "" {
		return steps, nil
	}
	if err := json.Unmarshal([]byte(payload), &steps); err != nil {
		return nil, errors.New("工作流步骤配置损坏")
	}
	return steps, nil
}

func decodeWorkflowStepRuns(payload string) []WorkflowStepRun {
	var steps []WorkflowStepRun
	_ = json.Unmarshal([]byte(payload), &steps)
	return steps
}

func workflowDefinitionView(record model.WorkflowDefinition) WorkflowDefinitionView {
	steps, _ := decodeWorkflowSteps(record.StepsJSON)
	if steps == nil {
		steps = []WorkflowStep{}
	}
	return WorkflowDefinitionView{
		ID:          record.ID,
		Name:        record.Name,
		Description: record.Description,
		Enabled:     record.Enabled,
		Steps:       steps,
		CreatedAt:   record.CreatedAt,
		UpdatedAt:   record.UpdatedAt,
	}
}

func workflowRunView(run model.WorkflowRun) WorkflowRunView {
	steps := decodeWorkflowStepRuns(run.StepResultsJSON)
	if steps == nil {
		steps = []WorkflowStepRun{}
	}
	resultText := ""
	for index := len(steps) - 1; index >= 0; index-- {
		if steps[index].Text != "" {
			resultText = steps[index].Text
			break
		}
	}
	return WorkflowRunView{
		ID:           run.ID,
		DefinitionID: run.DefinitionID,
		Status:       run.Status,
		Input:        run.InputJSON,
		Steps:        steps,
		ResultText:   resultText,
		Error:        run.Error,
		CreatedAt:    run.CreatedAt,
		UpdatedAt:    run.UpdatedAt,
	}
}
