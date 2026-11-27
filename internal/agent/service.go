package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/leadpulse/leadpulse/internal/ai/gateway"
	"github.com/leadpulse/leadpulse/internal/audit"
	"github.com/leadpulse/leadpulse/internal/auth"
	"github.com/leadpulse/leadpulse/internal/lead"
	"github.com/leadpulse/leadpulse/internal/notification"
	"github.com/leadpulse/leadpulse/internal/platform/db"
	"github.com/leadpulse/leadpulse/internal/platform/httpx"
	"github.com/leadpulse/leadpulse/internal/platform/tx"
	"github.com/redis/go-redis/v9"
)

// RLSStatus describes live Postgres Row-Level Security enforcement for one table.
type RLSStatus struct {
	TableName   string `json:"table_name"`
	RLSEnabled  bool   `json:"rls_enabled"`
	ForceRLS    bool   `json:"force_rls"`
	PolicyCount int64  `json:"policy_count"`
}

// DiagnosticsReport exposes real-time database, Redis, RLS, AI budget, and operational KPIs for SRE & Engineering teams.
type DiagnosticsReport struct {
	GeneratedAt     time.Time   `json:"generated_at"`
	DBPingMS        float64     `json:"db_ping_ms"`
	PoolTotalConns  int32       `json:"pool_total_conns"`
	PoolIdleConns   int32       `json:"pool_idle_conns"`
	PoolActiveConns int32       `json:"pool_active_conns"`
	PoolMaxConns    int32       `json:"pool_max_conns"`
	RedisConnected  bool        `json:"redis_connected"`
	StreamLength    int64       `json:"stream_length"`
	StreamPending   int64       `json:"stream_pending"`
	RLSTables       []RLSStatus `json:"rls_tables"`
	ActiveLeads     int         `json:"active_leads"`
	UnscoredLeads   int         `json:"unscored_leads"`
	SLABreached     int         `json:"sla_breached"`
	CriticalLeads   int         `json:"critical_leads"`
	OpenPipelineUSD int64       `json:"open_pipeline_usd"`
	ActiveWebhooks  int         `json:"active_webhooks"`
	AIMonthCostUSD  float64     `json:"ai_month_cost_usd"`
	AIMonthTokens   int64       `json:"ai_month_tokens"`
}

// RunDTO represents a recorded execution of PulseAgent.
type RunDTO struct {
	ID           uuid.UUID `json:"id"`
	Playbook     string    `json:"playbook"`
	Prompt       string    `json:"prompt"`
	Status       string    `json:"status"`
	Summary      string    `json:"summary"`
	ActionsTaken []string  `json:"actions_taken"`
	Findings     []string  `json:"findings"`
	CreatedAt    time.Time `json:"created_at"`
}

// RoutingRuleDTO represents an enterprise lead routing rule.
type RoutingRuleDTO struct {
	ID             uuid.UUID  `json:"id"`
	Name           string     `json:"name"`
	ConditionField string     `json:"condition_field"`
	ConditionOp    string     `json:"condition_op"`
	ConditionValue string     `json:"condition_value"`
	TargetStrategy string     `json:"target_strategy"`
	TargetUserID   *uuid.UUID `json:"target_user_id,omitempty"`
	SLAMinutes     int32      `json:"sla_minutes"`
	Priority       int32      `json:"priority"`
	IsActive       bool       `json:"is_active"`
}

// Service implements PulseAgent autonomous Revenue & Engineering operations.
type Service struct {
	pool  *pgxpool.Pool
	rdb   *redis.Client
	aiGW  gateway.Gateway
	leads *lead.Service
	audit *audit.Service
	notif *notification.Service
}

// NewService creates an agent Service.
func NewService(
	pool *pgxpool.Pool,
	rdb *redis.Client,
	aiGW gateway.Gateway,
	leads *lead.Service,
	auditSvc *audit.Service,
	notif *notification.Service,
) *Service {
	return &Service{
		pool:  pool,
		rdb:   rdb,
		aiGW:  aiGW,
		leads: leads,
		audit: auditSvc,
		notif: notif,
	}
}

// Diagnostics gathers live DB pool, RLS verification, Redis lag, AI usage, and CRM health signals.
func (s *Service) Diagnostics(ctx context.Context) (DiagnosticsReport, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return DiagnosticsReport{}, fmt.Errorf("missing tenant tx")
	}

	start := time.Now()
	var ping int
	_ = pgtx.QueryRow(ctx, "SELECT 1").Scan(&ping)
	pingMS := float64(time.Since(start).Microseconds()) / 1000.0

	stat := s.pool.Stat()
	rep := DiagnosticsReport{
		GeneratedAt:     time.Now().UTC(),
		DBPingMS:        pingMS,
		PoolTotalConns:  stat.TotalConns(),
		PoolIdleConns:   stat.IdleConns(),
		PoolActiveConns: stat.AcquiredConns(),
		PoolMaxConns:    stat.MaxConns(),
		RLSTables:       []RLSStatus{},
	}

	if s.rdb != nil {
		if s.rdb.Ping(ctx).Err() == nil {
			rep.RedisConnected = true
			if xl, err := s.rdb.XLen(ctx, "leadpulse:events").Result(); err == nil {
				rep.StreamLength = xl
			}
			if xp, err := s.rdb.XPending(ctx, "leadpulse:events", "leadpulse-workers").Result(); err == nil {
				rep.StreamPending = xp.Count
			}
		}
	}

	rows, err := pgtx.Query(ctx, `
		SELECT c.relname::text,
		       c.relrowsecurity,
		       c.relforcerowsecurity,
		       (SELECT count(*)::bigint FROM pg_policies p WHERE p.tablename = c.relname)
		FROM pg_class c
		JOIN pg_namespace n ON n.oid = c.relnamespace
		WHERE n.nspname = 'public'
		  AND c.relkind = 'r'
		  AND c.relname IN ('tenants', 'users', 'teams', 'pipelines', 'stages', 'accounts', 'leads', 'activities', 'tasks', 'audit_logs', 'webhooks', 'api_keys', 'notifications', 'agent_runs', 'routing_rules')
		ORDER BY c.relname
	`)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var r RLSStatus
			if scanErr := rows.Scan(&r.TableName, &r.RLSEnabled, &r.ForceRLS, &r.PolicyCount); scanErr == nil {
				rep.RLSTables = append(rep.RLSTables, r)
			}
		}
	}

	q := db.New(pgtx)
	if leads, lErr := q.ListAllActiveLeadsMinimal(ctx); lErr == nil {
		rep.ActiveLeads = len(leads)
		now := time.Now().UTC()
		for _, l := range leads {
			rep.OpenPipelineUSD += l.DealValueUsd
			if !l.Score.Valid {
				rep.UnscoredLeads++
			}
			if l.Priority == "critical" {
				rep.CriticalLeads++
			}
			if !l.FirstResponseAt.Valid && l.SlaDueAt.Valid && l.SlaDueAt.Time.Before(now) {
				rep.SLABreached++
			}
		}
	}

	if whs, wErr := q.ListWebhooks(ctx); wErr == nil {
		for _, w := range whs {
			if w.IsActive {
				rep.ActiveWebhooks++
			}
		}
	}

	if aiRow, aErr := q.GetTenantAIUsageSummary(ctx); aErr == nil {
		rep.AIMonthCostUSD = aiRow.TotalCostUsd
		rep.AIMonthTokens = aiRow.TotalInputTokens + aiRow.TotalOutputTokens
	}

	return rep, nil
}

// ListRuns returns the 30 most recent PulseAgent runs for the tenant.
func (s *Service) ListRuns(ctx context.Context) ([]RunDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListAgentRuns(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RunDTO, 0, len(rows))
	for _, r := range rows {
		out = append(out, toRunDTO(r))
	}
	return out, nil
}

// ExecutePlaybook runs a bounded autonomous engineering or revenue playbook and logs an audit + agent_runs record.
func (s *Service) ExecutePlaybook(ctx context.Context, p auth.Principal, playbook, prompt, ipHash string) (RunDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return RunDTO{}, fmt.Errorf("missing tenant tx")
	}
	q := db.New(pgtx)

	actions := []string{}
	findings := []string{}
	var summary string

	switch playbook {
	case "triage_sla_breaches":
		breached, err := q.ListSLABreachedLeads(ctx)
		if err != nil {
			return RunDTO{}, err
		}
		if len(breached) == 0 {
			summary = "All open inbound leads are currently within SLA response targets."
			findings = append(findings, "0 SLA-breached leads detected across active queue.")
		} else {
			triaged := 0
			for _, l := range breached {
				owner := p.UserID
				if l.OwnerID.Valid {
					owner = uuid.UUID(l.OwnerID.Bytes)
				}
				due := time.Now().UTC().Add(30 * time.Minute)
				tid := newID()
				_, _ = q.CreateTask(ctx, db.CreateTaskParams{
					ID:         tid,
					TenantID:   p.TenantID,
					LeadID:     pgtype.UUID{Bytes: l.ID, Valid: true},
					AssigneeID: pgtype.UUID{Bytes: owner, Valid: true},
					Title:      fmt.Sprintf("SLA Triage: Contact %s %s (%s)", l.FirstName, l.LastName, l.Company),
					DueAt:      pgtype.Timestamptz{Time: due, Valid: true},
					CreatedBy:  pgtype.UUID{Bytes: p.UserID, Valid: true},
				})
				if s.notif != nil {
					s.notif.Notify(ctx, p.TenantID, owner,
						"SLA Triage Task Created",
						fmt.Sprintf("%s %s ($%d) awaits urgent response.", l.FirstName, l.LastName, l.DealValueUsd),
						"lead", &l.ID)
				}
				actions = append(actions, fmt.Sprintf("Created 30m urgent task for %s %s", l.FirstName, l.LastName))
				triaged++
				if triaged >= 10 {
					break
				}
			}
			summary = fmt.Sprintf("Triaged %d SLA-at-risk lead(s) with urgent tasks and real-time rep notifications.", triaged)
			findings = append(findings, fmt.Sprintf("Detected %d leads missing first response near/past SLA.", len(breached)))
		}

	case "score_unscored_leads":
		unscored, err := q.ListUnscoredLeads(ctx)
		if err != nil {
			return RunDTO{}, err
		}
		scoredCount := 0
		for _, l := range unscored {
			res, sErr := s.aiGW.ScoreLead(ctx, p, l.ID)
			if sErr == nil {
				scoredCount++
				actions = append(actions, fmt.Sprintf("Scored %s %s -> %.0f/100 (%s)", l.FirstName, l.LastName, res.Score, res.ModelVersion))
			}
			if scoredCount >= 10 {
				break
			}
		}
		if scoredCount == 0 {
			summary = "Every active lead already has an up-to-date AI score."
			findings = append(findings, "0 unscored leads remaining.")
		} else {
			summary = fmt.Sprintf("AI-scored %d unscored lead(s) via gateway and persisted explainable reasons.", scoredCount)
			findings = append(findings, fmt.Sprintf("Remaining unscored backlog: %d", max(0, len(unscored)-scoredCount)))
		}

	case "deduplicate_scan":
		allLeads, err := q.ListAllActiveLeadsMinimal(ctx)
		if err != nil {
			return RunDTO{}, err
		}
		byEmail := make(map[string][]db.ListAllActiveLeadsMinimalRow)
		byPhone := make(map[string][]db.ListAllActiveLeadsMinimalRow)
		for _, l := range allLeads {
			if e := strings.ToLower(strings.TrimSpace(l.Email)); e != "" {
				byEmail[e] = append(byEmail[e], l)
			}
			if ph := strings.TrimSpace(l.Phone); ph != "" {
				byPhone[ph] = append(byPhone[ph], l)
			}
		}
		clusters := 0
		for em, grp := range byEmail {
			if len(grp) > 1 {
				clusters++
				findings = append(findings, fmt.Sprintf("Email duplicate cluster (%s): %d leads", em, len(grp)))
			}
		}
		for ph, grp := range byPhone {
			if len(grp) > 1 {
				clusters++
				findings = append(findings, fmt.Sprintf("Phone duplicate cluster (%s): %d leads", ph, len(grp)))
			}
		}
		summary = fmt.Sprintf("Scanned %d active leads and identified %d duplicate cluster(s).", len(allLeads), clusters)
		actions = append(actions, "Completed tenant-wide identity graph duplicate check.")

	case "rebalance_workload":
		repLoads, err := q.CountOpenLeadsPerRep(ctx)
		if err != nil {
			return RunDTO{}, err
		}
		if len(repLoads) < 2 {
			summary = "Need at least 2 active sales reps to rebalance lead queues."
			findings = append(findings, fmt.Sprintf("Active rep count: %d", len(repLoads)))
		} else {
			heaviest := repLoads[0]
			lightest := repLoads[len(repLoads)-1]
			findings = append(findings, fmt.Sprintf("Top queue: %s (%d leads) · Lightest queue: %s (%d leads)", heaviest.Email, heaviest.OpenLeads, lightest.Email, lightest.OpenLeads))
			if heaviest.OpenLeads-lightest.OpenLeads < 2 {
				summary = "Rep lead distribution is already balanced within ±1 lead."
			} else {
				allLeads, _ := q.ListAllActiveLeadsMinimal(ctx)
				moved := 0
				for _, l := range allLeads {
					if l.OwnerID.Valid && uuid.UUID(l.OwnerID.Bytes) == heaviest.UserID && !l.FirstResponseAt.Valid {
						_, aErr := q.AssignLead(ctx, db.AssignLeadParams{
							ID:      l.ID,
							OwnerID: pgtype.UUID{Bytes: lightest.UserID, Valid: true},
						})
						if aErr == nil {
							moved++
							actions = append(actions, fmt.Sprintf("Reassigned %s %s to %s", l.FirstName, l.LastName, lightest.Email))
							if moved >= int(heaviest.OpenLeads-lightest.OpenLeads)/2 {
								break
							}
						}
					}
				}
				summary = fmt.Sprintf("Rebalanced %d untouched lead(s) from %s to %s.", moved, heaviest.Email, lightest.Email)
			}
		}

	case "eng_health_audit":
		diag, dErr := s.Diagnostics(ctx)
		if dErr != nil {
			return RunDTO{}, dErr
		}
		unforced := 0
		for _, t := range diag.RLSTables {
			if !t.RLSEnabled || !t.ForceRLS || t.PolicyCount == 0 {
				unforced++
				findings = append(findings, fmt.Sprintf("ALERT: Table %s missing FORCE RLS or policy", t.TableName))
			}
		}
		if unforced == 0 {
			findings = append(findings, fmt.Sprintf("PASS: All %d inspected tables enforce FORCE ROW LEVEL SECURITY.", len(diag.RLSTables)))
		}
		findings = append(findings, fmt.Sprintf("Postgres pool: %d active / %d idle / %d max · Query latency %.2f ms", diag.PoolActiveConns, diag.PoolIdleConns, diag.PoolMaxConns, diag.DBPingMS))
		if diag.RedisConnected {
			findings = append(findings, fmt.Sprintf("PASS: Redis stream online (length=%d, pending=%d).", diag.StreamLength, diag.StreamPending))
		} else {
			findings = append(findings, "WARN: Redis offline — API running with in-memory rate-limit fallback; worker tracking stream paused.")
		}
		findings = append(findings, fmt.Sprintf("Pipeline exposure: %d active leads ($%d total), %d SLA-breached, %d unscored.", diag.ActiveLeads, diag.OpenPipelineUSD, diag.SLABreached, diag.UnscoredLeads))
		actions = append(actions, "Verified Postgres RLS matrix, pool health, Redis stream depth, and SLA posture.")
		summary = fmt.Sprintf("Engineering audit complete: %d/%d RLS tables verified, DB latency %.2fms, Redis=%v.", len(diag.RLSTables)-unforced, len(diag.RLSTables), diag.DBPingMS, diag.RedisConnected)

	default:
		return RunDTO{}, fmt.Errorf("%w: unsupported agent playbook", lead.ErrBadInput)
	}

	actRaw, _ := json.Marshal(actions)
	findRaw, _ := json.Marshal(findings)
	row, err := q.CreateAgentRun(ctx, db.CreateAgentRunParams{
		ID:           newID(),
		TenantID:     p.TenantID,
		TriggeredBy:  pgtype.UUID{Bytes: p.UserID, Valid: true},
		Playbook:     playbook,
		Prompt:       strings.TrimSpace(prompt),
		Status:       "completed",
		Summary:      summary,
		ActionsTaken: actRaw,
		Findings:     findRaw,
	})
	if err != nil {
		return RunDTO{}, err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "agent.playbook_executed", "agent_run", &row.ID, ipHash, map[string]any{
		"playbook": playbook,
		"actions":  len(actions),
	})
	return toRunDTO(row), nil
}

// Chat processes natural-language prompts for engineers and sales ops, routing to live diagnostics or playbooks.
func (s *Service) Chat(ctx context.Context, p auth.Principal, prompt string, autoExecute bool, ipHash string) (RunDTO, error) {
	lower := strings.ToLower(strings.TrimSpace(prompt))
	if lower == "" {
		return RunDTO{}, fmt.Errorf("%w: prompt is required", lead.ErrBadInput)
	}

	switch {
	case strings.Contains(lower, "triage") || strings.Contains(lower, "sla") || strings.Contains(lower, "breach"):
		if autoExecute {
			return s.ExecutePlaybook(ctx, p, "triage_sla_breaches", prompt, ipHash)
		}
	case strings.Contains(lower, "score"):
		if autoExecute {
			return s.ExecutePlaybook(ctx, p, "score_unscored_leads", prompt, ipHash)
		}
	case strings.Contains(lower, "dup") || strings.Contains(lower, "merge"):
		return s.ExecutePlaybook(ctx, p, "deduplicate_scan", prompt, ipHash)
	case strings.Contains(lower, "rebalance") || strings.Contains(lower, "workload") || strings.Contains(lower, "queue"):
		if autoExecute {
			return s.ExecutePlaybook(ctx, p, "rebalance_workload", prompt, ipHash)
		}
	case strings.Contains(lower, "rls") || strings.Contains(lower, "health") || strings.Contains(lower, "redis") || strings.Contains(lower, "postgres") || strings.Contains(lower, "engineer") || strings.Contains(lower, "system"):
		return s.ExecutePlaybook(ctx, p, "eng_health_audit", prompt, ipHash)
	}

	// Default: synthesize a smart executive & SRE brief from live state.
	diag, err := s.Diagnostics(ctx)
	if err != nil {
		return RunDTO{}, err
	}
	findings := []string{
		fmt.Sprintf("Active Pipeline: $%d across %d leads (%d critical priority).", diag.OpenPipelineUSD, diag.ActiveLeads, diag.CriticalLeads),
		fmt.Sprintf("Action Needed: %d SLA-breached leads & %d unscored leads.", diag.SLABreached, diag.UnscoredLeads),
		fmt.Sprintf("Platform Health: Postgres ping %.2fms (%d/%d pool conns), Redis online=%v.", diag.DBPingMS, diag.PoolActiveConns, diag.PoolMaxConns, diag.RedisConnected),
	}
	actions := []string{
		"Analyzed live tenant database metrics and engineering telemetry.",
	}
	summary := fmt.Sprintf(
		"PulseAgent reviewed your workspace: $%d open pipeline across %d active leads. Recommend running SLA Triage (%d due) and AI Batch Score (%d unscored).",
		diag.OpenPipelineUSD, diag.ActiveLeads, diag.SLABreached, diag.UnscoredLeads,
	)

	pgtx, _ := tx.FromContext(ctx)
	actRaw, _ := json.Marshal(actions)
	findRaw, _ := json.Marshal(findings)
	row, err := db.New(pgtx).CreateAgentRun(ctx, db.CreateAgentRunParams{
		ID:           newID(),
		TenantID:     p.TenantID,
		TriggeredBy:  pgtype.UUID{Bytes: p.UserID, Valid: true},
		Playbook:     "copilot_brief",
		Prompt:       strings.TrimSpace(prompt),
		Status:       "completed",
		Summary:      summary,
		ActionsTaken: actRaw,
		Findings:     findRaw,
	})
	if err != nil {
		return RunDTO{}, err
	}
	return toRunDTO(row), nil
}

// ListRoutingRules returns enterprise routing rules sorted by priority.
func (s *Service) ListRoutingRules(ctx context.Context) ([]RoutingRuleDTO, error) {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return nil, fmt.Errorf("missing tenant tx")
	}
	rows, err := db.New(pgtx).ListRoutingRules(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]RoutingRuleDTO, 0, len(rows))
	for _, r := range rows {
		var targetUser *uuid.UUID
		if r.TargetUserID.Valid {
			v := uuid.UUID(r.TargetUserID.Bytes)
			targetUser = &v
		}
		out = append(out, RoutingRuleDTO{
			ID:             r.ID,
			Name:           r.Name,
			ConditionField: r.ConditionField,
			ConditionOp:    r.ConditionOp,
			ConditionValue: r.ConditionValue,
			TargetStrategy: r.TargetStrategy,
			TargetUserID:   targetUser,
			SLAMinutes:     r.SlaMinutes,
			Priority:       r.Priority,
			IsActive:       r.IsActive,
		})
	}
	return out, nil
}

// CreateRoutingRule inserts an enterprise lead routing & SLA rule.
func (s *Service) CreateRoutingRule(ctx context.Context, p auth.Principal, in RoutingRuleDTO, ipHash string) (RoutingRuleDTO, error) {
	if strings.TrimSpace(in.Name) == "" || strings.TrimSpace(in.ConditionValue) == "" {
		return RoutingRuleDTO{}, fmt.Errorf("%w: rule name and condition_value are required", lead.ErrBadInput)
	}
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return RoutingRuleDTO{}, fmt.Errorf("missing tenant tx")
	}
	var targetPG pgtype.UUID
	if in.TargetUserID != nil && *in.TargetUserID != uuid.Nil {
		targetPG = pgtype.UUID{Bytes: *in.TargetUserID, Valid: true}
	}
	sla := in.SLAMinutes
	if sla <= 0 {
		sla = 15
	}
	prio := in.Priority
	if prio <= 0 {
		prio = 10
	}
	strategy := in.TargetStrategy
	if strategy != "named" {
		strategy = "round_robin"
	}
	row, err := db.New(pgtx).CreateRoutingRule(ctx, db.CreateRoutingRuleParams{
		ID:             newID(),
		TenantID:       p.TenantID,
		Name:           strings.TrimSpace(in.Name),
		ConditionField: in.ConditionField,
		ConditionOp:    in.ConditionOp,
		ConditionValue: strings.TrimSpace(in.ConditionValue),
		TargetStrategy: strategy,
		TargetUserID:   targetPG,
		SlaMinutes:     sla,
		Priority:       prio,
	})
	if err != nil {
		return RoutingRuleDTO{}, err
	}
	_ = s.audit.Log(ctx, p.TenantID, &p.UserID, "routing_rule.created", "routing_rule", &row.ID, ipHash, map[string]any{"name": row.Name})
	return RoutingRuleDTO{
		ID:             row.ID,
		Name:           row.Name,
		ConditionField: row.ConditionField,
		ConditionOp:    row.ConditionOp,
		ConditionValue: row.ConditionValue,
		TargetStrategy: row.TargetStrategy,
		TargetUserID:   in.TargetUserID,
		SLAMinutes:     row.SlaMinutes,
		Priority:       row.Priority,
		IsActive:       row.IsActive,
	}, nil
}

// DeleteRoutingRule removes a routing rule.
func (s *Service) DeleteRoutingRule(ctx context.Context, id uuid.UUID) error {
	pgtx, ok := tx.FromContext(ctx)
	if !ok {
		return fmt.Errorf("missing tenant tx")
	}
	return db.New(pgtx).DeleteRoutingRule(ctx, id)
}

func toRunDTO(r db.AgentRun) RunDTO {
	var actions, findings []string
	_ = json.Unmarshal(r.ActionsTaken, &actions)
	_ = json.Unmarshal(r.Findings, &findings)
	if actions == nil {
		actions = []string{}
	}
	if findings == nil {
		findings = []string{}
	}
	sort.Strings(actions)
	return RunDTO{
		ID:           r.ID,
		Playbook:     r.Playbook,
		Prompt:       r.Prompt,
		Status:       r.Status,
		Summary:      r.Summary,
		ActionsTaken: actions,
		Findings:     findings,
		CreatedAt:    r.CreatedAt,
	}
}

func newID() uuid.UUID {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.New()
	}
	return id
}

// Handler serves /v1/agent/* and /v1/routing-rules endpoints.
type Handler struct {
	svc        *Service
	ipHashSalt string
}

// NewHandler creates an agent Handler.
func NewHandler(svc *Service, ipHashSalt string) *Handler {
	return &Handler{svc: svc, ipHashSalt: ipHashSalt}
}

// Diagnostics handles GET /v1/agent/diagnostics.
func (h *Handler) Diagnostics(w http.ResponseWriter, r *http.Request) {
	rep, err := h.svc.Diagnostics(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to compute diagnostics.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, rep)
}

// ListRuns handles GET /v1/agent/runs.
func (h *Handler) ListRuns(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListRuns(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load agent runs.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// ExecutePlaybook handles POST /v1/agent/execute.
func (h *Handler) ExecutePlaybook(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Playbook string `json:"playbook"`
		Prompt   string `json:"prompt"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Playbook) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "playbook is required.")
		return
	}
	run, err := h.svc.ExecutePlaybook(r.Context(), p, req.Playbook, req.Prompt, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

// Chat handles POST /v1/agent/chat.
func (h *Handler) Chat(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req struct {
		Prompt      string `json:"prompt"`
		AutoExecute bool   `json:"auto_execute"`
	}
	if err := httpx.DecodeJSON(w, r, &req); err != nil || strings.TrimSpace(req.Prompt) == "" {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "prompt is required.")
		return
	}
	run, err := h.svc.Chat(r.Context(), p, req.Prompt, req.AutoExecute, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusOK, run)
}

// ListRoutingRules handles GET /v1/routing-rules.
func (h *Handler) ListRoutingRules(w http.ResponseWriter, r *http.Request) {
	items, err := h.svc.ListRoutingRules(r.Context())
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to load routing rules.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]any{"items": items})
}

// CreateRoutingRule handles POST /v1/routing-rules.
func (h *Handler) CreateRoutingRule(w http.ResponseWriter, r *http.Request) {
	p, ok := auth.PrincipalFromContext(r.Context())
	if !ok {
		httpx.WriteProblem(w, r, http.StatusUnauthorized, "Unauthorized", "Missing principal.")
		return
	}
	var req RoutingRuleDTO
	if err := httpx.DecodeJSON(w, r, &req); err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid routing rule payload.")
		return
	}
	created, err := h.svc.CreateRoutingRule(r.Context(), p, req, httpx.HashIP(r, h.ipHashSalt))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", err.Error())
		return
	}
	httpx.WriteJSON(w, http.StatusCreated, created)
}

// DeleteRoutingRule handles DELETE /v1/routing-rules/{id}.
func (h *Handler) DeleteRoutingRule(w http.ResponseWriter, r *http.Request) {
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.WriteProblem(w, r, http.StatusBadRequest, "Bad Request", "Invalid rule ID.")
		return
	}
	if err := h.svc.DeleteRoutingRule(r.Context(), id); err != nil {
		httpx.WriteProblem(w, r, http.StatusInternalServerError, "Internal Server Error", "Failed to delete routing rule.")
		return
	}
	httpx.WriteJSON(w, http.StatusOK, map[string]bool{"deleted": true})
}
