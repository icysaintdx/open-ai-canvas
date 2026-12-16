package repository

import (
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"yingce/backend/internal/model"
)

// CreateSupplierSnapshot 持久化一次上游供给快照。
func (r *Repository) CreateSupplierSnapshot(snapshot *model.SupplierSnapshot) error {
	return r.db.Create(snapshot).Error
}

func (r *Repository) UpdateSupplierTierCost(tier model.ChannelModelPriceTier, cost model.CreditCostPricing, stamp time.Time) error {
	result := r.db.Model(&model.ChannelModelPriceTier{}).
		Where("id = ? AND channel_model_id = ? AND enabled = ? AND updated_at = ?", tier.ID, tier.ChannelModelID, tier.Enabled, tier.UpdatedAt).
		Where("cost_configured = ? AND cost_unit_price_microcredits = ?", tier.CostPricing.Configured, tier.CostPricing.UnitPriceMicrocredits).
		UpdateColumns(map[string]any{"cost_configured": true, "cost_unit_price_microcredits": cost.UnitPriceMicrocredits, "updated_at": stamp,
			"cost_output_token_price_microcredits": cost.OutputTokenPriceMicrocredits, "cost_reference_video_output_token_price_microcredits": cost.ReferenceVideoOutputTokenPriceMicrocredits})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return ErrTaskStateConflict
	}
	return nil
}

func (r *Repository) LockSupplierCatalog(id string) (*model.SupplierSnapshot, error) {
	var row model.SupplierSnapshot
	err := r.db.Clauses(clause.Locking{Strength: "UPDATE"}).First(&row, "id = ?", id).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	return &row, err
}

func (r *Repository) SaveSupplierCatalog(snapshot, catalog *model.SupplierSnapshot) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(snapshot).Error; err != nil {
			return err
		}
		return tx.Clauses(clause.OnConflict{
			Columns:   []clause.Column{{Name: "id"}},
			DoUpdates: clause.AssignmentColumns([]string{"captured_at", "payload_json"}),
			Where:     clause.Where{Exprs: []clause.Expression{clause.Expr{SQL: "supplier_snapshots.captured_at < excluded.captured_at"}}},
		}).Create(catalog).Error
	})
}

// LatestSupplierSnapshot 读取最新一次供给侧快照；没有记录时返回 gorm.ErrRecordNotFound。
func (r *Repository) LatestSupplierSnapshot(source string) (*model.SupplierSnapshot, error) {
	var snapshot model.SupplierSnapshot
	query := r.db.Order("captured_at DESC, created_at DESC")
	if source != "" {
		query = query.Where("source = ?", source)
	}
	if err := query.First(&snapshot).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &snapshot, nil
}

func (r *Repository) ListSupplierSnapshots(source string, limit int) ([]model.SupplierSnapshot, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}
	var snapshots []model.SupplierSnapshot
	query := r.db.Order("captured_at DESC, created_at DESC").Limit(limit)
	if source != "" {
		query = query.Where("source = ?", source)
	}
	return snapshots, query.Find(&snapshots).Error
}

func (r *Repository) IdempotencyRecord(fingerprint string) (*model.IdempotencyRecord, error) {
	var record model.IdempotencyRecord
	if err := r.db.Where("fingerprint = ?", fingerprint).First(&record).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return nil, nil
		}
		return nil, err
	}
	return &record, nil
}

func (r *Repository) SaveIdempotencyRecord(record *model.IdempotencyRecord) error {
	return r.db.Save(record).Error
}

func (r *Repository) DeleteExpiredIdempotencyRecords(now time.Time) error {
	return r.db.Where("expires_at < ?", now).Delete(&model.IdempotencyRecord{}).Error
}
