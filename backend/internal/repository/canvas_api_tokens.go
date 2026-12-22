package repository

import (
	"time"

	"gorm.io/gorm"

	"yingce/backend/internal/model"
)

func (r *Repository) CreateCanvasAPIToken(token *model.CanvasAPIToken) error {
	return r.db.Create(token).Error
}

func (r *Repository) CanvasAPITokensForUser(userID string) ([]model.CanvasAPIToken, error) {
	var tokens []model.CanvasAPIToken
	err := r.db.Where("user_id = ? AND revoked_at IS NULL", userID).Order("created_at desc").Find(&tokens).Error
	return tokens, err
}

func (r *Repository) CanvasAPITokenByHash(hash string) (*model.CanvasAPIToken, error) {
	var token model.CanvasAPIToken
	if err := r.db.Where("token_hash = ?", hash).First(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *Repository) CanvasAPITokenForUser(userID, id string) (*model.CanvasAPIToken, error) {
	var token model.CanvasAPIToken
	if err := r.db.Where("user_id = ? AND id = ?", userID, id).First(&token).Error; err != nil {
		return nil, err
	}
	return &token, nil
}

func (r *Repository) RevokeCanvasAPIToken(userID, id string, now time.Time) (bool, error) {
	result := r.db.Model(&model.CanvasAPIToken{}).
		Where("user_id = ? AND id = ? AND revoked_at IS NULL", userID, id).
		Updates(map[string]any{"revoked_at": now, "updated_at": now})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

func (r *Repository) TouchCanvasAPIToken(id string, now time.Time) error {
	result := r.db.Model(&model.CanvasAPIToken{}).
		Where("id = ? AND (last_used_at IS NULL OR last_used_at < ?)", id, now.Add(-time.Minute)).
		Updates(map[string]any{"last_used_at": now, "updated_at": now})
	if result.Error != nil && result.Error != gorm.ErrRecordNotFound {
		return result.Error
	}
	return nil
}