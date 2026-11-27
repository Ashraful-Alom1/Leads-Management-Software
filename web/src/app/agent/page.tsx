"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Bot,
  Cpu,
  Database,
  ShieldCheck,
  Zap,
  Sparkles,
  GitMerge,
  Scale,
  Send,
  Activity,
  CheckCircle2,
  AlertTriangle,
} from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { useToast } from "@/components/ui/Toast";

const PLAYBOOKS = [
  {
    id: "triage_sla_breaches",
    title: "Autonomous SLA Triage",
    desc: "Detects unresponded leads breaching SLA, creates urgent 30m tasks, and alerts assigned reps.",
    icon: Zap,
    tone: "text-amber-600 bg-amber-500/10",
  },
  {
    id: "score_unscored_leads",
    title: "AI Batch Lead Scoring",
    desc: "Scores every unscored prospect with explainable rationale and logs auditable ai_decisions rows.",
    icon: Sparkles,
    tone: "text-blue-600 bg-blue-500/10",
  },
  {
    id: "deduplicate_scan",
    title: "Identity Graph Deduplication",
    desc: "Scans tenant email and phone clusters to surface duplicate buying-committee records for merging.",
    icon: GitMerge,
    tone: "text-purple-600 bg-purple-500/10",
  },
  {
    id: "rebalance_workload",
    title: "Rep Queue Rebalancer",
    desc: "Reassigns untouched leads from overloaded queues to available reps to equalize territory load.",
    icon: Scale,
    tone: "text-emerald-600 bg-emerald-500/10",
  },
  {
    id: "eng_health_audit",
    title: "SRE & RLS Security Audit",
    desc: "Verifies FORCE ROW LEVEL SECURITY across all tables, inspects Postgres pool & Redis stream lag.",
    icon: ShieldCheck,
    tone: "text-indigo-600 bg-indigo-500/10",
  },
];

export default function PulseAgentPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [tab, setTab] = useState<"copilot" | "sre">("copilot");
  const [prompt, setPrompt] = useState("");

  const diagQuery = useQuery({ queryKey: ["agent-diagnostics"], queryFn: api.getAgentDiagnostics });
  const runsQuery = useQuery({ queryKey: ["agent-runs"], queryFn: api.listAgentRuns });

  const execMutation = useMutation({
    mutationFn: ({ playbook, text }: { playbook: string; text?: string }) =>
      api.executeAgentPlaybook(playbook, text),
    onSuccess: (run) => {
      toast("Playbook completed", { description: run.summary, kind: "success" });
      qc.invalidateQueries({ queryKey: ["agent-runs"] });
      qc.invalidateQueries({ queryKey: ["agent-diagnostics"] });
      qc.invalidateQueries({ queryKey: ["leads"] });
      qc.invalidateQueries({ queryKey: ["tasks"] });
    },
    onError: (err: Error) => toast("Execution failed", { description: err.message, kind: "error" }),
  });

  const chatMutation = useMutation({
    mutationFn: (q: string) => api.chatAgent(q, true),
    onSuccess: (run) => {
      setPrompt("");
      toast("PulseAgent responded", { description: run.summary, kind: "success" });
      qc.invalidateQueries({ queryKey: ["agent-runs"] });
      qc.invalidateQueries({ queryKey: ["agent-diagnostics"] });
    },
    onError: (err: Error) => toast("Agent error", { description: err.message, kind: "error" }),
  });

  const diag = diagQuery.data;

  return (
    <AppShell>
      <div className="space-y-6">
        {/* Hero Header */}
        <div className="flex flex-wrap items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <span className="inline-flex h-11 w-11 items-center justify-center rounded-2xl bg-gradient-to-br from-blue-600 to-indigo-600 text-white shadow-lg shadow-blue-900/20">
              <Bot className="h-6 w-6" />
            </span>
            <div>
              <h1 className="text-2xl font-bold tracking-tight">PulseAgent OS</h1>
              <p className="text-sm text-[var(--text-muted)]">
                Internal autonomous AI operations &amp; engineering reliability agent built for enterprise scale.
              </p>
            </div>
          </div>

          <div className="flex gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-1">
            <button
              type="button"
              onClick={() => setTab("copilot")}
              className={`rounded-lg px-3.5 py-2 text-xs font-semibold transition ${
                tab === "copilot" ? "bg-[var(--accent)] text-white" : "text-[var(--text-muted)] hover:text-[var(--text)]"
              }`}
            >
              AI Copilot &amp; Playbooks
            </button>
            <button
              type="button"
              onClick={() => setTab("sre")}
              className={`rounded-lg px-3.5 py-2 text-xs font-semibold transition ${
                tab === "sre" ? "bg-[var(--accent)] text-white" : "text-[var(--text-muted)] hover:text-[var(--text)]"
              }`}
            >
              Engineering &amp; SRE Diagnostics
            </button>
          </div>
        </div>

        {/* Live Telemetry Summary Strip */}
        <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
          <div className="lp-card p-4">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Postgres Latency &amp; Pool</span>
              <Database className="h-4 w-4 text-[var(--accent)]" />
            </div>
            <div className="mt-2 text-2xl font-bold tabular-nums">
              {diag ? `${diag.db_ping_ms.toFixed(2)} ms` : "—"}
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {diag ? `${diag.pool_active_conns} active / ${diag.pool_idle_conns} idle / ${diag.pool_max_conns} max` : "Checking..."}
            </div>
          </div>

          <div className="lp-card p-4">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Redis Stream Health</span>
              <Cpu className="h-4 w-4 text-emerald-500" />
            </div>
            <div className="mt-2 text-2xl font-bold tabular-nums">
              {diag ? (diag.redis_connected ? "ONLINE" : "FALLBACK") : "—"}
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {diag ? `Stream depth: ${diag.stream_length} · Pending: ${diag.stream_pending}` : "Checking..."}
            </div>
          </div>

          <div className="lp-card p-4">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Open Pipeline Exposure</span>
              <Activity className="h-4 w-4 text-indigo-500" />
            </div>
            <div className="mt-2 text-2xl font-bold tabular-nums">
              ${((diag?.open_pipeline_usd ?? 0) / 1000).toFixed(0)}k
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {diag ? `${diag.active_leads} active · ${diag.sla_breached} SLA breach · ${diag.unscored_leads} unscored` : "Checking..."}
            </div>
          </div>

          <div className="lp-card p-4">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>AI Spend (Month)</span>
              <Sparkles className="h-4 w-4 text-amber-500" />
            </div>
            <div className="mt-2 text-2xl font-bold tabular-nums">
              ${(diag?.ai_month_cost_usd ?? 0).toFixed(2)}
            </div>
            <div className="mt-1 text-xs text-[var(--text-muted)]">
              {(diag?.ai_month_tokens ?? 0).toLocaleString()} tokens processed
            </div>
          </div>
        </div>

        {tab === "copilot" ? (
          <div className="grid gap-6 lg:grid-cols-12">
            {/* Command Box + Playbooks */}
            <div className="space-y-6 lg:col-span-7">
              <section className="lp-card p-5">
                <h2 className="text-sm font-bold">Natural-Language Engineering &amp; Revenue Command</h2>
                <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                  Instruct PulseAgent to diagnose infrastructure, verify Postgres RLS, score leads, or triage SLAs.
                </p>
                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!prompt.trim()) return;
                    chatMutation.mutate(prompt.trim());
                  }}
                  className="mt-3 flex gap-2"
                >
                  <input
                    value={prompt}
                    onChange={(e) => setPrompt(e.target.value)}
                    placeholder="e.g. Run RLS security audit, or Triage all SLA-breached enterprise leads..."
                    className="lp-input flex-1 px-3.5 py-2.5 text-sm"
                  />
                  <button
                    type="submit"
                    disabled={chatMutation.isPending}
                    className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2.5 text-xs"
                  >
                    <Send className="h-3.5 w-3.5" />
                    {chatMutation.isPending ? "Running..." : "Execute"}
                  </button>
                </form>
              </section>

              <section className="grid gap-3 sm:grid-cols-2">
                {PLAYBOOKS.map((pb) => {
                  const Icon = pb.icon;
                  return (
                    <div key={pb.id} className="lp-card flex flex-col justify-between p-4">
                      <div>
                        <div className="flex items-center gap-2.5">
                          <span className={`rounded-xl p-2 ${pb.tone}`}>
                            <Icon className="h-4 w-4" />
                          </span>
                          <h3 className="text-sm font-bold">{pb.title}</h3>
                        </div>
                        <p className="mt-2 text-xs leading-relaxed text-[var(--text-muted)]">{pb.desc}</p>
                      </div>
                      <button
                        type="button"
                        disabled={execMutation.isPending}
                        onClick={() => execMutation.mutate({ playbook: pb.id })}
                        className="mt-4 w-full rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] py-2 text-xs font-semibold transition hover:border-[var(--accent)] hover:bg-[var(--accent-soft)] hover:text-[var(--accent)]"
                      >
                        Run Playbook
                      </button>
                    </div>
                  );
                })}
              </section>
            </div>

            {/* Execution History Feed */}
            <section className="lp-card p-5 lg:col-span-5">
              <div className="mb-3 flex items-center justify-between">
                <h2 className="text-sm font-bold">PulseAgent Execution Feed</h2>
                <span className="text-xs text-[var(--text-muted)]">{(runsQuery.data?.items ?? []).length} runs</span>
              </div>
              <div className="max-h-[600px] space-y-3 overflow-y-auto pr-1">
                {(runsQuery.data?.items ?? []).map((run) => (
                  <div key={run.id} className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3.5 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <span className="font-mono font-bold text-[var(--accent)]">{run.playbook}</span>
                      <span className="text-[10px] text-[var(--text-muted)]">
                        {new Date(run.created_at).toLocaleString()}
                      </span>
                    </div>
                    {run.prompt && (
                      <div className="mt-1 italic text-[var(--text-muted)]">&quot;{run.prompt}&quot;</div>
                    )}
                    <p className="mt-1.5 font-medium leading-relaxed">{run.summary}</p>
                    {run.findings.length > 0 && (
                      <ul className="mt-2 space-y-1 border-t border-[var(--border)] pt-2 text-[11px] text-[var(--text-secondary)]">
                        {run.findings.map((f, i) => (
                          <li key={i}>• {f}</li>
                        ))}
                      </ul>
                    )}
                    {run.actions_taken.length > 0 && (
                      <div className="mt-2 flex flex-wrap gap-1">
                        {run.actions_taken.slice(0, 4).map((a, i) => (
                          <span key={i} className="rounded-md bg-[var(--success-soft)] px-2 py-0.5 text-[10px] font-semibold text-[var(--success)]">
                            {a}
                          </span>
                        ))}
                      </div>
                    )}
                  </div>
                ))}
                {(runsQuery.data?.items ?? []).length === 0 && (
                  <div className="py-12 text-center text-xs text-[var(--text-muted)]">
                    No autonomous runs yet. Click any playbook on the left to test PulseAgent.
                  </div>
                )}
              </div>
            </section>
          </div>
        ) : (
          /* Tab 2: Engineering & SRE Diagnostics Matrix */
          <section className="lp-card p-6 space-y-4">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <div>
                <h2 className="text-base font-bold">PostgreSQL Row-Level Security (FORCE RLS) Verification Matrix</h2>
                <p className="text-xs text-[var(--text-muted)]">
                  Live introspection of <code className="font-mono">pg_class</code> and <code className="font-mono">pg_policies</code> confirming tenant isolation across Fortune-500 accounts.
                </p>
              </div>
              <button
                type="button"
                onClick={() => execMutation.mutate({ playbook: "eng_health_audit" })}
                className="lp-btn-primary px-4 py-2 text-xs"
              >
                Run Full SRE Audit
              </button>
            </div>

            <div className="overflow-x-auto rounded-xl border border-[var(--border)]">
              <table className="w-full text-left text-xs">
                <thead className="border-b border-[var(--border)] bg-[var(--surface-muted)]/60 text-[10px] uppercase tracking-wider text-[var(--text-muted)]">
                  <tr>
                    <th className="px-4 py-2.5">Table</th>
                    <th className="px-4 py-2.5">RLS Enabled</th>
                    <th className="px-4 py-2.5">FORCE RLS</th>
                    <th className="px-4 py-2.5">Policies</th>
                    <th className="px-4 py-2.5">Status</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-[var(--border)]">
                  {(diag?.rls_tables ?? []).map((t) => {
                    const ok = t.rls_enabled && t.force_rls && t.policy_count > 0;
                    return (
                      <tr key={t.table_name}>
                        <td className="px-4 py-2.5 font-mono font-bold">{t.table_name}</td>
                        <td className="px-4 py-2.5">{t.rls_enabled ? "YES" : "NO"}</td>
                        <td className="px-4 py-2.5">{t.force_rls ? "YES" : "NO"}</td>
                        <td className="px-4 py-2.5 font-mono">{t.policy_count}</td>
                        <td className="px-4 py-2.5">
                          {ok ? (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--success-soft)] px-2.5 py-0.5 text-[11px] font-bold text-[var(--success)]">
                              <CheckCircle2 className="h-3 w-3" /> ISOLATED
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-1 rounded-full bg-[var(--danger-soft)] px-2.5 py-0.5 text-[11px] font-bold text-[var(--danger)]">
                              <AlertTriangle className="h-3 w-3" /> REVIEW
                            </span>
                          )}
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>
          </section>
        )}
      </div>
    </AppShell>
  );
}
