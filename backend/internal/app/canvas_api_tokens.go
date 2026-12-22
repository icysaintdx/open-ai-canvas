package app

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"

	"yingce/backend/internal/kernel"
	"yingce/backend/internal/model"
)

const (
	CanvasAPITokenPrefix         = "yc_"
	CanvasAPIScopeCanvasRead    = "canvas:read"
	CanvasAPIScopeCanvasWrite   = "canvas:write"
	CanvasAPIScopeMediaGenerate = "media:generate"
	CanvasAPIScopeTaskRead      = "task:read"
)

var defaultCanvasAPITokenScopes = []string{
	CanvasAPIScopeCanvasRead,
	CanvasAPIScopeCanvasWrite,
	CanvasAPIScopeMediaGenerate,
	CanvasAPIScopeTaskRead,
}

type CanvasAPITokenView struct {
	ID          string     `json:"id"`
	Name        string     `json:"name"`
	TokenPrefix string     `json:"tokenPrefix"`
	Scopes      []string   `json:"scopes"`
	LastUsedAt  *time.Time `json:"lastUsedAt,omitempty"`
	ExpiresAt   *time.Time `json:"expiresAt,omitempty"`
	CreatedAt   time.Time  `json:"createdAt"`
}

type CanvasAPITokenCreated struct {
	Token     string            `json:"token"`
	TokenInfo CanvasAPITokenView `json:"tokenInfo"`
}

type CanvasAPITokenCreateInput struct {
	Name          string `json:"name"`
	ExpiresInDays int    `json:"expiresInDays"`
}

func normalizeCanvasAPITokenScopes(scopes []string) []string {
	if len(scopes) == 0 {
		return append([]string(nil), defaultCanvasAPITokenScopes...)
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(scopes))
	for _, raw := range scopes {
		scope := strings.ToLower(strings.TrimSpace(raw))
		switch scope {
		case CanvasAPIScopeCanvasRead, CanvasAPIScopeCanvasWrite, CanvasAPIScopeMediaGenerate, CanvasAPIScopeTaskRead:
			if !seen[scope] {
				seen[scope] = true
				result = append(result, scope)
			}
		}
	}
	if len(result) == 0 {
		return append([]string(nil), defaultCanvasAPITokenScopes...)
	}
	return result
}

func canvasAPITokenHash(raw string) string {
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func canvasAPITokenScopes(token *model.CanvasAPIToken) []string {
	if token == nil {
		return nil
	}
	var scopes []string
	if err := json.Unmarshal([]byte(token.ScopesJSON), &scopes); err != nil || len(scopes) == 0 {
		return append([]string(nil), defaultCanvasAPITokenScopes...)
	}
	return normalizeCanvasAPITokenScopes(scopes)
}

func canvasAPITokenView(token model.CanvasAPIToken) CanvasAPITokenView {
	return CanvasAPITokenView{
		ID:          token.ID,
		Name:        token.Name,
		TokenPrefix: token.TokenPrefix,
		Scopes:      canvasAPITokenScopes(&token),
		LastUsedAt:  token.LastUsedAt,
		ExpiresAt:   token.ExpiresAt,
		CreatedAt:   token.CreatedAt,
	}
}

func (s *Service) CanvasAPITokens(userID string) ([]CanvasAPITokenView, error) {
	if strings.TrimSpace(userID) == "" {
		return nil, Unauthorized("请先登录")
	}
	tokens, err := s.repo.CanvasAPITokensForUser(userID)
	if err != nil {
		return nil, err
	}
	result := make([]CanvasAPITokenView, 0, len(tokens))
	for _, token := range tokens {
		result = append(result, canvasAPITokenView(token))
	}
	return result, nil
}

func (s *Service) CreateCanvasAPIToken(user *model.User, input CanvasAPITokenCreateInput) (*CanvasAPITokenCreated, error) {
	if user == nil {
		return nil, Unauthorized("请先登录")
	}
	name := strings.TrimSpace(input.Name)
	if name == "" {
		name = "外部 Agent 接入"
	}
	if len([]rune(name)) > 80 {
		return nil, BadAuthRequest("Token 名称不能超过 80 个字符")
	}
	existing, err := s.repo.CanvasAPITokensForUser(user.ID)
	if err != nil {
		return nil, err
	}
	if len(existing) >= 20 {
		return nil, BadAuthRequest("最多保留 20 个有效 Token，请先吊销不用的 Token")
	}
	rawBytes := make([]byte, 24)
	if _, err := rand.Read(rawBytes); err != nil {
		return nil, err
	}
	raw := CanvasAPITokenPrefix + hex.EncodeToString(rawBytes)
	now := time.Now().UTC()
	var expiresAt *time.Time
	if input.ExpiresInDays > 0 {
		if input.ExpiresInDays > 3650 {
			return nil, BadAuthRequest("有效期不能超过 3650 天")
		}
		value := now.AddDate(0, 0, input.ExpiresInDays)
		expiresAt = &value
	}
	prefix := raw
	if len(prefix) > 12 {
		prefix = prefix[:12]
	}
	scopesJSON, _ := json.Marshal(defaultCanvasAPITokenScopes)
	token := &model.CanvasAPIToken{
		ID:          kernel.NewID(),
		UserID:      user.ID,
		Name:        name,
		TokenPrefix: prefix,
		TokenHash:   canvasAPITokenHash(raw),
		ScopesJSON:  string(scopesJSON),
		ExpiresAt:   expiresAt,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	if err := s.repo.CreateCanvasAPIToken(token); err != nil {
		return nil, err
	}
	return &CanvasAPITokenCreated{Token: raw, TokenInfo: canvasAPITokenView(*token)}, nil
}

func (s *Service) RevokeCanvasAPIToken(userID, tokenID string) error {
	if strings.TrimSpace(tokenID) == "" {
		return BadAuthRequest("Token ID 无效")
	}
	ok, err := s.repo.RevokeCanvasAPIToken(userID, tokenID, time.Now().UTC())
	if err != nil {
		return err
	}
	if !ok {
		return NotFound("Token 不存在或已吊销")
	}
	return nil
}

// AuthenticateCanvasAPIToken 校验 Bearer Token，返回对应账号与权限范围。
func (s *Service) AuthenticateCanvasAPIToken(raw string) (*model.User, *model.CanvasAPIToken, []string, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(raw, CanvasAPITokenPrefix) || len(raw) < 24 {
		return nil, nil, nil, Unauthorized("Canvas API Token 无效")
	}
	token, err := s.repo.CanvasAPITokenByHash(canvasAPITokenHash(raw))
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil, nil, Unauthorized("Canvas API Token 无效或已吊销")
		}
		return nil, nil, nil, err
	}
	now := time.Now().UTC()
	if token.RevokedAt != nil || (token.ExpiresAt != nil && !now.Before(*token.ExpiresAt)) {
		return nil, nil, nil, Unauthorized("Canvas API Token 已过期或已吊销")
	}
	user, err := s.repo.User(token.UserID)
	if err != nil {
		return nil, nil, nil, Unauthorized("Token 所属账号不存在")
	}
	if user.Status != model.UserStatusActive {
		return nil, nil, nil, Forbidden("Token 所属账号已停用")
	}
	_ = s.repo.TouchCanvasAPIToken(token.ID, now)
	token.LastUsedAt = &now
	return user, token, canvasAPITokenScopes(token), nil
}

func CanvasAPITokenAllows(scopes []string, required string) bool {
	if strings.TrimSpace(required) == "" {
		return true
	}
	for _, scope := range scopes {
		if scope == required || scope == "*" {
			return true
		}
	}
	return false
}