"use client";

import Link from "next/link";
import { use, useEffect, useRef, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  ArrowLeft,
  Sparkles,
  Mail,
  Phone,
  FileText,
  ThumbsUp,
  ThumbsDown,
  GitMerge,
  Clock,
  ShieldAlert,
  CalendarPlus,
  Send,
  X,
} from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api, AIDraftResponse } from "@/lib/api";
import { startLeadHeartbeat } from "@/lib/tracking";
import { ScoreGauge } from "@/components/ui/ScoreGauge";
import { useToast } from "@/components/ui/Toast";

export default function LeadDetailPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = use(params);
  const qc = useQueryClient();
  const { toast } = useToast();

  const [actType, setActType] = useState<"call" | "note" | "meeting" | "whatsapp" | "email">("note");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [taskTitle, setTaskTitle] = useState("");
  const [draft, setDraft] = useState<AIDraftResponse | null>(null);
  const [nextAction, setNextAction] = useState<{
    decision_id: string;
    action: string;
    propensity: number;
    rationale: string;
  } | null>(null);
  const [summary, setSummary] = useState<{ summary: string; key_facts: string[] } | null>(null);

  const leadQuery = useQuery({ queryKey: ["lead", id], queryFn: () => api.getLead(id) });
  const timelineQuery = useQuery({ queryKey: ["timeline", id], queryFn: () => api.getLeadTimeline(id) });
  const engagementQuery = useQuery({ queryKey: ["engagement", id], queryFn: () => api.getLeadEngagement(id) });
  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });
  const usersQuery = useQuery({ queryKey: ["users"], queryFn: api.listUsers });
  const duplicatesQuery = useQuery({ queryKey: ["duplicates", id], queryFn: () => api.findLeadDuplicates(id) });

  const stopPingRef = useRef<(() => void) | null>(null);
  useEffect(() => {
    stopPingRef.current = startLeadHeartbeat(id, "detail");
    return () => {
      stopPingRef.current?.();
    };
  }, [id]);

  const invalidateAll = () => {
    qc.invalidateQueries({ queryKey: ["lead", id] });
    qc.invalidateQueries({ queryKey: ["timeline", id] });
    qc.invalidateQueries({ queryKey: ["engagement", id] });
    qc.invalidateQueries({ queryKey: ["duplicates", id] });
    qc.invalidateQueries({ queryKey: ["leads"] });
  };

  const updateLead = useMutation({
    mutationFn: (payload: { version: number; stage_id?: string }) => api.updateLead(id, payload),
    onSuccess: () => {
      toast("Lead stage updated", { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Failed to move stage", { description: err.message, kind: "error" }),
  });

  const assignMutation = useMutation({
    mutationFn: (ownerId: string) => api.assignLead(id, "manual", ownerId),
    onSuccess: () => {
      toast("Owner reassigned", { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Failed to reassign", { description: err.message, kind: "error" }),
  });

  const logActivity = useMutation({
    mutationFn: api.createActivity,
    onSuccess: () => {
      setSubject("");
      setBody("");
      toast("Activity logged to timeline", { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Could not log activity", { description: err.message, kind: "error" }),
  });

  const createTask = useMutation({
    mutationFn: api.createTask,
    onSuccess: () => {
      setTaskTitle("");
      toast("Follow-up task scheduled", { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Failed to schedule task", { description: err.message, kind: "error" }),
  });

  const scoreMutation = useMutation({
    mutationFn: () => api.scoreLead(id),
    onSuccess: (res) => {
      toast(`AI score refreshed: ${Math.round(res.score)}`, { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Scoring failed", { description: err.message, kind: "error" }),
  });

  const summaryMutation = useMutation({
    mutationFn: () => api.summarizeLead(id),
    onSuccess: (res) => setSummary({ summary: res.summary, key_facts: res.key_facts }),
    onError: (err: Error) => toast("Summary failed", { description: err.message, kind: "error" }),
  });

  const nextActionMutation = useMutation({
    mutationFn: () => api.recommendNextAction(id),
    onSuccess: (res) => setNextAction(res),
    onError: (err: Error) => toast("Recommendation failed", { description: err.message, kind: "error" }),
  });

  const draftMutation = useMutation({
    mutationFn: () =>
      api.draftEmail({
        lead_id: id,
        intent: "Follow up on next steps and propose a discovery call",
        tone: "concise",
      }),
    onSuccess: (res) => setDraft(res),
    onError: (err: Error) => toast("Draft generation failed", { description: err.message, kind: "error" }),
  });

  const approveAndSendDraft = async () => {
    if (!draft) return;
    try {
      await api.submitAIFeedback(draft.decision_id, "accepted", 1);
      await api.createActivity({
        lead_id: id,
        type: "email",
        subject: draft.subject,
        body: draft.body,
        outcome: "sent",
        ai_decision_id: draft.decision_id,
      });
      setDraft(null);
      toast("Approved draft logged as sent email", { kind: "success" });
      invalidateAll();
    } catch (err) {
      toast("Failed to send draft", { description: err instanceof Error ? err.message : undefined, kind: "error" });
    }
  };

  const mergeMutation = useMutation({
    mutationFn: (sourceLeadId: string) => api.mergeLead(id, sourceLeadId),
    onSuccess: () => {
      toast("Duplicate lead merged", { description: "Timeline & tasks consolidated.", kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Merge failed", { description: err.message, kind: "error" }),
  });

  const eraseMutation = useMutation({
    mutationFn: () => api.eraseLead(id, false),
    onSuccess: () => {
      toast("GDPR erasure recorded", { kind: "success" });
      invalidateAll();
    },
    onError: (err: Error) => toast("Erasure failed", { description: err.message, kind: "error" }),
  });

  const lead = leadQuery.data;
  const activePipeline = pipelinesQuery.data?.items.find((p) => p.id === lead?.pipeline_id) ?? pipelinesQuery.data?.items[0];
  const duplicates = duplicatesQuery.data?.items ?? [];

  if (!lead) {
    return (
      <AppShell>
        <div className="lp-card p-10 text-center text-sm text-[var(--text-muted)]">Loading lead workspace...</div>
      </AppShell>
    );
  }

  return (
    <AppShell>
      <div className="space-y-6">
        <Link href="/leads" className="inline-flex items-center gap-1.5 text-xs font-semibold text-[var(--accent)] hover:underline">
          <ArrowLeft className="h-3.5 w-3.5" /> Back to Leads
        </Link>

        {/* Top Summary Card + Stage Stepper */}
        <div className="lp-card p-6">
          <div className="flex flex-wrap items-start justify-between gap-4">
            <div className="flex items-center gap-4">
              <ScoreGauge score={lead.score} size={64} strokeWidth={5.5} />
              <div>
                <div className="flex flex-wrap items-center gap-2">
                  <h1 className="text-2xl font-bold tracking-tight">
                    {lead.first_name} {lead.last_name}
                  </h1>
                  <span className="rounded-full bg-[var(--accent-soft)] px-2.5 py-0.5 text-xs font-semibold capitalize text-[var(--accent)]">
                    {lead.status}
                  </span>
                  {lead.deal_value_usd > 0 && (
                    <span className="rounded-full bg-emerald-500/15 px-2.5 py-0.5 font-mono text-xs font-bold text-emerald-700 dark:text-emerald-300">
                      ${lead.deal_value_usd.toLocaleString()}
                    </span>
                  )}
                  <span className="rounded-full bg-[var(--surface-muted)] px-2.5 py-0.5 text-xs font-bold uppercase text-[var(--text-secondary)]">
                    {lead.priority || "medium"}
                  </span>
                </div>
                <p className="mt-0.5 text-sm text-[var(--text-muted)]">
                  {lead.job_title ? `${lead.job_title} @ ` : ""}{lead.company || "Independent"} · {lead.email || "No email"} · Territory: {lead.territory || "global"} · Source:{" "}
                  <span className="font-medium text-[var(--text-secondary)]">{lead.source}</span>
                </p>
                {lead.sla_due_at && !lead.first_response_at && (
                  <div className="mt-2 inline-flex items-center gap-1.5 rounded-lg bg-[var(--warning-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--warning)]">
                    <Clock className="h-3.5 w-3.5" /> SLA target due {new Date(lead.sla_due_at).toLocaleString()}
                  </div>
                )}
              </div>
            </div>

            <div className="flex flex-wrap items-center gap-2">
              <select
                value={lead.owner_id ?? ""}
                aria-label="Assign owner"
                onChange={(e) => {
                  if (e.target.value) assignMutation.mutate(e.target.value);
                }}
                className="lp-input px-3 py-2 text-xs font-semibold"
              >
                <option value="">Select owner...</option>
                {(usersQuery.data?.items ?? []).map((u) => (
                  <option key={u.id} value={u.id}>
                    Owner: {u.full_name || u.email}
                  </option>
                ))}
              </select>

              <button
                type="button"
                disabled={draftMutation.isPending}
                onClick={() => draftMutation.mutate()}
                className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
              >
                <Mail className="h-3.5 w-3.5" />
                {draftMutation.isPending ? "Drafting..." : "AI Draft Email"}
              </button>
            </div>
          </div>

          {/* Clickable Stage Stepper */}
          {activePipeline && (
            <div className="mt-5 grid gap-1.5 sm:grid-cols-5">
              {activePipeline.stages.map((s) => {
                const current = s.id === lead.stage_id;
                return (
                  <button
                    key={s.id}
                    type="button"
                    onClick={() => {
                      if (!current) updateLead.mutate({ version: lead.version, stage_id: s.id });
                    }}
                    className={`rounded-xl border px-3 py-2 text-xs font-semibold transition ${
                      current
                        ? "border-[var(--accent)] bg-[var(--accent)] text-white shadow-xs"
                        : "border-[var(--border)] bg-[var(--bg-elevated)] text-[var(--text-secondary)] hover:bg-[var(--surface-muted)]"
                    }`}
                  >
                    {s.name}
                  </button>
                );
              })}
            </div>
          )}
        </div>

        <div className="grid gap-6 lg:grid-cols-12">
          {/* Left 8 cols: Composer + Timeline */}
          <div className="space-y-6 lg:col-span-8">
            <div className="lp-card p-5">
              <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] pb-3">
                <h2 className="text-sm font-bold">Log Interaction &amp; Schedule Follow-up</h2>
                <div className="flex gap-1">
                  {(["note", "call", "email", "whatsapp", "meeting"] as const).map((t) => (
                    <button
                      key={t}
                      type="button"
                      onClick={() => setActType(t)}
                      className={`rounded-lg px-2.5 py-1 text-xs font-semibold capitalize transition ${
                        actType === t
                          ? "bg-[var(--accent)] text-white"
                          : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)]"
                      }`}
                    >
                      {t}
                    </button>
                  ))}
                </div>
              </div>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  logActivity.mutate({
                    lead_id: id,
                    type: actType,
                    subject: subject || `${actType} update`,
                    body,
                  });
                }}
                className="mt-4 space-y-3"
              >
                <input
                  value={subject}
                  onChange={(e) => setSubject(e.target.value)}
                  placeholder="Summary or call outcome..."
                  className="lp-input w-full px-3.5 py-2 text-sm"
                />
                <textarea
                  rows={3}
                  value={body}
                  onChange={(e) => setBody(e.target.value)}
                  placeholder="Write conversation notes or outreach details..."
                  className="lp-input w-full p-3.5 text-sm"
                />
                <div className="flex justify-end">
                  <button type="submit" disabled={logActivity.isPending} className="lp-btn-primary px-4 py-2 text-xs">
                    {logActivity.isPending ? "Logging..." : `Log ${actType}`}
                  </button>
                </div>
              </form>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  if (!taskTitle.trim()) return;
                  createTask.mutate({ lead_id: id, title: taskTitle.trim(), due_at: new Date(Date.now() + 86_400_000).toISOString() });
                }}
                className="mt-4 flex gap-2 border-t border-[var(--border)] pt-4"
              >
                <input
                  value={taskTitle}
                  onChange={(e) => setTaskTitle(e.target.value)}
                  placeholder="Schedule next task for tomorrow..."
                  className="lp-input flex-1 px-3 py-2 text-xs"
                />
                <button
                  type="submit"
                  className="inline-flex items-center gap-1 rounded-xl border border-[var(--border)] px-3 py-2 text-xs font-semibold hover:bg-[var(--surface-muted)]"
                >
                  <CalendarPlus className="h-3.5 w-3.5 text-[var(--accent)]" />
                  Add Task
                </button>
              </form>
            </div>

            <div className="lp-card p-5">
              <h2 className="mb-4 text-sm font-bold">Unified Activity Timeline</h2>
              <div className="space-y-3">
                {(timelineQuery.data?.activities ?? []).map((a) => (
                  <div key={a.id} className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3.5 text-xs">
                    <div className="flex items-center justify-between gap-2">
                      <div className="flex items-center gap-2 font-bold capitalize">
                        <span className="rounded-md bg-[var(--accent-soft)] p-1.5 text-[var(--accent)]">
                          {a.type === "call" ? <Phone className="h-3 w-3" /> : <FileText className="h-3 w-3" />}
                        </span>
                        <span>
                          {a.type} {a.subject ? `— ${a.subject}` : ""}
                        </span>
                      </div>
                      <span className="text-[var(--text-muted)]">{new Date(a.occurred_at).toLocaleString()}</span>
                    </div>
                    {a.body && <p className="mt-2 whitespace-pre-wrap text-[var(--text-secondary)]">{a.body}</p>}
                  </div>
                ))}
                {(timelineQuery.data?.activities ?? []).length === 0 && (
                  <p className="py-8 text-center text-xs text-[var(--text-muted)]">
                    No logged calls, emails, or notes yet.
                  </p>
                )}
              </div>
            </div>
          </div>

          {/* Right 4 cols: AI Panels, Duplicates, Engagement, Privacy */}
          <div className="space-y-4 lg:col-span-4">
            <div className="lp-card p-4">
              <div className="flex items-center justify-between">
                <h2 className="flex items-center gap-1.5 text-sm font-bold">
                  <Sparkles className="h-4 w-4 text-[var(--accent)]" /> AI Lead Score
                </h2>
                <button
                  type="button"
                  disabled={scoreMutation.isPending}
                  onClick={() => scoreMutation.mutate()}
                  className="rounded-lg bg-[var(--accent-soft)] px-2.5 py-1 text-xs font-semibold text-[var(--accent)]"
                >
                  {scoreMutation.isPending ? "Scoring..." : "Refresh"}
                </button>
              </div>
              <ul className="mt-3 space-y-1.5 text-xs text-[var(--text-secondary)]">
                {(lead.score_reasons ?? []).map((r, i) => (
                  <li key={i} className="flex items-start gap-2">
                    <span className="mt-1 h-1.5 w-1.5 shrink-0 rounded-full bg-[var(--accent)]" />
                    <span>{r}</span>
                  </li>
                ))}
                {(lead.score_reasons ?? []).length === 0 && (
                  <li className="text-[var(--text-muted)]">Click Refresh to run AI scoring &amp; explanation.</li>
                )}
              </ul>
            </div>

            <div className="lp-card p-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-bold">AI Next-Best-Action</h2>
                <button
                  type="button"
                  disabled={nextActionMutation.isPending}
                  onClick={() => nextActionMutation.mutate()}
                  className="rounded-lg border border-[var(--border)] px-2.5 py-1 text-xs font-semibold hover:bg-[var(--surface-muted)]"
                >
                  Recommend
                </button>
              </div>
              {nextAction ? (
                <div className="mt-3 space-y-2 text-xs">
                  <div className="rounded-xl bg-[var(--accent-soft)] p-3">
                    <div className="font-bold capitalize text-[var(--accent)]">
                      {nextAction.action.replaceAll("_", " ")} ({Math.round(nextAction.propensity * 100)}% propensity)
                    </div>
                    <p className="mt-1 text-[var(--text-secondary)]">{nextAction.rationale}</p>
                  </div>
                  <div className="flex gap-2">
                    <button
                      type="button"
                      onClick={() =>
                        api
                          .submitAIFeedback(nextAction.decision_id, "accepted", 1)
                          .then(() => toast("Feedback recorded", { kind: "success" }))
                          .catch((err: Error) => toast("Feedback failed", { description: err.message, kind: "error" }))
                      }
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--border)] px-2.5 py-1 text-xs font-medium"
                    >
                      <ThumbsUp className="h-3 w-3 text-[var(--success)]" /> Helpful
                    </button>
                    <button
                      type="button"
                      onClick={() =>
                        api
                          .submitAIFeedback(nextAction.decision_id, "dismissed", -1)
                          .then(() => toast("Suggestion dismissed", { kind: "info" }))
                          .catch((err: Error) => toast("Feedback failed", { description: err.message, kind: "error" }))
                      }
                      className="inline-flex items-center gap-1 rounded-lg border border-[var(--border)] px-2.5 py-1 text-xs font-medium"
                    >
                      <ThumbsDown className="h-3 w-3 text-[var(--danger)]" /> Dismiss
                    </button>
                  </div>
                </div>
              ) : (
                <p className="mt-2 text-xs text-[var(--text-muted)]">
                  Uses contextual bandit telemetry logged to ai_decisions.
                </p>
              )}
            </div>

            <div className="lp-card p-4">
              <div className="flex items-center justify-between">
                <h2 className="text-sm font-bold">AI Executive Summary</h2>
                <button
                  type="button"
                  disabled={summaryMutation.isPending}
                  onClick={() => summaryMutation.mutate()}
                  className="rounded-lg border border-[var(--border)] px-2.5 py-1 text-xs font-semibold hover:bg-[var(--surface-muted)]"
                >
                  Generate
                </button>
              </div>
              {summary ? (
                <div className="mt-3 space-y-2 text-xs">
                  <p className="leading-relaxed text-[var(--text-secondary)]">{summary.summary}</p>
                  <ul className="list-disc space-y-1 pl-4 text-[var(--text-muted)]">
                    {summary.key_facts.map((f, i) => (
                      <li key={i}>{f}</li>
                    ))}
                  </ul>
                </div>
              ) : (
                <p className="mt-2 text-xs text-[var(--text-muted)]">Summarize timeline &amp; next steps on demand.</p>
              )}
            </div>

            {duplicates.length > 0 && (
              <div className="lp-card border-amber-400/50 p-4">
                <h2 className="flex items-center gap-1.5 text-sm font-bold text-amber-600 dark:text-amber-400">
                  <GitMerge className="h-4 w-4" /> Potential Duplicates ({duplicates.length})
                </h2>
                <div className="mt-2 space-y-2">
                  {duplicates.map((d) => (
                    <div key={d.id} className="flex items-center justify-between rounded-xl bg-[var(--surface-muted)] p-2.5 text-xs">
                      <div className="min-w-0">
                        <div className="truncate font-bold">
                          {d.first_name} {d.last_name}
                        </div>
                        <div className="truncate text-[11px] text-[var(--text-muted)]">{d.email || d.phone}</div>
                      </div>
                      <button
                        type="button"
                        onClick={() => mergeMutation.mutate(d.id)}
                        className="shrink-0 rounded-lg bg-[var(--accent)] px-2.5 py-1 text-[11px] font-semibold text-white"
                      >
                        Merge
                      </button>
                    </div>
                  ))}
                </div>
              </div>
            )}

            <div className="lp-card p-4">
              <h2 className="text-sm font-bold">30-Day Engagement</h2>
              <div className="mt-2 space-y-1.5 text-xs">
                {(engagementQuery.data?.items ?? []).slice(0, 5).map((e) => (
                  <div key={e.day} className="flex justify-between text-[var(--text-secondary)]">
                    <span className="font-mono">{e.day}</span>
                    <span>
                      {e.rep_touches} touches · {e.email_opens} opens
                    </span>
                  </div>
                ))}
                {(engagementQuery.data?.items ?? []).length === 0 && (
                  <p className="text-[var(--text-muted)]">No engagement rollups recorded yet.</p>
                )}
              </div>
            </div>

            <div className="lp-card border-rose-300/60 p-4 dark:border-rose-900/60">
              <div className="flex items-center justify-between">
                <div>
                  <h2 className="flex items-center gap-1.5 text-sm font-bold text-rose-600 dark:text-rose-400">
                    <ShieldAlert className="h-4 w-4" /> Privacy Controls
                  </h2>
                  <p className="mt-0.5 text-[11px] text-[var(--text-muted)]">
                    Permanently redact PII &amp; soft-delete lead (admin).
                  </p>
                </div>
                <button
                  type="button"
                  onClick={() => eraseMutation.mutate()}
                  className="rounded-lg bg-rose-600 px-3 py-1.5 text-xs font-semibold text-white hover:bg-rose-700"
                >
                  Erase PII
                </button>
              </div>
            </div>
          </div>
        </div>
      </div>

      {/* Human-Approval Email Modal */}
      {draft && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs" onClick={() => setDraft(null)}>
          <div
            className="w-full max-w-xl rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-[var(--border)] pb-3">
              <div>
                <h2 className="text-base font-bold">Approve &amp; Send AI Email Draft</h2>
                <p className="text-xs text-[var(--text-muted)]">Model: {draft.model_version}</p>
              </div>
              <button type="button" onClick={() => setDraft(null)}>
                <X className="h-4 w-4 text-[var(--text-muted)]" />
              </button>
            </div>
            <div className="mt-4 space-y-3">
              <div>
                <label className="mb-1 block text-xs font-semibold">Subject</label>
                <input
                  value={draft.subject}
                  onChange={(e) => setDraft({ ...draft, subject: e.target.value })}
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold">Body</label>
                <textarea
                  rows={8}
                  value={draft.body}
                  onChange={(e) => setDraft({ ...draft, body: e.target.value })}
                  className="lp-input w-full p-3 text-sm"
                />
              </div>
            </div>
            <div className="mt-5 flex items-center justify-between">
              <span className="text-xs text-[var(--text-muted)]">Guardrail: Rep approval required before send.</span>
              <div className="flex gap-2">
                <button
                  type="button"
                  onClick={() => {
                    void api.submitAIFeedback(draft.decision_id, "dismissed", -1);
                    setDraft(null);
                  }}
                  className="rounded-xl border border-[var(--border)] px-4 py-2 text-xs font-semibold"
                >
                  Discard
                </button>
                <button
                  type="button"
                  onClick={() => void approveAndSendDraft()}
                  className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
                >
                  <Send className="h-3.5 w-3.5" /> Approve &amp; Log Sent
                </button>
              </div>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
