package integration

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
)

// WebhookDTO is the JSON representation of a webhook subscription.
type WebhookDTO struct {
	ID        uuid.UUID `json:"id"`
	URL       string    `json:"url"`
	Events    []string  `json:"events"`
	IsActive  bool      `json:"is_active"`
	CreatedAt time.Time `json:"created_at"`
}

// Handler serves /v1/webhooks and /v1/api-keys admin endpoints.
type Handler struct {
	audit      *audit.Service
	ipHashSalt string
}

// NewHandler creates an integration Handler.
func NewHandler(auditSvc *audit.Service, ipHashSalt string) *Handler {
	return &Handler{audit: auditSvc, ipHashSalt: ipHashSalt}
}

// ListWebhooks handles GET /v1/webhooks.
func (h *Handler) ListWebhooks(w http.ResponseWriter, r *http.Request) {
	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	rows, err := db.New(pgtx).ListWebhooks(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to list webhooks.")
		return
	}
	items := make([]WebhookDTO, 0, len(rows))
	for _, row := range rows {
		var evs []string
		_ = json.Unmarshal(row.Events, &evs)
		if evs == nil {
			evs = []string{}
		}
		items = append(items, WebhookDTO{
			ID:        row.ID,
			URL:       row.Url,
			Events:    evs,
			IsActive:  row.IsActive,
			CreatedAt: row.CreatedAt,
		})
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateWebhook handles POST /v1/webhooks with SSRF URL checks and generated HMAC secret.
func (h *Handler) CreateWebhook(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		URL    string   `json:"url"`
		Events []string `json:"events"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid webhook body.")
		return
	}
	if !isSafeWebhookURL(req.URL) {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Webhook URL must be public HTTPS (or HTTP) and not target private IPs.")
		return
	}
	if len(req.Events) == 0 {
		req.Events = []string{"lead.created", "lead.stage_changed"}
	}

	secret := "whsec_" + randomHex(24)
	hash := SHA256Hex(secret)
	evBytes, _ := json.Marshal(req.Events)

	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	id, _ := uuid.NewV7()
	if id == uuid.Nil {
		id = uuid.New()
	}
	created, err := db.New(pgtx).CreateWebhook(r.Context(), db.CreateWebhookParams{
		ID:         id,
		TenantID:   p.TenantID,
		Url:        strings.TrimSpace(req.URL),
		SecretHash: hash,
		Events:     evBytes,
	})
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create webhook.")
		return
	}
	_ = h.audit.Log(r.Context(), p.TenantID, &p.UserID, "integration.webhook_created", "webhook", &id, httpx.HashIP(r, h.ipHashSalt), map[string]any{
		"url": created.Url,
	})
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"webhook": WebhookDTO{
			ID:        created.ID,
			URL:       created.Url,
			Events:    req.Events,
			IsActive:  created.IsActive,
			CreatedAt: created.CreatedAt,
		},
		"secret": secret,
	})
}

// DeleteWebhook handles DELETE /v1/webhooks/{id}.
func (h *Handler) DeleteWebhook(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid webhook id.")
		return
	}
	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	if err := db.New(pgtx).DeleteWebhook(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to delete webhook.")
		return
	}
	_ = h.audit.Log(r.Context(), p.TenantID, &p.UserID, "integration.webhook_deleted", "webhook", &id, httpx.HashIP(r, h.ipHashSalt), nil)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}

// ListAPIKeys handles GET /v1/api-keys.
func (h *Handler) ListAPIKeys(w http.ResponseWriter, r *http.Request) {
	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	items, err := db.New(pgtx).ListAPIKeys(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to list API keys.")
		return
	}
	if items == nil {
		items = []db.ListAPIKeysRow{}
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateAPIKey handles POST /v1/api-keys, storing only the SHA-256 hash and returning the raw key once.
func (h *Handler) CreateAPIKey(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Name string `json:"name"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Name) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "name is required.")
		return
	}

	rawKey := "lp_live_" + randomHex(24)
	prefix := rawKey[:14]
	hash := SHA256Hex(rawKey)

	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	id, _ := uuid.NewV7()
	if id == uuid.Nil {
		id = uuid.New()
	}
	created, err := db.New(pgtx).CreateAPIKey(r.Context(), db.CreateAPIKeyParams{
		ID:        id,
		TenantID:  p.TenantID,
		Name:      strings.TrimSpace(req.Name),
		KeyPrefix: prefix,
		KeyHash:   hash,
		CreatedBy: pgtype.UUID{Bytes: p.UserID, Valid: true},
	})
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to create API key.")
		return
	}
	_ = h.audit.Log(r.Context(), p.TenantID, &p.UserID, "integration.api_key_created", "api_key", &id, httpx.HashIP(r, h.ipHashSalt), map[string]any{
		"prefix": prefix,
	})
	httpx.WriteJSON(w, http.StatusCreated, map[string]any{
		"id":         created.ID,
		"name":       created.Name,
		"key_prefix": created.KeyPrefix,
		"api_key":    rawKey,
		"created_at": created.CreatedAt,
	})
}

// RevokeAPIKey handles DELETE /v1/api-keys/{id}.
func (h *Handler) RevokeAPIKey(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid api key id.")
		return
	}
	pgtx, ok := tx.FromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Missing tenant tx.")
		return
	}
	if err := db.New(pgtx).RevokeAPIKey(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to revoke API key.")
		return
	}
	_ = h.audit.Log(r.Context(), p.TenantID, &p.UserID, "integration.api_key_revoked", "api_key", &id, httpx.HashIP(r, h.ipHashSalt), nil)
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}

func isSafeWebhookURL(raw string) bool {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return false
	}
	host := u.Hostname()
	if ip := net.ParseIP(host); ip != nil {
		if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsUnspecified() {
			return false
		}
	}
	if strings.EqualFold(host, "localhost") || strings.HasSuffix(strings.ToLower(host), ".local") {
		return false
	}
	return true
}

func randomHex(bytesLen int) string {
	b := make([]byte, bytesLen)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// SHA256Hex returns the lowercase hex SHA-256 digest of v.
func SHA256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}
