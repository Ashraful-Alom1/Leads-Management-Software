"use client";

import { useEffect, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Users,
  GitBranch,
  Sliders,
  Webhook,
  ScrollText,
  Trash2,
  Plus,
  Send,
  Copy,
} from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api, TenantSettings } from "@/lib/api";
import { useToast } from "@/components/ui/Toast";

type SettingsTab = "users" | "pipelines" | "workspace" | "integrations" | "audit";

export default function SettingsPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [tab, setTab] = useState<SettingsTab>("users");

  // Users & Teams state
  const [inviteEmail, setInviteEmail] = useState("");
  const [inviteName, setInviteName] = useState("");
  const [inviteRole, setInviteRole] = useState<"rep" | "manager" | "admin" | "exec">("rep");
  const [teamName, setTeamName] = useState("");
  const [teamMemberPick, setTeamMemberPick] = useState<Record<string, string>>({});

  // Pipeline state
  const [newPipeName, setNewPipeName] = useState("");
  const [stageForm, setStageForm] = useState({ pipelineId: "", name: "", position: 4 });

  // Tenant settings state
  const [settingsForm, setSettingsForm] = useState<TenantSettings>({
    routing_strategy: "round_robin",
    sla_response_minutes: 15,
    ai_enabled: true,
    ai_default_tone: "concise",
    ai_monthly_budget_usd: 100,
    event_retention_days: 395,
    tracking_notice_text: "",
  });

  // Integrations & Form Capture tester
  const [whURL, setWhURL] = useState("");
  const [whSecret, setWhSecret] = useState<string | null>(null);
  const [keyName, setKeyName] = useState("");
  const [revealedKey, setRevealedKey] = useState<string | null>(null);
  const [captureKey, setCaptureKey] = useState("");
  const [captureLead, setCaptureLead] = useState({
    first_name: "Grace",
    last_name: "Hopper",
    email: "grace@navy.mil",
    company: "Compiler Systems",
    campaign: "Website Contact Form",
  });

  const usersQuery = useQuery({ queryKey: ["users"], queryFn: api.listUsers });
  const teamsQuery = useQuery({ queryKey: ["teams"], queryFn: api.listTeams });
  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });
  const settingsQuery = useQuery({ queryKey: ["tenant-settings"], queryFn: api.getTenantSettings });
  const webhooksQuery = useQuery({ queryKey: ["webhooks"], queryFn: api.listWebhooks, retry: false });
  const keysQuery = useQuery({ queryKey: ["api-keys"], queryFn: api.listAPIKeys, retry: false });
  const auditQuery = useQuery({ queryKey: ["audit"], queryFn: api.listAuditLogs, retry: false });
  const rulesQuery = useQuery({ queryKey: ["routing-rules"], queryFn: api.listRoutingRules, retry: false });

  const [ruleForm, setRuleForm] = useState({
    name: "",
    condition_field: "deal_value_usd",
    condition_op: "gte",
    condition_value: "100000",
    target_strategy: "round_robin",
    sla_minutes: 5,
    priority: 1,
  });

  const createRuleMutation = useMutation({
    mutationFn: api.createRoutingRule,
    onSuccess: () => {
      setRuleForm({
        name: "",
        condition_field: "deal_value_usd",
        condition_op: "gte",
        condition_value: "100000",
        target_strategy: "round_robin",
        sla_minutes: 5,
        priority: 1,
      });
      toast("Enterprise routing rule added", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["routing-rules"] });
    },
    onError: (err: Error) => toast("Failed to create routing rule", { description: err.message, kind: "error" }),
  });

  const deleteRuleMutation = useMutation({
    mutationFn: api.deleteRoutingRule,
    onSuccess: () => {
      toast("Routing rule deleted", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["routing-rules"] });
    },
  });

  useEffect(() => {
    if (settingsQuery.data) {
      setSettingsForm(settingsQuery.data);
    }
  }, [settingsQuery.data]);

  const inviteMutation = useMutation({
    mutationFn: api.inviteUser,
    onSuccess: () => {
      setInviteEmail("");
      setInviteName("");
      toast("User invited", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err: Error) => toast("Invite failed", { description: err.message, kind: "error" }),
  });

  const updateUserMutation = useMutation({
    mutationFn: ({ id, role, is_active }: { id: string; role: "rep" | "manager" | "admin" | "exec"; is_active: boolean }) =>
      api.updateUserAdmin(id, { role, is_active }),
    onSuccess: () => {
      toast("User permissions updated", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["users"] });
    },
    onError: (err: Error) => toast("Update failed", { description: err.message, kind: "error" }),
  });

  const createTeamMutation = useMutation({
    mutationFn: api.createTeam,
    onSuccess: () => {
      setTeamName("");
      toast("Team created", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["teams"] });
    },
    onError: (err: Error) => toast("Team creation failed", { description: err.message, kind: "error" }),
  });

  const addMemberMutation = useMutation({
    mutationFn: ({ teamId, userId }: { teamId: string; userId: string }) => api.addTeamMember(teamId, userId),
    onSuccess: () => {
      toast("Member added to team", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["teams"] });
    },
    onError: (err: Error) => toast("Could not add member", { description: err.message, kind: "error" }),
  });

  const createPipeMutation = useMutation({
    mutationFn: api.createPipeline,
    onSuccess: () => {
      setNewPipeName("");
      toast("Pipeline created", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["pipelines"] });
    },
    onError: (err: Error) => toast("Failed to create pipeline", { description: err.message, kind: "error" }),
  });

  const createStageMutation = useMutation({
    mutationFn: () => {
      const pid = stageForm.pipelineId || pipelinesQuery.data?.items?.[0]?.id;
      if (!pid) {
        throw new Error("Create a pipeline first before adding stages.");
      }
      return api.createStage(pid, {
        name: stageForm.name,
        position: Number(stageForm.position) || 1,
      });
    },
    onSuccess: () => {
      setStageForm((prev) => ({ ...prev, name: "" }));
      toast("Stage added", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["pipelines"] });
    },
    onError: (err: Error) => toast("Failed to add stage", { description: err.message, kind: "error" }),
  });

  const deleteStageMutation = useMutation({
    mutationFn: api.deleteStage,
    onSuccess: () => {
      toast("Stage deleted", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["pipelines"] });
    },
    onError: (err: Error) => toast("Cannot delete stage", { description: err.message, kind: "error" }),
  });

  const saveSettingsMutation = useMutation({
    mutationFn: api.updateTenantSettings,
    onSuccess: () => {
      toast("Workspace settings saved", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["tenant-settings"] });
    },
    onError: (err: Error) => toast("Failed to save settings", { description: err.message, kind: "error" }),
  });

  const createWH = useMutation({
    mutationFn: () => api.createWebhook(whURL, ["lead.created", "lead.stage_changed"]),
    onSuccess: (res) => {
      setWhURL("");
      setWhSecret(res.secret);
      toast("Webhook created", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["webhooks"] });
    },
    onError: (err: Error) => toast("Webhook failed", { description: err.message, kind: "error" }),
  });

  const deleteWH = useMutation({
    mutationFn: api.deleteWebhook,
    onSuccess: () => {
      toast("Webhook deleted", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["webhooks"] });
    },
  });

  const createKey = useMutation({
    mutationFn: () => api.createAPIKey(keyName),
    onSuccess: (res) => {
      setKeyName("");
      setRevealedKey(res.api_key);
      setCaptureKey(res.api_key);
      toast("API key generated", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["api-keys"] });
    },
    onError: (err: Error) => toast("API key failed", { description: err.message, kind: "error" }),
  });

  const revokeKey = useMutation({
    mutationFn: api.revokeAPIKey,
    onSuccess: () => {
      toast("API key revoked", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["api-keys"] });
    },
  });

  const testCaptureMutation = useMutation({
    mutationFn: () => api.captureFormLead(captureKey, captureLead),
    onSuccess: (created) => {
      toast("Public form lead captured!", { description: `${created.first_name} ${created.last_name} routed via Round-Robin.`, kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Capture failed", { description: err.message, kind: "error" }),
  });

  const users = usersQuery.data?.items ?? [];
  const userMap = new Map(users.map((u) => [u.id, u.full_name || u.email]));

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Settings &amp; Governance</h1>
          <p className="mt-0.5 text-sm text-[var(--text-muted)]">
            Manage workspace users, sales teams, pipelines, routing rules, API capture keys, and immutable audit logs.
          </p>
        </div>

        {/* Navigation Tabs */}
        <div className="flex flex-wrap gap-1.5 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-1.5">
          {(
            [
              { id: "users", label: "Users & Teams", icon: Users },
              { id: "pipelines", label: "Pipelines & Stages", icon: GitBranch },
              { id: "workspace", label: "Routing, AI & Privacy", icon: Sliders },
              { id: "integrations", label: "Webhooks, Keys & Capture", icon: Webhook },
              { id: "audit", label: "Audit Log", icon: ScrollText },
            ] as const
          ).map((t) => {
            const Icon = t.icon;
            return (
              <button
                key={t.id}
                type="button"
                onClick={() => setTab(t.id)}
                className={`inline-flex items-center gap-1.5 rounded-xl px-3.5 py-2 text-xs font-semibold transition ${tab === t.id
                  ? "bg-[var(--accent)] text-white shadow-xs"
                  : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
                  }`}
              >
                <Icon className="h-3.5 w-3.5" />
                {t.label}
              </button>
            );
          })}
        </div>

        {/* Tab 1: Users & Teams */}
        {tab === "users" && (
          <div className="grid gap-6 lg:grid-cols-12">
            <section className="lp-card p-5 space-y-4 lg:col-span-7">
              <h2 className="text-sm font-bold">Invite &amp; Manage Workspace Users</h2>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  inviteMutation.mutate({ email: inviteEmail, full_name: inviteName, role: inviteRole });
                }}
                className="grid gap-2 sm:grid-cols-4"
              >
                <input
                  required
                  type="email"
                  placeholder="colleague@company.com"
                  value={inviteEmail}
                  onChange={(e) => setInviteEmail(e.target.value)}
                  className="lp-input px-3 py-2 text-xs sm:col-span-2"
                />
                <input
                  placeholder="Full name"
                  value={inviteName}
                  onChange={(e) => setInviteName(e.target.value)}
                  className="lp-input px-3 py-2 text-xs"
                />
                <div className="flex gap-1.5">
                  <select
                    value={inviteRole}
                    onChange={(e) => setInviteRole(e.target.value as "rep" | "manager" | "admin" | "exec")}
                    className="lp-input px-2 py-2 text-xs"
                  >
                    <option value="rep">Rep</option>
                    <option value="manager">Manager</option>
                    <option value="admin">Admin</option>
                    <option value="exec">Exec</option>
                  </select>
                  <button type="submit" className="lp-btn-primary px-3 py-2 text-xs">
                    Invite
                  </button>
                </div>
              </form>

              <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                {users.map((u) => (
                  <div key={u.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-3 text-xs">
                    <div>
                      <div className="font-bold">{u.full_name || u.email}</div>
                      <div className="text-[var(--text-muted)]">{u.email}</div>
                    </div>
                    <div className="flex items-center gap-2">
                      <select
                        value={u.role}
                        onChange={(e) =>
                          updateUserMutation.mutate({
                            id: u.id,
                            role: e.target.value as "rep" | "manager" | "admin" | "exec",
                            is_active: u.is_active,
                          })
                        }
                        className="lp-input px-2 py-1 text-xs"
                      >
                        <option value="rep">rep</option>
                        <option value="manager">manager</option>
                        <option value="admin">admin</option>
                        <option value="exec">exec</option>
                      </select>
                      <button
                        type="button"
                        onClick={() =>
                          updateUserMutation.mutate({
                            id: u.id,
                            role: u.role as "rep" | "manager" | "admin" | "exec",
                            is_active: !u.is_active,
                          })
                        }
                        className={`rounded-lg px-2.5 py-1 font-semibold ${u.is_active
                          ? "bg-[var(--success-soft)] text-[var(--success)]"
                          : "bg-[var(--danger-soft)] text-[var(--danger)]"
                          }`}
                      >
                        {u.is_active ? "Active" : "Disabled"}
                      </button>
                    </div>
                  </div>
                ))}
              </div>
            </section>

            <section className="lp-card p-5 space-y-4 lg:col-span-5">
              <h2 className="text-sm font-bold">Sales Teams</h2>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!teamName.trim()) return;
                  createTeamMutation.mutate({ name: teamName.trim() });
                }}
                className="flex gap-2"
              >
                <input
                  value={teamName}
                  onChange={(e) => setTeamName(e.target.value)}
                  placeholder="New team name (e.g. Enterprise West)"
                  className="lp-input flex-1 px-3 py-2 text-xs"
                />
                <button type="submit" className="lp-btn-primary px-3.5 py-2 text-xs">
                  Add Team
                </button>
              </form>

              <div className="space-y-3">
                {(teamsQuery.data?.items ?? []).map((team) => (
                  <div key={team.id} className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3.5 text-xs">
                    <div className="flex items-center justify-between font-bold">
                      <span>{team.name}</span>
                      <span className="text-[var(--text-muted)]">{team.member_ids.length} member(s)</span>
                    </div>
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {team.member_ids.map((mid) => (
                        <span key={mid} className="rounded-md bg-[var(--surface-muted)] px-2 py-0.5 text-[11px]">
                          {userMap.get(mid) || mid.slice(0, 8)}
                        </span>
                      ))}
                    </div>
                    <div className="mt-3 flex gap-1.5">
                      <select
                        value={teamMemberPick[team.id] ?? ""}
                        onChange={(e) => setTeamMemberPick((prev) => ({ ...prev, [team.id]: e.target.value }))}
                        className="lp-input flex-1 px-2 py-1 text-xs"
                      >
                        <option value="">Add member...</option>
                        {users.map((u) => (
                          <option key={u.id} value={u.id}>
                            {u.full_name || u.email}
                          </option>
                        ))}
                      </select>
                      <button
                        type="button"
                        disabled={!teamMemberPick[team.id]}
                        onClick={() =>
                          addMemberMutation.mutate({ teamId: team.id, userId: teamMemberPick[team.id] })
                        }
                        className="rounded-lg border border-[var(--border)] px-2.5 py-1 font-semibold hover:bg-[var(--surface-muted)]"
                      >
                        Add
                      </button>
                    </div>
                  </div>
                ))}
                {(teamsQuery.data?.items ?? []).length === 0 && (
                  <p className="py-6 text-center text-xs text-[var(--text-muted)]">No teams created yet.</p>
                )}
              </div>
            </section>
          </div>
        )}

        {/* Tab 2: Pipelines & Stages */}
        {tab === "pipelines" && (
          <div className="grid gap-6 lg:grid-cols-12">
            <section className="lp-card p-5 space-y-4 lg:col-span-5">
              <h2 className="text-sm font-bold">Create Pipeline or Add Stage</h2>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!newPipeName.trim()) return;
                  createPipeMutation.mutate({ name: newPipeName.trim() });
                }}
                className="flex gap-2"
              >
                <input
                  value={newPipeName}
                  onChange={(e) => setNewPipeName(e.target.value)}
                  placeholder="New pipeline name..."
                  className="lp-input flex-1 px-3 py-2 text-xs"
                />
                <button type="submit" className="lp-btn-primary px-3.5 py-2 text-xs">
                  <Plus className="inline h-3.5 w-3.5" /> Pipeline
                </button>
              </form>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!stageForm.name.trim()) return;
                  createStageMutation.mutate();
                }}
                className="space-y-3 border-t border-[var(--border)] pt-4"
              >
                <div className="text-xs font-semibold text-[var(--text-secondary)]">Add Stage to Pipeline</div>
                <select
                  value={stageForm.pipelineId || pipelinesQuery.data?.items?.[0]?.id || ""}
                  onChange={(e) => setStageForm({ ...stageForm, pipelineId: e.target.value })}
                  className="lp-input w-full px-3 py-2 text-xs"
                >
                  {(pipelinesQuery.data?.items ?? []).map((p) => (
                    <option key={p.id} value={p.id}>
                      {p.name}
                    </option>
                  ))}
                </select>
                <div className="grid grid-cols-3 gap-2">
                  <input
                    required
                    placeholder="Stage name"
                    value={stageForm.name}
                    onChange={(e) => setStageForm({ ...stageForm, name: e.target.value })}
                    className="lp-input col-span-2 px-3 py-2 text-xs"
                  />
                  <input
                    type="number"
                    placeholder="Order"
                    value={stageForm.position}
                    onChange={(e) => setStageForm({ ...stageForm, position: Number(e.target.value) })}
                    className="lp-input px-3 py-2 text-xs"
                  />
                </div>
                <button type="submit" className="lp-btn-primary w-full py-2 text-xs">
                  Add Stage
                </button>
              </form>
            </section>

            <section className="space-y-4 lg:col-span-7">
              {(pipelinesQuery.data?.items ?? []).map((p) => (
                <div key={p.id} className="lp-card p-5">
                  <div className="mb-3 flex items-center justify-between">
                    <h3 className="text-sm font-bold">{p.name}</h3>
                    {p.is_default && (
                      <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-[11px] font-semibold text-[var(--accent)]">
                        Default
                      </span>
                    )}
                  </div>
                  <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                    {p.stages.map((s) => (
                      <div key={s.id} className="flex items-center justify-between px-4 py-2.5 text-xs">
                        <div className="flex items-center gap-2">
                          <span className="font-mono text-[var(--text-muted)]">#{s.position}</span>
                          <span className="font-semibold">{s.name}</span>
                          {s.is_won && <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 text-[10px] text-emerald-600">WON</span>}
                          {s.is_lost && <span className="rounded bg-rose-500/15 px-1.5 py-0.5 text-[10px] text-rose-600">LOST</span>}
                        </div>
                        <button
                          type="button"
                          onClick={() => deleteStageMutation.mutate(s.id)}
                          aria-label={`Delete ${s.name}`}
                          className="rounded p-1 text-[var(--text-muted)] hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
                        >
                          <Trash2 className="h-3.5 w-3.5" />
                        </button>
                      </div>
                    ))}
                  </div>
                </div>
              ))}
            </section>
          </div>
        )}

        {/* Tab 3: Workspace Routing, AI & Privacy Settings */}
        {tab === "workspace" && (
          <div className="grid gap-6 lg:grid-cols-12">
            <form
              onSubmit={(e) => {
                e.preventDefault();
                saveSettingsMutation.mutate(settingsForm);
              }}
              className="lp-card space-y-4 p-6 lg:col-span-6"
            >
              <h2 className="text-sm font-bold">Lead Routing, AI Guardrails &amp; Data Retention</h2>
              <div className="grid gap-4 sm:grid-cols-2">
                <div>
                  <label className="mb-1 block text-xs font-semibold">Default Lead Routing</label>
                  <select
                    value={settingsForm.routing_strategy}
                    onChange={(e) => setSettingsForm({ ...settingsForm, routing_strategy: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  >
                    <option value="round_robin">Round-Robin Across Active Reps</option>
                    <option value="manual">Manual Assignment</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">First-Response SLA (Minutes)</label>
                  <input
                    type="number"
                    value={settingsForm.sla_response_minutes}
                    onChange={(e) => setSettingsForm({ ...settingsForm, sla_response_minutes: Number(e.target.value) })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">AI Draft Default Tone</label>
                  <select
                    value={settingsForm.ai_default_tone}
                    onChange={(e) => setSettingsForm({ ...settingsForm, ai_default_tone: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  >
                    <option value="concise">Concise</option>
                    <option value="warm">Warm</option>
                    <option value="executive">Executive</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Event Retention Window (Days)</label>
                  <input
                    type="number"
                    value={settingsForm.event_retention_days}
                    onChange={(e) => setSettingsForm({ ...settingsForm, event_retention_days: Number(e.target.value) })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
              </div>

              <label className="flex items-center gap-2 text-xs font-semibold">
                <input
                  type="checkbox"
                  checked={settingsForm.ai_enabled}
                  onChange={(e) => setSettingsForm({ ...settingsForm, ai_enabled: e.target.checked })}
                />
                Enable AI Lead Scoring, Next-Best-Action &amp; Draft Assistance
              </label>

              <div>
                <label className="mb-1 block text-xs font-semibold">Transparent Tracking Notice Banner</label>
                <textarea
                  rows={2}
                  value={settingsForm.tracking_notice_text}
                  onChange={(e) => setSettingsForm({ ...settingsForm, tracking_notice_text: e.target.value })}
                  className="lp-input w-full p-3 text-xs"
                />
              </div>

              <div className="flex justify-end">
                <button type="submit" disabled={saveSettingsMutation.isPending} className="lp-btn-primary px-5 py-2 text-xs">
                  {saveSettingsMutation.isPending ? "Saving..." : "Save Workspace Settings"}
                </button>
              </div>
            </form>

            {/* Enterprise Routing & SLA Playbook Rules */}
            <section className="lp-card space-y-4 p-6 lg:col-span-6">
              <div>
                <h2 className="text-sm font-bold">Enterprise Routing &amp; SLA Playbook Rules</h2>
                <p className="text-xs text-[var(--text-muted)]">
                  Automatically enforce strict SLA timers and routing strategies for high-value accounts (e.g. NVIDIA / Microsoft / Google).
                </p>
              </div>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!ruleForm.name.trim()) return;
                  createRuleMutation.mutate(ruleForm);
                }}
                className="grid gap-2 sm:grid-cols-2"
              >
                <input
                  required
                  value={ruleForm.name}
                  onChange={(e) => setRuleForm({ ...ruleForm, name: e.target.value })}
                  placeholder="Rule name (e.g. Strategic >= $100k)"
                  className="lp-input px-3 py-2 text-xs sm:col-span-2"
                />
                <select
                  value={ruleForm.condition_field}
                  onChange={(e) => setRuleForm({ ...ruleForm, condition_field: e.target.value })}
                  className="lp-input px-2.5 py-2 text-xs"
                >
                  <option value="deal_value_usd">Deal Value ($ USD) &gt;=</option>
                  <option value="company">Company Contains</option>
                  <option value="priority">Priority Equals</option>
                  <option value="territory">Territory Equals</option>
                  <option value="source">Source Equals</option>
                </select>
                <input
                  required
                  value={ruleForm.condition_value}
                  onChange={(e) => setRuleForm({ ...ruleForm, condition_value: e.target.value })}
                  placeholder="Value (100000 or NVIDIA)"
                  className="lp-input px-3 py-2 text-xs"
                />
                <input
                  type="number"
                  value={ruleForm.sla_minutes}
                  onChange={(e) => setRuleForm({ ...ruleForm, sla_minutes: Number(e.target.value) })}
                  placeholder="SLA mins"
                  className="lp-input px-3 py-2 text-xs"
                />
                <button type="submit" disabled={createRuleMutation.isPending} className="lp-btn-primary px-3 py-2 text-xs">
                  Add Routing Rule
                </button>
              </form>

              <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                {(rulesQuery.data?.items ?? []).map((r) => (
                  <div key={r.id} className="flex items-center justify-between px-3.5 py-2.5 text-xs">
                    <div>
                      <div className="font-bold">{r.name}</div>
                      <div className="font-mono text-[11px] text-[var(--text-muted)]">
                        {r.condition_field} {r.condition_op} {r.condition_value} → {r.sla_minutes}m SLA ({r.target_strategy})
                      </div>
                    </div>
                    <button
                      type="button"
                      onClick={() => deleteRuleMutation.mutate(r.id)}
                      className="rounded p-1 text-[var(--text-muted)] hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
                    >
                      <Trash2 className="h-3.5 w-3.5" />
                    </button>
                  </div>
                ))}
                {(rulesQuery.data?.items ?? []).length === 0 && (
                  <p className="py-6 text-center text-xs text-[var(--text-muted)]">No custom enterprise routing rules yet.</p>
                )}
              </div>
            </section>
          </div>
        )}

        {/* Tab 4: Integrations & Public Form Capture */}
        {tab === "integrations" && (
          <div className="space-y-6">
            <div className="grid gap-6 lg:grid-cols-2">
              <section className="lp-card p-5 space-y-3">
                <h2 className="text-sm font-bold">Outbound Webhooks</h2>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!whURL.trim()) return;
                    createWH.mutate();
                  }}
                  className="flex gap-2"
                >
                  <input
                    required
                    type="url"
                    value={whURL}
                    onChange={(e) => setWhURL(e.target.value)}
                    placeholder="https://example.com/webhooks/leadpulse"
                    className="lp-input flex-1 px-3 py-2 text-xs"
                  />
                  <button type="submit" className="lp-btn-primary px-4 py-2 text-xs">
                    Add Webhook
                  </button>
                </form>
                {whSecret && (
                  <div className="rounded-xl bg-amber-50 p-3 font-mono text-xs text-amber-950 dark:bg-amber-950/40 dark:text-amber-200">
                    Signing secret (shown once): {whSecret}
                  </div>
                )}
                <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                  {(webhooksQuery.data?.items ?? []).map((w) => (
                    <div key={w.id} className="flex items-center justify-between px-3.5 py-2.5 text-xs">
                      <div className="min-w-0">
                        <div className="truncate font-semibold">{w.url}</div>
                        <div className="text-[11px] text-[var(--text-muted)]">{(w.events ?? []).join(", ")}</div>
                      </div>
                      <button
                        type="button"
                        onClick={() => deleteWH.mutate(w.id)}
                        className="rounded p-1 text-[var(--text-muted)] hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
                      >
                        <Trash2 className="h-3.5 w-3.5" />
                      </button>
                    </div>
                  ))}
                  {(webhooksQuery.data?.items ?? []).length === 0 && (
                    <p className="py-6 text-center text-xs text-[var(--text-muted)]">No webhooks configured.</p>
                  )}
                </div>
              </section>

              <section className="lp-card p-5 space-y-3">
                <h2 className="text-sm font-bold">API Keys (Web Form Capture)</h2>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!keyName.trim()) return;
                    createKey.mutate();
                  }}
                  className="flex gap-2"
                >
                  <input
                    required
                    value={keyName}
                    onChange={(e) => setKeyName(e.target.value)}
                    placeholder="Key label (e.g. Website Demo Form)"
                    className="lp-input flex-1 px-3 py-2 text-xs"
                  />
                  <button type="submit" className="lp-btn-primary px-4 py-2 text-xs">
                    Generate Key
                  </button>
                </form>
                {revealedKey && (
                  <div className="flex items-center justify-between gap-2 rounded-xl bg-amber-50 p-3 font-mono text-xs text-amber-950 dark:bg-amber-950/40 dark:text-amber-200">
                    <span className="truncate">{revealedKey}</span>
                    <button
                      type="button"
                      onClick={() => {
                        void navigator.clipboard.writeText(revealedKey);
                        toast("API key copied", { kind: "info" });
                      }}
                      className="shrink-0 rounded bg-amber-600 px-2 py-1 text-[10px] font-bold text-white"
                    >
                      <Copy className="inline h-3 w-3" /> Copy
                    </button>
                  </div>
                )}
                <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
                  {(keysQuery.data?.items ?? []).map((k) => (
                    <div key={k.id} className="flex items-center justify-between px-3.5 py-2.5 text-xs">
                      <div>
                        <span className="font-semibold">{k.name}</span>
                        <span className="ml-2 font-mono text-[var(--text-muted)]">{k.key_prefix}...</span>
                      </div>
                      <button
                        type="button"
                        onClick={() => revokeKey.mutate(k.id)}
                        className="rounded-lg bg-[var(--danger-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--danger)]"
                      >
                        Revoke
                      </button>
                    </div>
                  ))}
                  {(keysQuery.data?.items ?? []).length === 0 && (
                    <p className="py-6 text-center text-xs text-[var(--text-muted)]">No API keys created yet.</p>
                  )}
                </div>
              </section>
            </div>

            {/* Public Form Capture Endpoint Tester */}
            <section className="lp-card p-5 space-y-4">
              <div>
                <h2 className="text-sm font-bold">Public Form Capture Endpoint Tester</h2>
                <p className="text-xs text-[var(--text-muted)]">
                  POST unauthenticated marketing leads directly to <code className="font-mono">/v1/capture/forms/&lt;api_key&gt;</code> with automatic Round-Robin assignment.
                </p>
              </div>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  testCaptureMutation.mutate();
                }}
                className="grid gap-3 sm:grid-cols-3"
              >
                <input
                  required
                  value={captureKey}
                  onChange={(e) => setCaptureKey(e.target.value)}
                  placeholder="Paste full API key (lp_...)"
                  className="lp-input px-3 py-2 font-mono text-xs sm:col-span-3"
                />
                <input
                  required
                  value={captureLead.first_name}
                  onChange={(e) => setCaptureLead({ ...captureLead, first_name: e.target.value })}
                  placeholder="First name"
                  className="lp-input px-3 py-2 text-xs"
                />
                <input
                  value={captureLead.last_name}
                  onChange={(e) => setCaptureLead({ ...captureLead, last_name: e.target.value })}
                  placeholder="Last name"
                  className="lp-input px-3 py-2 text-xs"
                />
                <input
                  type="email"
                  value={captureLead.email}
                  onChange={(e) => setCaptureLead({ ...captureLead, email: e.target.value })}
                  placeholder="Email"
                  className="lp-input px-3 py-2 text-xs"
                />
                <input
                  value={captureLead.company}
                  onChange={(e) => setCaptureLead({ ...captureLead, company: e.target.value })}
                  placeholder="Company"
                  className="lp-input px-3 py-2 text-xs"
                />
                <input
                  value={captureLead.campaign}
                  onChange={(e) => setCaptureLead({ ...captureLead, campaign: e.target.value })}
                  placeholder="Campaign"
                  className="lp-input px-3 py-2 text-xs"
                />
                <button
                  type="submit"
                  disabled={testCaptureMutation.isPending}
                  className="lp-btn-primary inline-flex items-center justify-center gap-1.5 px-4 py-2 text-xs"
                >
                  <Send className="h-3.5 w-3.5" />
                  {testCaptureMutation.isPending ? "Sending..." : "Submit Test Lead"}
                </button>
              </form>
            </section>
          </div>
        )}

        {/* Tab 5: Audit Log */}
        {tab === "audit" && (
          <section className="lp-card p-5">
            <h2 className="mb-3 text-sm font-bold">Immutable Tenant Audit Log</h2>
            <div className="divide-y divide-[var(--border)] rounded-xl border border-[var(--border)]">
              {(auditQuery.data?.items ?? []).map((a) => (
                <div key={a.id} className="flex flex-wrap items-center justify-between gap-2 px-4 py-2.5 text-xs">
                  <div>
                    <span className="font-mono font-bold text-[var(--accent)]">{a.action}</span>
                    <span className="ml-2 text-[var(--text-muted)]">on {a.entity_type}</span>
                  </div>
                  <span className="font-mono text-[var(--text-muted)]">{new Date(a.at).toLocaleString()}</span>
                </div>
              ))}
              {(auditQuery.data?.items ?? []).length === 0 && (
                <p className="py-10 text-center text-xs text-[var(--text-muted)]">No audit events recorded yet.</p>
              )}
            </div>
          </section>
        )}
      </div>
    </AppShell>
  );
}
