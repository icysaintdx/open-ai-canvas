package model

import "time"

// SupplierSnapshot 是一次上游供给快照。当前由 OHLao 只读同步产生，
// 用于路由侧余额/倍率/健康评分，不参与请求转发。
type SupplierSnapshot struct {
	ID           string    `json:"id" gorm:"primaryKey;size:36"`
	Source       string    `json:"source" gorm:"size:32;not null;default:'ohlao';index"`
	CapturedAt   time.Time `json:"capturedAt" gorm:"not null;index"`
	ChannelCount int       `json:"channelCount" gorm:"not null;default:0"`
	PayloadJSON  string    `json:"-" gorm:"type:text;not null"`
	CreatedAt    time.Time `json:"createdAt"`
}

func (SupplierSnapshot) TableName() string { return "supplier_snapshots" }

// IdempotencyRecord 保存带 Idempotency-Key 的写请求结果，用于重放同一请求。
// 只保存短周期内的终态响应，不保存流式响应。
type IdempotencyRecord struct {
	Fingerprint      string    `json:"fingerprint" gorm:"primaryKey;size:64"`
	Method           string    `json:"method" gorm:"size:8;not null"`
	Path             string    `json:"path" gorm:"size:512;not null"`
	IdentityHash     string    `json:"identityHash" gorm:"size:64;not null;default:''"`
	BodyHash         string    `json:"bodyHash" gorm:"size:64;not null;default:''"`
	Status           int       `json:"status" gorm:"not null"`
	ResponseType     string    `json:"responseType" gorm:"size:128"`
	ResponseHeaders  string    `json:"responseHeaders" gorm:"type:text"`
	ResponseBody     string    `json:"responseBody" gorm:"type:text"`
	CreatedAt        time.Time `json:"createdAt" gorm:"not null;index"`
	ExpiresAt        time.Time `json:"expiresAt" gorm:"not null;index"`
}

func (IdempotencyRecord) TableName() string { return "idempotency_records" }
