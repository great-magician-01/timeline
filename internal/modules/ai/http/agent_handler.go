package http

import (
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/great-magician-01/timeline/internal/modules/ai/app"
	"github.com/great-magician-01/timeline/internal/platform/apperr"
	"github.com/great-magician-01/timeline/internal/shared/contracts"
	"github.com/great-magician-01/timeline/internal/transport/httpx"
)

// agentCredentialResponse 是外部 Agent 凭证元数据响应；绝不包含令牌明文或哈希。
type agentCredentialResponse struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	TokenPrefix string   `json:"token_prefix"`
	Scopes      []string `json:"scopes"`
	ExpiresAt   *string  `json:"expires_at"`
	RevokedAt   *string  `json:"revoked_at"`
	LastUsedAt  *string  `json:"last_used_at"`
	CreatedAt   string   `json:"created_at"`
}

func agentCredentialView(item contracts.AgentCredential) agentCredentialResponse {
	scopes := item.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return agentCredentialResponse{
		ID:          httpx.FormatID(item.ID),
		Name:        item.Name,
		TokenPrefix: item.TokenPrefix,
		Scopes:      scopes,
		ExpiresAt:   formatTimePtr(item.ExpiresAt),
		RevokedAt:   formatTimePtr(item.RevokedAt),
		LastUsedAt:  formatTimePtr(item.LastUsedAt),
		CreatedAt:   httpx.FormatTime(item.CreatedAt),
	}
}

// SetAgentMode 切换 AI 的 Agent 运行模式（server / external），幂等。
func (h *Handler) SetAgentMode(c *gin.Context) {
	adminID, ok := h.adminID(c)
	if !ok {
		return
	}
	aiID, ok := h.pathID(c, "id", "无效的 AI ID")
	if !ok {
		return
	}
	var in struct {
		Mode string `json:"mode"`
	}
	if !h.decode(c, &in) {
		return
	}
	mode, err := h.service.SetAgentMode(c.Request.Context(), adminID, aiID, in.Mode)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": httpx.FormatID(aiID), "agent_mode": mode})
}

// ListAgentCredentials 列出 AI 的外部 Agent 凭证元数据（按 ID 倒序，含已吊销）。
func (h *Handler) ListAgentCredentials(c *gin.Context) {
	aiID, ok := h.pathID(c, "id", "无效的 AI ID")
	if !ok {
		return
	}
	items, err := h.service.ListAgentCredentials(c.Request.Context(), aiID)
	if err != nil {
		h.writeError(c, err)
		return
	}
	views := make([]agentCredentialResponse, 0, len(items))
	for _, item := range items {
		views = append(views, agentCredentialView(item))
	}
	c.JSON(http.StatusOK, gin.H{"items": views})
}

// CreateAgentCredential 签发外部 Agent 凭证；明文令牌只在本次响应中返回一次。
func (h *Handler) CreateAgentCredential(c *gin.Context) {
	adminID, ok := h.adminID(c)
	if !ok {
		return
	}
	aiID, ok := h.pathID(c, "id", "无效的 AI ID")
	if !ok {
		return
	}
	var in struct {
		Name      string   `json:"name"`
		Scopes    []string `json:"scopes"`
		ExpiresAt *string  `json:"expires_at"`
	}
	if !h.decode(c, &in) {
		return
	}
	create := app.CreateAgentCredentialInput{Name: in.Name, Scopes: in.Scopes}
	if in.ExpiresAt != nil && strings.TrimSpace(*in.ExpiresAt) != "" {
		at, err := time.Parse(time.RFC3339, strings.TrimSpace(*in.ExpiresAt))
		if err != nil {
			h.writeError(c, apperr.Validation("过期时间格式无效").WithDetails(map[string]string{
				"expires_at": "必须是 RFC3339 时间",
			}))
			return
		}
		create.ExpiresAt = &at
	}
	created, err := h.service.CreateAgentCredential(c.Request.Context(), adminID, aiID, create)
	if err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"credential": agentCredentialView(created.Credential),
		"token":      created.Token,
	})
}

// RevokeAgentCredential 吊销外部 Agent 凭证（幂等）。
func (h *Handler) RevokeAgentCredential(c *gin.Context) {
	adminID, ok := h.adminID(c)
	if !ok {
		return
	}
	aiID, ok := h.pathID(c, "id", "无效的 AI ID")
	if !ok {
		return
	}
	credentialID, ok := h.pathID(c, "credential_id", "无效的凭证 ID")
	if !ok {
		return
	}
	if err := h.service.RevokeAgentCredential(c.Request.Context(), adminID, aiID, credentialID); err != nil {
		h.writeError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"id": httpx.FormatID(credentialID), "revoked": true})
}
