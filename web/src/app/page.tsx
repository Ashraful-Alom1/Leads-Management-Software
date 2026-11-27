"use client";

import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  CheckCircle2,
  Clock,
  Phone,
  Plus,
  Sparkles,
  Users,
  AlertTriangle,
  ArrowUpRight,
  MessageSquare,
  Kanban,
} from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api, Lead } from "@/lib/api";
import { trackEvent } from "@/lib/tracking";
import { ScoreGauge } from "@/components/ui/ScoreGauge";
import { Skeleton } from "@/components/ui/Skeleton";
import { useToast } from "@/components/ui/Toast";

function formatSLA(due?: string | null) {
  if (!due) return { label: "Responded", urgent: false };
  const diffMin = Math.round((new Date(due).getTime() - Date.now()) / 60_000);
  if (diffMin < 0) return { label: `Overdue ${Math.abs(diffMin)}m`, urgent: true };
  if (diffMin < 60) return { label: `${diffMin}m left`, urgent: diffMin <= 5 };
  return { label: `${Math.round(diffMin / 60)}h left`, urgent: false };
}

export default function MyDayPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [taskTitle, setTaskTitle] = useState("");
  const [noteLead, setNoteLead] = useState<Lead | null>(null);
  const [noteBody, setNoteBody] = useState("");

  const sessionQuery = useQuery({ queryKey: ["session"], queryFn: api.createSession });
  const leadsQuery = useQuery({ queryKey: ["leads", "my-day"], queryFn: () => api.listLeads() });
  const tasksQuery = useQuery({ queryKey: ["tasks", "open"], queryFn: () => api.listTasks(true) });
  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });
  const speedQuery = useQuery({ queryKey: ["speed-to-lead"], queryFn: api.getSpeedToLead });
  const funnelQuery = useQuery({ queryKey: ["funnel"], queryFn: api.getFunnel });

  const completeTask = useMutation({
    mutationFn: api.completeTask,
    onSuccess: () => {
      trackEvent("lead.field_edit", { action: "task.completed" });
      toast("Task completed", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["tasks"] });
    },
    onError: (err: Error) => toast("Could not complete task", { description: err.message, kind: "error" }),
  });

  const createTask = useMutation({
    mutationFn: api.createTask,
    onSuccess: () => {
      setTaskTitle("");
      toast("Task added to My Day", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["tasks"] });
    },
    onError: (err: Error) => toast("Failed to create task", { description: err.message, kind: "error" }),
  });

  const quickLog = useMutation({
    mutationFn: api.createActivity,
    onSuccess: (_data, vars) => {
      trackEvent(vars.type === "call" ? "call.end" : vars.type === "email" ? "email.sent" : "lead.field_edit", {
        type: vars.type,
        lead_id: vars.lead_id,
      });
      toast(`${vars.type === "call" ? "Call" : "Note"} logged`, { kind: "success" });
      setNoteLead(null);
      setNoteBody("");
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Failed to log activity", { description: err.message, kind: "error" }),
  });

  const leads = leadsQuery.data?.items ?? [];
  const tasks = tasksQuery.data?.items ?? [];
  const stageMap = new Map<string, string>();
  pipelinesQuery.data?.items.forEach((p) => p.stages.forEach((s) => stageMap.set(s.id, s.name)));

  const sortedLeads = [...leads].sort((a, b) => (b.score ?? 0) - (a.score ?? 0));
  const totalPipelineUSD = leads.reduce((acc, l) => acc + (l.deal_value_usd ?? 0), 0);
  const slaBreachCount = leads.filter(
    (l) => !l.first_response_at && l.sla_due_at && new Date(l.sla_due_at).getTime() < Date.now()
  ).length;

  const user = sessionQuery.data?.user;
  const maxFunnel = Math.max(1, ...(funnelQuery.data?.stages ?? []).map((s) => s.lead_count));

  return (
    <AppShell>
      <div className="space-y-6">
        {/* Top Hero Header */}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">
              Good day{user?.full_name ? `, ${user.full_name.split(" ")[0]}` : ""}
            </h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              AI-ranked leads, SLA deadlines, and today&apos;s follow-ups in one calm view.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <Link
              href="/inbox"
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-3.5 py-2 text-xs font-semibold transition hover:bg-[var(--surface-muted)]"
            >
              <MessageSquare className="h-3.5 w-3.5 text-[var(--accent)]" />
              Open Inbox
            </Link>
            <Link
              href="/pipeline"
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-3.5 py-2 text-xs font-semibold transition hover:bg-[var(--surface-muted)]"
            >
              <Kanban className="h-3.5 w-3.5 text-[var(--accent)]" />
              Kanban Board
            </Link>
            <Link
              href="/leads"
              className="lp-btn-primary inline-flex items-center gap-1.5 px-3.5 py-2 text-xs"
            >
              <Plus className="h-3.5 w-3.5" />
              Manage Leads
            </Link>
          </div>
        </div>

        {/* 4-Card KPI Strip */}
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div className="lp-card p-5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">Open Pipeline</span>
              <span className="rounded-lg bg-[var(--accent-soft)] p-2 text-[var(--accent)]">
                <Users className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-3 text-3xl font-bold tabular-nums">
              ${totalPipelineUSD >= 1000 ? `${(totalPipelineUSD / 1000).toFixed(0)}k` : totalPipelineUSD}
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {leads.length} active · {sortedLeads.filter((l) => (l.score ?? 0) >= 70).length} high-intent (70+)
            </div>
          </div>

          <div className="lp-card p-5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">Open Tasks</span>
              <span className="rounded-lg bg-[var(--success-soft)] p-2 text-[var(--success)]">
                <CheckCircle2 className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-3 text-3xl font-bold tabular-nums">{tasks.length}</div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              <Link href="/tasks" className="text-[var(--accent)] hover:underline">
                View schedule →
              </Link>
            </div>
          </div>

          <div className="lp-card p-5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">SLA Attention</span>
              <span className="rounded-lg bg-[var(--danger-soft)] p-2 text-[var(--danger)]">
                <AlertTriangle className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-3 text-3xl font-bold tabular-nums">{slaBreachCount}</div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">Awaiting first response past due</div>
          </div>

          <div className="lp-card p-5">
            <div className="flex items-center justify-between">
              <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                Median Speed-to-Lead
              </span>
              <span className="rounded-lg bg-[var(--warning-soft)] p-2 text-[var(--warning)]">
                <Clock className="h-4 w-4" />
              </span>
            </div>
            <div className="mt-3 text-3xl font-bold tabular-nums">
              {speedQuery.data ? `${Math.round(speedQuery.data.median_response_min)}m` : "—"}
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {speedQuery.data ? `${Math.round(speedQuery.data.sla_compliance_pct)}% within SLA` : "Loading telemetry..."}
            </div>
          </div>
        </div>

        {/* Main Workspace Split */}
        <div className="grid gap-6 lg:grid-cols-12">
          {/* Priority Queue */}
          <section className="lp-card overflow-hidden lg:col-span-8">
            <div className="flex items-center justify-between border-b border-[var(--border)] px-5 py-4">
              <div className="flex items-center gap-2">
                <Sparkles className="h-4 w-4 text-[var(--accent)]" />
                <h2 className="text-sm font-bold">Priority Lead Queue</h2>
                <span className="rounded-full bg-[var(--surface-muted)] px-2 py-0.5 text-[11px] font-semibold text-[var(--text-muted)]">
                  {sortedLeads.length}
                </span>
              </div>
              <Link href="/leads" className="text-xs font-semibold text-[var(--accent)] hover:underline">
                View all leads →
              </Link>
            </div>

            {leadsQuery.isLoading ? (
              <div className="space-y-3 p-5">
                <Skeleton className="h-16" />
                <Skeleton className="h-16" />
                <Skeleton className="h-16" />
              </div>
            ) : (
              <div className="divide-y divide-[var(--border)]">
                {sortedLeads.slice(0, 8).map((lead) => {
                  const sla = formatSLA(lead.first_response_at ? null : lead.sla_due_at);
                  const stageName = stageMap.get(lead.stage_id) || "Stage";
                  return (
                    <div
                      key={lead.id}
                      className="flex flex-wrap items-center justify-between gap-4 px-5 py-3.5 transition hover:bg-[var(--surface-muted)]/40"
                    >
                      <div className="flex min-w-0 items-center gap-3.5">
                        <ScoreGauge score={lead.score} size={48} strokeWidth={4.5} />
                        <div className="min-w-0">
                          <div className="flex flex-wrap items-center gap-2">
                            <Link
                              href={`/leads/${lead.id}`}
                              className="truncate text-sm font-bold hover:text-[var(--accent)]"
                            >
                              {lead.first_name} {lead.last_name}
                            </Link>
                            <span className="rounded-md bg-[var(--surface-muted)] px-2 py-0.5 text-[11px] font-medium text-[var(--text-secondary)]">
                              {stageName}
                            </span>
                            {lead.deal_value_usd > 0 && (
                              <span className="rounded-md bg-emerald-500/15 px-2 py-0.5 font-mono text-[11px] font-bold text-emerald-700 dark:text-emerald-300">
                                ${(lead.deal_value_usd / 1000).toFixed(0)}k
                              </span>
                            )}
                            {lead.priority === "critical" && (
                              <span className="rounded-md bg-rose-500/15 px-2 py-0.5 text-[10px] font-bold uppercase text-rose-700 dark:text-rose-300">
                                CRITICAL
                              </span>
                            )}
                            {!lead.first_response_at && lead.sla_due_at && (
                              <span
                                className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-semibold ${sla.urgent
                                  ? "bg-[var(--danger-soft)] text-[var(--danger)]"
                                  : "bg-[var(--warning-soft)] text-[var(--warning)]"
                                  }`}
                              >
                                <Clock className="h-3 w-3" />
                                {sla.label}
                              </span>
                            )}
                          </div>
                          <div className="mt-0.5 truncate text-xs text-[var(--text-muted)]">
                            {lead.company || "Independent"} · {lead.email || lead.phone || "No contact info"} · Source:{" "}
                            <span className="font-medium text-[var(--text-secondary)]">{lead.source || "manual"}</span>
                          </div>
                        </div>
                      </div>

                      <div className="flex items-center gap-1.5">
                        <button
                          type="button"
                          onClick={() =>
                            quickLog.mutate({
                              lead_id: lead.id,
                              type: "call",
                              subject: "Priority queue call",
                              body: "Logged outbound call from My Day queue.",
                              outcome: "connected",
                            })
                          }
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2.5 py-1.5 text-xs font-semibold transition hover:bg-[var(--surface-muted)]"
                        >
                          <Phone className="h-3 w-3 text-[var(--success)]" />
                          Call
                        </button>
                        <button
                          type="button"
                          onClick={() => setNoteLead(lead)}
                          className="inline-flex items-center gap-1 rounded-lg border border-[var(--border)] bg-[var(--surface)] px-2.5 py-1.5 text-xs font-semibold transition hover:bg-[var(--surface-muted)]"
                        >
                          Note
                        </button>
                        <Link
                          href={`/leads/${lead.id}`}
                          className="inline-flex items-center gap-1 rounded-lg bg-[var(--accent-soft)] px-2.5 py-1.5 text-xs font-semibold text-[var(--accent)] transition hover:brightness-95"
                        >
                          Open
                          <ArrowUpRight className="h-3 w-3" />
                        </Link>
                      </div>
                    </div>
                  );
                })}
                {sortedLeads.length === 0 && (
                  <div className="px-6 py-14 text-center">
                    <div className="text-sm font-semibold">No leads in your queue yet</div>
                    <p className="mt-1 text-xs text-[var(--text-muted)]">
                      Create or import leads to see AI scoring, SLA timers, and follow-ups.
                    </p>
                    <Link href="/leads" className="lp-btn-primary mt-4 inline-flex items-center gap-1.5 px-4 py-2 text-xs">
                      <Plus className="h-3.5 w-3.5" /> Add First Lead
                    </Link>
                  </div>
                )}
              </div>
            )}
          </section>

          {/* Right Column: Tasks + Funnel Snapshot */}
          <div className="space-y-6 lg:col-span-4">
            <section className="lp-card p-5">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-bold">Today&apos;s Tasks</h2>
                <Link href="/tasks" className="text-xs font-semibold text-[var(--accent)] hover:underline">
                  Calendar →
                </Link>
              </div>
              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!taskTitle.trim()) return;
                  createTask.mutate({ title: taskTitle.trim(), due_at: new Date().toISOString() });
                }}
                className="mt-3 flex gap-2"
              >
                <input
                  value={taskTitle}
                  onChange={(e) => setTaskTitle(e.target.value)}
                  placeholder="Quick follow-up task..."
                  className="lp-input w-full px-3 py-2 text-xs"
                />
                <button type="submit" className="lp-btn-primary px-3 py-2 text-xs">
                  Add
                </button>
              </form>
              <div className="mt-3 space-y-2">
                {tasks.slice(0, 6).map((t) => (
                  <div
                    key={t.id}
                    className="flex items-center justify-between gap-2 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] px-3 py-2.5 text-xs"
                  >
                    <div className="min-w-0">
                      <div className="truncate font-semibold">{t.title}</div>
                      {t.due_at && (
                        <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">
                          Due {new Date(t.due_at).toLocaleDateString()}
                        </div>
                      )}
                    </div>
                    <button
                      type="button"
                      onClick={() => completeTask.mutate(t.id)}
                      className="shrink-0 rounded-lg bg-[var(--success-soft)] px-2.5 py-1 text-[11px] font-semibold text-[var(--success)] transition hover:brightness-95"
                    >
                      Done
                    </button>
                  </div>
                ))}
                {tasks.length === 0 && (
                  <p className="py-6 text-center text-xs text-[var(--text-muted)]">All open tasks complete.</p>
                )}
              </div>
            </section>

            <section className="lp-card p-5">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-bold">Pipeline Distribution</h2>
                <Link href="/reports" className="text-xs font-semibold text-[var(--accent)] hover:underline">
                  Full report →
                </Link>
              </div>
              <div className="mt-4 space-y-3">
                {(funnelQuery.data?.stages ?? []).slice(0, 6).map((s) => (
                  <div key={s.stage_id}>
                    <div className="mb-1 flex justify-between text-xs">
                      <span className="font-medium">{s.stage_name}</span>
                      <span className="font-mono font-semibold text-[var(--text-muted)]">{s.lead_count}</span>
                    </div>
                    <div className="h-2 overflow-hidden rounded-full bg-[var(--surface-muted)]">
                      <div
                        className={`h-full rounded-full ${s.is_won ? "bg-emerald-500" : s.is_lost ? "bg-rose-500" : "bg-[var(--accent)]"
                          }`}
                        style={{ width: `${Math.max(4, Math.round((s.lead_count / maxFunnel) * 100))}%` }}
                      />
                    </div>
                  </div>
                ))}
              </div>
            </section>
          </div>
        </div>
      </div>

      {/* Quick Note Modal */}
      {noteLead && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => setNoteLead(null)}
        >
          <div
            className="w-full max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <h3 className="text-base font-bold">
              Add Note — {noteLead.first_name} {noteLead.last_name}
            </h3>
            <p className="mt-0.5 text-xs text-[var(--text-muted)]">{noteLead.company || noteLead.email}</p>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!noteBody.trim()) return;
                quickLog.mutate({
                  lead_id: noteLead.id,
                  type: "note",
                  subject: "Quick note",
                  body: noteBody.trim(),
                });
              }}
              className="mt-4 space-y-3"
            >
              <textarea
                rows={4}
                required
                value={noteBody}
                onChange={(e) => setNoteBody(e.target.value)}
                placeholder="Write context, qualification notes, or next step..."
                className="lp-input w-full p-3 text-sm"
              />
              <div className="flex justify-end gap-2">
                <button
                  type="button"
                  onClick={() => setNoteLead(null)}
                  className="rounded-xl border border-[var(--border)] px-3.5 py-2 text-xs font-semibold"
                >
                  Cancel
                </button>
                <button type="submit" disabled={quickLog.isPending} className="lp-btn-primary px-4 py-2 text-xs">
                  {quickLog.isPending ? "Saving..." : "Save Note"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}
    </AppShell>
  );
}
