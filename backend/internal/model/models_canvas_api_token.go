package model

import "time"

// CanvasAPIToken 是外部 Agent（Codex、WorkBuddy、Antigravity、Gemini、豆包等）
// 通过 Canvas MCP / REST 接入个人画布时使用的长期访问令牌。
// 明文只在创建时返回一次，数据库仅保存 SHA-256 摘要。
type CanvasAPIToken struct {
	ID          string     `json:"id" gorm:"primaryKey;size:36"`
	UserID      string     `json:"userId" gorm:"index;size:36;not null"`
	Name        string     `json:"name" gorm:"size:80;not null"`
	TokenPrefix string     `json:"tokenPrefix" gorm:"size:20"`
	TokenHash   string     `json:"-" gorm:"uniqueIndex;size:64"`
	ScopesJSON  string     `json:"scopesJson" gorm:"type:text"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty" gorm:"index"`
	RevokedAt   *time.Time `json:"revokedAt,omitempty" gorm:"index"`
	CreatedAt   time.Time  `json:"createdAt"`
	UpdatedAt   time.Time  `json:"updatedAt"`
}