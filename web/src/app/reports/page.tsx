"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Clock, ShieldAlert, TrendingUp, Users, AlertTriangle, BarChart3 } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { Sparkline } from "@/components/ui/Sparkline";
import { useToast } from "@/components/ui/Toast";

export default function ReportsPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [selectedRep, setSelectedRep] = useState("");

  const funnelQuery = useQuery({ queryKey: ["funnel"], queryFn: api.getFunnel });
  const speedQuery = useQuery({ queryKey: ["speed-to-lead"], queryFn: api.getSpeedToLead });
  const stuckQuery = useQuery({ queryKey: ["stuck-leads"], queryFn: api.getStuckLeads });
  const repSummaryQuery = useQuery({ queryKey: ["rep-summary"], queryFn: api.getRepSummary, retry: false });
  const usersQuery = useQuery({ queryKey: ["users"], queryFn: api.listUsers });
  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });

  const repId = selectedRep || repSummaryQuery.data?.items?.[0]?.user_id || usersQuery.data?.items?.[0]?.id || "";
  const repActivityQuery = useQuery({
    queryKey: ["rep-activity", repId],
    queryFn: () => api.getRepActivity(repId),
    enabled: !!repId,
  });

  const reassignMutation = useMutation({
    mutationFn: ({ leadId, ownerId }: { leadId: string; ownerId: string }) =>
      api.assignLead(leadId, "manual", ownerId),
    onSuccess: () => {
      toast("Stuck lead reassigned", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["stuck-leads"] });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Reassign failed", { description: err.message, kind: "error" }),
  });

  const stageMap = useMemo(() => {
    const m = new Map<string, string>();
    (pipelinesQuery.data?.items ?? []).forEach((p) => p.stages.forEach((s) => m.set(s.id, s.name)));
    return m;
  }, [pipelinesQuery.data]);

  const userMap = useMemo(() => {
    const m = new Map<string, string>();
    (usersQuery.data?.items ?? []).forEach((u) => m.set(u.id, u.full_name || u.email));
    return m;
  }, [usersQuery.data]);

  const stages = funnelQuery.data?.stages ?? [];
  const totalLeads = stages.reduce((acc, s) => acc + s.lead_count, 0);
  const maxStageCount = Math.max(1, ...stages.map((s) => s.lead_count));
  const repDays = repActivityQuery.data?.items ?? [];
  const sparkActive = [...repDays].reverse().map((d) => Math.round(d.active_ms / 60_000));
  const sparkTouches = [...repDays].reverse().map((d) => d.leads_touched);

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Reports &amp; Coaching</h1>
          <p className="mt-0.5 text-sm text-[var(--text-muted)]">
            Funnel conversion, speed-to-lead SLA compliance, stuck-lead triage, and audited team telemetry.
          </p>
        </div>

        {/* Speed-to-Lead KPI Row */}
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Median First Response</span>
              <Clock className="h-4 w-4 text-[var(--accent)]" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">
              {speedQuery.data ? `${speedQuery.data.median_response_min}m` : "—"}
            </div>
          </div>
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Average Response</span>
              <TrendingUp className="h-4 w-4 text-emerald-500" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">
              {speedQuery.data ? `${speedQuery.data.avg_response_min}m` : "—"}
            </div>
          </div>
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>SLA Compliance</span>
              <BarChart3 className="h-4 w-4 text-indigo-500" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">
              {speedQuery.data ? `${speedQuery.data.sla_compliance_pct}%` : "—"}
            </div>
          </div>
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Responded / Total</span>
              <Users className="h-4 w-4 text-amber-500" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">
              {speedQuery.data ? `${speedQuery.data.responded_count} / ${speedQuery.data.sample_size}` : "—"}
            </div>
          </div>
        </div>

        <div className="grid gap-6 lg:grid-cols-12">
          {/* Funnel Conversion */}
          <section className="lp-card p-5 lg:col-span-6">
            <div className="mb-4 flex items-center justify-between">
              <h2 className="text-sm font-bold">Pipeline Funnel Breakdown</h2>
              <span className="text-xs font-semibold text-[var(--text-muted)]">{totalLeads} total leads</span>
            </div>
            <div className="space-y-3.5">
              {stages.map((s) => {
                const pct = totalLeads > 0 ? Math.round((s.lead_count / totalLeads) * 100) : 0;
                const barWidth = Math.max(4, Math.round((s.lead_count / maxStageCount) * 100));
                return (
                  <div key={s.stage_id}>
                    <div className="mb-1.5 flex items-center justify-between text-xs">
                      <span className="font-semibold">{s.stage_name}</span>
                      <span className="font-mono text-[var(--text-muted)]">
                        {s.lead_count} ({pct}%)
                      </span>
                    </div>
                    <div className="h-3 overflow-hidden rounded-full bg-[var(--surface-muted)]">
                      <div
                        className={`h-full rounded-full transition-all ${
                          s.is_won ? "bg-emerald-500" : s.is_lost ? "bg-rose-500" : "bg-[var(--accent)]"
                        }`}
                        style={{ width: `${barWidth}%` }}
                      />
                    </div>
                  </div>
                );
              })}
            </div>
          </section>

          {/* Stuck Leads Triage */}
          <section className="lp-card p-5 lg:col-span-6">
            <div className="mb-4 flex items-center justify-between">
              <h2 className="flex items-center gap-2 text-sm font-bold">
                <AlertTriangle className="h-4 w-4 text-[var(--warning)]" />
                Stuck Leads Awaiting First Response
              </h2>
              <span className="rounded-full bg-[var(--warning-soft)] px-2 py-0.5 text-[11px] font-bold text-[var(--warning)]">
                {(stuckQuery.data?.items ?? []).length}
              </span>
            </div>
            <div className="max-h-72 space-y-2 overflow-y-auto pr-1">
              {(stuckQuery.data?.items ?? []).map((lead) => {
                const ageHours = Math.max(1, Math.round((Date.now() - new Date(lead.created_at).getTime()) / 3_600_000));
                return (
                  <div
                    key={lead.id}
                    className="flex flex-wrap items-center justify-between gap-2 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3 text-xs"
                  >
                    <div className="min-w-0">
                      <Link href={`/leads/${lead.id}`} className="font-bold hover:text-[var(--accent)]">
                        {lead.first_name} {lead.last_name}
                      </Link>
                      <div className="mt-0.5 text-[11px] text-[var(--text-muted)]">
                        {stageMap.get(lead.stage_id) || "New"} · Waiting {ageHours}h · Owner:{" "}
                        {(lead.owner_id && userMap.get(lead.owner_id)) || "Unassigned"}
                      </div>
                    </div>
                    <select
                      value={lead.owner_id ?? ""}
                      onChange={(e) => {
                        if (e.target.value) reassignMutation.mutate({ leadId: lead.id, ownerId: e.target.value });
                      }}
                      className="lp-input px-2 py-1 text-[11px]"
                    >
                      <option value="">Reassign...</option>
                      {(usersQuery.data?.items ?? []).map((u) => (
                        <option key={u.id} value={u.id}>
                          {u.full_name || u.email}
                        </option>
                      ))}
                    </select>
                  </div>
                );
              })}
              {(stuckQuery.data?.items ?? []).length === 0 && (
                <div className="py-10 text-center text-xs text-[var(--text-muted)]">
                  No leads currently stuck awaiting first response.
                </div>
              )}
            </div>
          </section>
        </div>

        {/* Rep Performance Summary (Manager/Admin audited) */}
        <section className="lp-card p-5 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-bold">Team 7-Day Activity Summary</h2>
              <p className="mt-0.5 flex items-center gap-1 text-xs text-[var(--text-muted)]">
                <ShieldAlert className="h-3.5 w-3.5 text-amber-500" />
                Every manager view is logged to the immutable tenant audit log.
              </p>
            </div>
            <div className="flex items-center gap-2">
              <select
                value={repId}
                onChange={(e) => setSelectedRep(e.target.value)}
                className="lp-input px-3 py-1.5 text-xs font-semibold"
              >
                {(usersQuery.data?.items ?? []).map((u) => (
                  <option key={u.id} value={u.id}>
                    Inspect: {u.full_name || u.email} ({u.role})
                  </option>
                ))}
              </select>
            </div>
          </div>

          {repSummaryQuery.data?.items && repSummaryQuery.data.items.length > 0 && (
            <div className="overflow-x-auto rounded-xl border border-[var(--border)]">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-[var(--border)] bg-[var(--surface-muted)]/60 text-[10px] uppercase tracking-wider text-[var(--text-muted)]">
                  <tr>
                    <th className="px-4 py-2.5">Rep</th>
                    <th className="px-4 py-2.5">Role</th>
                    <th className="px-4 py-2.5">Active Mins</th>
                    <th className="px-4 py-2.5">Leads Touched</th>
                    <th className="px-4 py-2.5">Calls</th>
                    <th className="px-4 py-2.5">Emails</th>
                    <th className="px-4 py-2.5">Tasks Done</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {repSummaryQuery.data.items.map((r) => (
                    <tr
                      key={r.user_id}
                      onClick={() => setSelectedRep(r.user_id)}
                      className={`cursor-pointer transition hover:bg-[var(--surface-muted)]/40 ${
                        repId === r.user_id ? "bg-[var(--accent-soft)]/50" : ""
                      }`}
                    >
                      <td className="px-4 py-2.5 font-bold">{r.full_name || r.email}</td>
                      <td className="px-4 py-2.5 uppercase text-[var(--text-muted)]">{r.role}</td>
                      <td className="px-4 py-2.5 font-mono">{Math.round(r.active_ms / 60_000)}m</td>
                      <td className="px-4 py-2.5 font-mono">{r.leads_touched}</td>
                      <td className="px-4 py-2.5 font-mono">{r.calls}</td>
                      <td className="px-4 py-2.5 font-mono">{r.emails}</td>
                      <td className="px-4 py-2.5 font-mono">{r.tasks_done}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}

          {/* Audited Rep Trend Sparklines */}
          {repId && (
            <div className="grid gap-4 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-4 sm:grid-cols-2">
              <div className="flex items-center justify-between">
                <div>
                  <div className="text-xs font-semibold text-[var(--text-muted)]">Active Minutes Trend</div>
                  <div className="mt-1 text-lg font-bold tabular-nums">
                    {repDays.reduce((a, d) => a + Math.round(d.active_ms / 60_000), 0)} mins total
                  </div>
                </div>
                <Sparkline values={sparkActive} width={120} height={34} />
              </div>
              <div className="flex items-center justify-between">
                <div>
                  <div className="text-xs font-semibold text-[var(--text-muted)]">Leads Touched Trend</div>
                  <div className="mt-1 text-lg font-bold tabular-nums">
                    {repDays.reduce((a, d) => a + d.leads_touched, 0)} touches total
                  </div>
                </div>
                <Sparkline values={sparkTouches} width={120} height={34} color="#16a34a" />
              </div>
            </div>
          )}
        </section>
      </div>
    </AppShell>
  );
}
