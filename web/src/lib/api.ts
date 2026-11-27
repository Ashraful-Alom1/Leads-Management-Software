"use client";

import { getIdToken } from "./firebase";

export const API_BASE = process.env.NEXT_PUBLIC_API_URL || "http://localhost:8080";

export interface UserProfile {
  id: string;
  tenant_id: string;
  email: string;
  full_name: string;
  role: "rep" | "manager" | "admin" | "exec";
  is_active: boolean;
  tracking_acknowledged: boolean;
  tracking_acknowledged_at?: string | null;
}

export interface Team {
  id: string;
  name: string;
  manager_id?: string | null;
  member_ids: string[];
}

export interface TenantSettings {
  routing_strategy: string;
  sla_response_minutes: number;
  ai_enabled: boolean;
  ai_default_tone: string;
  ai_monthly_budget_usd: number;
  event_retention_days: number;
  tracking_notice_text: string;
}

export interface SessionResponse {
  user: UserProfile;
  first_login: boolean;
  mfa_required: boolean;
}

export interface Stage {
  id: string;
  pipeline_id: string;
  name: string;
  position: number;
  is_won: boolean;
  is_lost: boolean;
}

export interface Pipeline {
  id: string;
  name: string;
  is_default: boolean;
  stages: Stage[];
}

export interface Lead {
  id: string;
  tenant_id: string;
  account_id?: string | null;
  owner_id?: string | null;
  pipeline_id: string;
  stage_id: string;
  first_name: string;
  last_name: string;
  email: string;
  phone: string;
  company: string;
  job_title: string;
  deal_value_usd: number;
  priority: "critical" | "high" | "medium" | "low";
  territory: string;
  source: string;
  campaign: string;
  status: string;
  score?: number | null;
  score_version: string;
  score_reasons: string[];
  stage_entered_at: string;
  first_response_at?: string | null;
  sla_due_at?: string | null;
  version: number;
  created_at: string;
  updated_at: string;
  duplicate_ids?: string[];
}

export interface Account {
  id: string;
  name: string;
  domain: string;
  industry: string;
  size_band: string;
  arr_usd: number;
  tier: string;
  territory: string;
  owner_id?: string | null;
  health_score: number;
  notes: string;
  lead_count: number;
  pipeline_value_usd: number;
  avg_lead_score: number;
  created_at: string;
}

export interface AgentDiagnostics {
  generated_at: string;
  db_ping_ms: number;
  pool_total_conns: number;
  pool_idle_conns: number;
  pool_active_conns: number;
  pool_max_conns: number;
  redis_connected: boolean;
  stream_length: number;
  stream_pending: number;
  rls_tables: Array<{ table_name: string; rls_enabled: boolean; force_rls: boolean; policy_count: number }>;
  active_leads: number;
  unscored_leads: number;
  sla_breached: number;
  critical_leads: number;
  open_pipeline_usd: number;
  active_webhooks: number;
  ai_month_cost_usd: number;
  ai_month_tokens: number;
}

export interface AgentRun {
  id: string;
  playbook: string;
  prompt: string;
  status: string;
  summary: string;
  actions_taken: string[];
  findings: string[];
  created_at: string;
}

export interface RoutingRule {
  id: string;
  name: string;
  condition_field: string;
  condition_op: string;
  condition_value: string;
  target_strategy: string;
  target_user_id?: string | null;
  sla_minutes: number;
  priority: number;
  is_active: boolean;
}

export interface Activity {
  id: string;
  lead_id: string;
  user_id?: string | null;
  type: "call" | "email" | "note" | "meeting" | "whatsapp" | "stage_change";
  direction: string;
  subject: string;
  body: string;
  duration_sec?: number | null;
  outcome: string;
  occurred_at: string;
}

export interface InboxMessage {
  id: string;
  lead_id: string;
  lead_name: string;
  lead_email: string;
  lead_phone: string;
  company: string;
  type: "email" | "whatsapp";
  direction: string;
  subject: string;
  body: string;
  outcome: string;
  occurred_at: string;
}

export interface Task {
  id: string;
  lead_id?: string | null;
  assignee_id?: string | null;
  title: string;
  due_at?: string | null;
  completed_at?: string | null;
}

export interface AIScoreResponse {
  decision_id: string;
  lead_id: string;
  score: number;
  confidence: string;
  reasons: string[];
  model_version: string;
}

export interface AISummaryResponse {
  decision_id: string;
  lead_id: string;
  summary: string;
  key_facts: string[];
  model_version: string;
}

export interface AIDraftResponse {
  decision_id: string;
  lead_id: string;
  subject: string;
  body: string;
  facts_used: string[];
  requires_approval: boolean;
  model_version: string;
}

export interface AIActionDecision {
  decision_id: string;
  lead_id: string;
  action: string;
  candidate_actions: string[];
  propensity: number;
  rationale: string;
  policy_version: string;
  model_version: string;
}

export interface RepActivityDaily {
  day: string;
  active_ms: number;
  idle_ms: number;
  leads_touched: number;
  calls: number;
  emails: number;
  tasks_done: number;
}

export interface RepActivitySummary {
  user_id: string;
  full_name: string;
  email: string;
  role: string;
  active_ms: number;
  idle_ms: number;
  leads_touched: number;
  calls: number;
  emails: number;
  tasks_done: number;
}

export interface StuckLead {
  id: string;
  first_name: string;
  last_name: string;
  company: string;
  email: string;
  owner_id?: string | null;
  stage_id: string;
  stage_entered_at: string;
  created_at: string;
}

export interface LeadEngagementDaily {
  day: string;
  rep_active_ms: number;
  rep_touches: number;
  email_opens: number;
  link_clicks: number;
  site_visits: number;
  replies: number;
}

export interface FunnelStage {
  stage_id: string;
  stage_name: string;
  position: number;
  is_won: boolean;
  is_lost: boolean;
  lead_count: number;
}

export interface SpeedToLeadStats {
  sample_size: number;
  responded_count: number;
  median_response_min: number;
  avg_response_min: number;
  sla_compliance_pct: number;
}

export interface NotificationItem {
  id: string;
  title: string;
  body: string;
  entity_type: string;
  entity_id?: string | null;
  read_at?: string | null;
  created_at: string;
}

function getApiBase(): string {
  const envUrl = process.env.NEXT_PUBLIC_API_URL;
  if (typeof window !== "undefined") {
    const host = window.location.hostname;
    // If browsing via a LAN IP (e.g. 10.x.x.x:3000) while .env.local has localhost:8080, use the same host
    if (envUrl && (!envUrl.includes("localhost") || host === "localhost" || host === "127.0.0.1")) {
      return envUrl;
    }
    return `${window.location.protocol}//${host}:8080`;
  }
  return envUrl || "http://localhost:8080";
}

async function apiFetch<T>(path: string, init?: RequestInit): Promise<T> {
  const token = await getIdToken();
  const headers = new Headers(init?.headers);
  headers.set("Content-Type", "application/json");
  if (token) {
    headers.set("Authorization", `Bearer ${token}`);
  }
  const base = getApiBase();
  let res: Response;
  try {
    res = await fetch(`${base}${path}`, { ...init, headers });
  } catch {
    throw new Error(
      `Cannot reach LeadPulse API at ${base}. Ensure Docker Postgres is running and start 'go run ./cmd/api'.`
    );
  }
  if (!res.ok) {
    let detail = `HTTP ${res.status}`;
    try {
      const prob = await res.json();
      if (prob?.detail) detail = prob.detail;
    } catch {
      // ignore non-JSON body
    }
    throw new Error(detail);
  }
  return res.json() as Promise<T>;
}

export const api = {
  createSession: () => apiFetch<SessionResponse>("/v1/auth/session", { method: "POST" }),
  getMe: () => apiFetch<UserProfile>("/v1/me"),
  updateMe: (full_name: string) =>
    apiFetch<UserProfile>("/v1/me", { method: "PATCH", body: JSON.stringify({ full_name }) }),
  acknowledgeTracking: () =>
    apiFetch<UserProfile>("/v1/me/acknowledge-tracking", { method: "POST" }),
  listUsers: () =>
    apiFetch<{ items: Array<{ id: string; email: string; full_name: string; role: string; is_active: boolean }> }>("/v1/users"),
  inviteUser: (body: { email: string; full_name: string; role: "rep" | "manager" | "admin" | "exec" }) =>
    apiFetch<{ id: string; email: string; full_name: string; role: string }>("/v1/users", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  updateUserAdmin: (id: string, body: { role: "rep" | "manager" | "admin" | "exec"; is_active: boolean }) =>
    apiFetch<UserProfile>(`/v1/users/${id}`, {
      method: "PATCH",
      body: JSON.stringify(body),
    }),
  listTeams: () => apiFetch<{ items: Team[] }>("/v1/teams"),
  createTeam: (body: { name: string; manager_id?: string | null }) =>
    apiFetch<Team>("/v1/teams", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  addTeamMember: (teamId: string, user_id: string) =>
    apiFetch<{ ok: boolean }>(`/v1/teams/${teamId}/members`, {
      method: "POST",
      body: JSON.stringify({ user_id }),
    }),
  getTenantSettings: () => apiFetch<TenantSettings>("/v1/tenant/settings"),
  updateTenantSettings: (body: TenantSettings) =>
    apiFetch<TenantSettings>("/v1/tenant/settings", {
      method: "PATCH",
      body: JSON.stringify(body),
    }),

  listPipelines: () => apiFetch<{ items: Pipeline[] }>("/v1/pipelines"),
  createPipeline: (body: { name: string; is_default?: boolean }) =>
    apiFetch<Pipeline>("/v1/pipelines", { method: "POST", body: JSON.stringify(body) }),
  createStage: (pipelineId: string, body: { name: string; position: number; is_won?: boolean; is_lost?: boolean }) =>
    apiFetch<Stage>(`/v1/pipelines/${pipelineId}/stages`, { method: "POST", body: JSON.stringify(body) }),
  deleteStage: (stageId: string) => apiFetch<{ deleted: boolean }>(`/v1/stages/${stageId}`, { method: "DELETE" }),

  listLeads: (params?: { stage?: string; owner?: string; score_gt?: number; search?: string; cursor?: string; limit?: number }) => {
    const qs = new URLSearchParams();
    if (params?.stage) qs.set("stage", params.stage);
    if (params?.owner) qs.set("owner", params.owner);
    if (params?.score_gt !== undefined) qs.set("score_gt", String(params.score_gt));
    if (params?.search) qs.set("search", params.search);
    if (params?.cursor) qs.set("cursor", params.cursor);
    if (params?.limit) qs.set("limit", String(params.limit));
    const suffix = qs.toString() ? `?${qs.toString()}` : "";
    return apiFetch<{ items: Lead[]; next_cursor?: string | null }>(`/v1/leads${suffix}`);
  },
  createLead: (body: {
    first_name: string;
    last_name: string;
    email?: string;
    phone?: string;
    company?: string;
    job_title?: string;
    deal_value_usd?: number;
    priority?: "critical" | "high" | "medium" | "low";
    territory?: string;
    account_id?: string;
    source?: string;
    campaign?: string;
    pipeline_id?: string;
    stage_id?: string;
    assign_strategy?: "manual" | "round_robin";
  }) =>
    apiFetch<Lead>("/v1/leads", {
      method: "POST",
      headers: { "Idempotency-Key": crypto.randomUUID() },
      body: JSON.stringify(body),
    }),
  importLeads: (leads: Array<{ first_name: string; last_name: string; email?: string; phone?: string; company?: string; source?: string }>) =>
    apiFetch<{ created_count: number; duplicate_warnings: number; items: Lead[] }>("/v1/leads/import", {
      method: "POST",
      body: JSON.stringify({ assign_strategy: "round_robin", leads }),
    }),
  bulkLeadAction: (body: { ids: string[]; action: "assign" | "stage" | "delete"; stage_id?: string; owner_id?: string }) =>
    apiFetch<{ affected: number }>("/v1/leads/bulk", {
      method: "POST",
      body: JSON.stringify(body),
    }),
  getLead: (id: string) => apiFetch<Lead>(`/v1/leads/${id}`),
  updateLead: (
    id: string,
    body: {
      version: number;
      stage_id?: string;
      first_name?: string;
      last_name?: string;
      email?: string;
      phone?: string;
      company?: string;
      job_title?: string;
      deal_value_usd?: number;
      priority?: string;
      territory?: string;
      status?: string;
    }
  ) =>
    apiFetch<Lead>(`/v1/leads/${id}`, {
      method: "PATCH",
      headers: { "If-Match": String(body.version) },
      body: JSON.stringify(body),
    }),
  deleteLead: (id: string) => apiFetch<{ deleted: boolean }>(`/v1/leads/${id}`, { method: "DELETE" }),
  assignLead: (id: string, strategy: "manual" | "round_robin", owner_id?: string) =>
    apiFetch<Lead>(`/v1/leads/${id}/assign`, {
      method: "POST",
      body: JSON.stringify({ strategy, owner_id }),
    }),
  findLeadDuplicates: (id: string) => apiFetch<{ items: Lead[] }>(`/v1/leads/${id}/duplicates`),
  mergeLead: (targetId: string, source_lead_id: string) =>
    apiFetch<Lead>(`/v1/leads/${targetId}/merge`, {
      method: "POST",
      body: JSON.stringify({ source_lead_id }),
    }),

  getLeadTimeline: (id: string) =>
    apiFetch<{ activities: Activity[]; tasks: Task[] }>(`/v1/leads/${id}/timeline`),
  getLeadEngagement: (id: string) =>
    apiFetch<{ items: LeadEngagementDaily[] }>(`/v1/leads/${id}/engagement`),
  listInbox: () => apiFetch<{ items: InboxMessage[] }>("/v1/inbox"),
  createActivity: (body: {
    lead_id: string;
    type: "call" | "email" | "note" | "meeting" | "whatsapp";
    direction?: string;
    subject?: string;
    body?: string;
    duration_sec?: number;
    outcome?: string;
    ai_decision_id?: string;
  }) => apiFetch<Activity>("/v1/activities", { method: "POST", body: JSON.stringify(body) }),

  listTasks: (onlyOpen = true) => apiFetch<{ items: Task[] }>(`/v1/tasks?only_open=${onlyOpen}`),
  createTask: (body: { lead_id?: string; assignee_id?: string; title: string; due_at?: string }) =>
    apiFetch<Task>("/v1/tasks", { method: "POST", body: JSON.stringify(body) }),
  completeTask: (id: string) =>
    apiFetch<Task>(`/v1/tasks/${id}`, { method: "PATCH", body: JSON.stringify({ completed: true }) }),

  scoreLead: (leadId: string) =>
    apiFetch<AIScoreResponse>(`/v1/ai/score/${leadId}`, { method: "POST" }),
  summarizeLead: (leadId: string) =>
    apiFetch<AISummaryResponse>(`/v1/ai/summary/${leadId}`, { method: "POST" }),
  draftEmail: (body: { lead_id: string; intent: string; tone: "concise" | "warm" | "executive" }) =>
    apiFetch<AIDraftResponse>("/v1/ai/draft-email", { method: "POST", body: JSON.stringify(body) }),
  recommendNextAction: (leadId: string) =>
    apiFetch<AIActionDecision>(`/v1/ai/next-action/${leadId}`, { method: "POST" }),
  submitAIFeedback: (decisionId: string, action: "accepted" | "edited" | "dismissed", rating?: 1 | -1) =>
    apiFetch<{ decision_id: string; response: string }>(`/v1/ai/suggestions/${decisionId}/feedback`, {
      method: "POST",
      body: JSON.stringify({ action, rating }),
    }),

  getFunnel: () => apiFetch<{ stages: FunnelStage[] }>("/v1/analytics/funnel"),
  getSpeedToLead: () => apiFetch<SpeedToLeadStats>("/v1/analytics/speed-to-lead"),
  getStuckLeads: () => apiFetch<{ items: StuckLead[] }>("/v1/analytics/stuck-leads"),
  getRepSummary: () => apiFetch<{ items: RepActivitySummary[]; audited: boolean }>("/v1/analytics/rep-summary"),
  getRepActivity: (userId: string) =>
    apiFetch<{ items: RepActivityDaily[]; audited: boolean }>(`/v1/analytics/reps/${userId}/activity`),

  listNotifications: () => apiFetch<{ items: NotificationItem[] }>("/v1/notifications"),
  markNotificationRead: (id: string) =>
    apiFetch<{ ok: boolean }>(`/v1/notifications/${id}/read`, { method: "POST" }),

  getMyTrackingData: () =>
    apiFetch<{
      user_id: string;
      tracking_acknowledged: boolean;
      retention: Record<string, string>;
      never_recorded: string[];
      daily_summary: RepActivityDaily[];
      recent_events: Array<{ event_id: string; ts_server: string; type: string; entity_type?: string }>;
    }>("/v1/privacy/my-tracking-data"),
  eraseLead: (leadId: string, legal_hold = false) =>
    apiFetch<{ id: string; status: string }>(`/v1/privacy/leads/${leadId}/erase`, {
      method: "POST",
      body: JSON.stringify({ legal_hold }),
    }),

  listWebhooks: () =>
    apiFetch<{ items: Array<{ id: string; url: string; events: string[]; is_active: boolean; created_at: string }> }>("/v1/webhooks"),
  createWebhook: (url: string, events: string[]) =>
    apiFetch<{ webhook: { id: string; url: string }; secret: string }>("/v1/webhooks", {
      method: "POST",
      body: JSON.stringify({ url, events }),
    }),
  deleteWebhook: (id: string) =>
    apiFetch<{ deleted: boolean }>(`/v1/webhooks/${id}`, { method: "DELETE" }),

  listAPIKeys: () =>
    apiFetch<{ items: Array<{ id: string; name: string; key_prefix: string; created_at: string }> }>("/v1/api-keys"),
  createAPIKey: (name: string) =>
    apiFetch<{ id: string; name: string; key_prefix: string; api_key: string }>("/v1/api-keys", {
      method: "POST",
      body: JSON.stringify({ name }),
    }),
  revokeAPIKey: (id: string) =>
    apiFetch<{ revoked: boolean }>(`/v1/api-keys/${id}`, { method: "DELETE" }),

  captureFormLead: async (
    apiKey: string,
    payload: { first_name: string; last_name?: string; email?: string; phone?: string; company?: string; campaign?: string; source?: string }
  ): Promise<Lead> => {
    const base = getApiBase();
    let res: Response;
    try {
      res = await fetch(`${base}/v1/capture/forms/${encodeURIComponent(apiKey)}`, {
        method: "POST",
        headers: { "Content-Type": "application/json", "Idempotency-Key": crypto.randomUUID() },
        body: JSON.stringify(payload),
      });
    } catch {
      throw new Error(`Cannot reach LeadPulse API at ${base}.`);
    }
    if (!res.ok) {
      let detail = `HTTP ${res.status}`;
      try {
        const prob = await res.json();
        if (prob?.detail) detail = prob.detail;
      } catch {
        // ignore
      }
      throw new Error(detail);
    }
    return res.json() as Promise<Lead>;
  },

  listAuditLogs: () =>
    apiFetch<{ items: Array<{ id: string; actor_id?: string; action: string; entity_type: string; at: string }> }>("/v1/audit"),

  listAccounts: () => apiFetch<{ items: Account[] }>("/v1/accounts"),
  createAccount: (body: {
    name: string;
    domain?: string;
    industry?: string;
    size_band?: string;
    arr_usd?: number;
    tier?: string;
    territory?: string;
    health_score?: number;
    notes?: string;
  }) => apiFetch<Account>("/v1/accounts", { method: "POST", body: JSON.stringify(body) }),
  getAccount: (id: string) =>
    apiFetch<{
      account: Account;
      committee: Array<{
        id: string;
        first_name: string;
        last_name: string;
        email: string;
        job_title: string;
        priority: string;
        deal_value_usd: number;
        stage_id: string;
      }>;
    }>(`/v1/accounts/${id}`),
  updateAccount: (id: string, body: Partial<Account>) =>
    apiFetch<Account>(`/v1/accounts/${id}`, { method: "PATCH", body: JSON.stringify(body) }),

  getAgentDiagnostics: () => apiFetch<AgentDiagnostics>("/v1/agent/diagnostics"),
  listAgentRuns: () => apiFetch<{ items: AgentRun[] }>("/v1/agent/runs"),
  executeAgentPlaybook: (playbook: string, prompt?: string) =>
    apiFetch<AgentRun>("/v1/agent/execute", { method: "POST", body: JSON.stringify({ playbook, prompt: prompt || "" }) }),
  chatAgent: (prompt: string, auto_execute = true) =>
    apiFetch<AgentRun>("/v1/agent/chat", { method: "POST", body: JSON.stringify({ prompt, auto_execute }) }),

  listRoutingRules: () => apiFetch<{ items: RoutingRule[] }>("/v1/routing-rules"),
  createRoutingRule: (body: {
    name: string;
    condition_field: string;
    condition_op: string;
    condition_value: string;
    target_strategy: string;
    sla_minutes: number;
    priority: number;
  }) => apiFetch<RoutingRule>("/v1/routing-rules", { method: "POST", body: JSON.stringify(body) }),
  deleteRoutingRule: (id: string) => apiFetch<{ deleted: boolean }>(`/v1/routing-rules/${id}`, { method: "DELETE" }),
};
