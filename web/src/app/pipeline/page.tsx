"use client";

import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Plus, Clock, Sparkles, X } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api, Lead } from "@/lib/api";
import { trackEvent } from "@/lib/tracking";
import { useToast } from "@/components/ui/Toast";

export default function PipelinePage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [dragLead, setDragLead] = useState<Lead | null>(null);
  const [selectedPipelineId, setSelectedPipelineId] = useState<string>("");
  const [quickAddStage, setQuickAddStage] = useState<string | null>(null);
  const [quickForm, setQuickForm] = useState({ first_name: "", last_name: "", company: "", email: "" });

  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });
  const leadsQuery = useQuery({ queryKey: ["leads", "board"], queryFn: () => api.listLeads({ limit: 100 }) });

  const moveStage = useMutation({
    mutationFn: ({ lead, stage_id }: { lead: Lead; stage_id: string }) =>
      api.updateLead(lead.id, { version: lead.version, stage_id }),
    onSuccess: (updated) => {
      trackEvent("lead.field_edit", { lead_id: updated.id, stage_id: updated.stage_id, action: "stage.changed" });
      toast("Lead moved to new stage", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
      qc.invalidateQueries({ queryKey: ["funnel"] });
    },
    onError: (err: Error) => {
      toast("Could not move lead", { description: err.message, kind: "error" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
  });

  const quickCreate = useMutation({
    mutationFn: api.createLead,
    onSuccess: () => {
      setQuickAddStage(null);
      setQuickForm({ first_name: "", last_name: "", company: "", email: "" });
      toast("Lead added to stage", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Failed to create lead", { description: err.message, kind: "error" }),
  });

  const pipelines = pipelinesQuery.data?.items ?? [];
  const activePipeline = pipelines.find((p) => p.id === selectedPipelineId) ?? pipelines[0];
  const leads = (leadsQuery.data?.items ?? []).filter(
    (l) => !activePipeline || l.pipeline_id === activePipeline.id
  );

  return (
    <AppShell>
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Pipeline Board</h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              Drag deals between stages or use the stage selector. Version conflicts trigger safe refresh toasts.
            </p>
          </div>
          {pipelines.length > 0 && (
            <select
              value={activePipeline?.id ?? ""}
              onChange={(e) => setSelectedPipelineId(e.target.value)}
              className="lp-input px-3.5 py-2 text-xs font-semibold"
            >
              {pipelines.map((p) => (
                <option key={p.id} value={p.id}>
                  {p.name} {p.is_default ? "(Default)" : ""}
                </option>
              ))}
            </select>
          )}
        </div>

        <div className="flex gap-4 overflow-x-auto pb-4">
          {(activePipeline?.stages ?? []).map((stage) => {
            const colLeads = leads.filter((l) => l.stage_id === stage.id);
            const colValue = colLeads.reduce((acc, l) => acc + (l.deal_value_usd ?? 0), 0);
            const scored = colLeads.filter((l) => typeof l.score === "number");
            const avgScore =
              scored.length > 0
                ? Math.round(scored.reduce((acc, l) => acc + (l.score ?? 0), 0) / scored.length)
                : null;

            return (
              <div
                key={stage.id}
                onDragOver={(e) => e.preventDefault()}
                onDrop={() => {
                  if (dragLead && dragLead.stage_id !== stage.id) {
                    moveStage.mutate({ lead: dragLead, stage_id: stage.id });
                  }
                  setDragLead(null);
                }}
                className="flex w-80 shrink-0 flex-col rounded-2xl border border-[var(--border)] bg-[var(--surface-muted)]/55 p-3"
              >
                <div className="mb-3 flex items-center justify-between px-1">
                  <div className="flex items-center gap-2">
                    <span
                      className={`h-2.5 w-2.5 rounded-full ${
                        stage.is_won ? "bg-emerald-500" : stage.is_lost ? "bg-rose-500" : "bg-[var(--accent)]"
                      }`}
                    />
                    <span className="text-sm font-bold">{stage.name}</span>
                  </div>
                  <div className="flex items-center gap-1.5">
                    {colValue > 0 && (
                      <span className="rounded-md bg-emerald-500/15 px-1.5 py-0.5 font-mono text-[10px] font-bold text-emerald-700 dark:text-emerald-300">
                        ${(colValue / 1000).toFixed(0)}k
                      </span>
                    )}
                    {avgScore !== null && (
                      <span className="inline-flex items-center gap-0.5 rounded-md bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[10px] font-bold text-[var(--accent)]">
                        <Sparkles className="h-2.5 w-2.5" /> {avgScore}
                      </span>
                    )}
                    <span className="rounded-full bg-[var(--surface)] px-2 py-0.5 text-xs font-bold shadow-2xs">
                      {colLeads.length}
                    </span>
                  </div>
                </div>

                <div className="min-h-[360px] flex-1 space-y-2.5">
                  {colLeads.map((lead) => {
                    const daysInStage = Math.max(
                      0,
                      Math.floor((Date.now() - new Date(lead.stage_entered_at).getTime()) / 86_400_000)
                    );
                    return (
                      <div
                        key={lead.id}
                        draggable
                        onDragStart={() => setDragLead(lead)}
                        className="lp-card cursor-grab p-3.5 transition hover:border-[var(--accent)]/60 active:cursor-grabbing"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <Link
                            href={`/leads/${lead.id}`}
                            className="text-sm font-bold leading-snug hover:text-[var(--accent)]"
                          >
                            {lead.first_name} {lead.last_name}
                          </Link>
                          <span className="shrink-0 rounded-md bg-[var(--accent-soft)] px-1.5 py-0.5 font-mono text-[11px] font-bold text-[var(--accent)]">
                            {lead.score !== null && lead.score !== undefined ? Math.round(lead.score) : "--"}
                          </span>
                        </div>
                        <div className="mt-1 truncate text-xs text-[var(--text-muted)]">
                          {lead.company || lead.email || "No company"}
                        </div>
                        <div className="mt-2 flex flex-wrap items-center gap-1.5">
                          {lead.deal_value_usd > 0 && (
                            <span className="rounded bg-emerald-500/15 px-1.5 py-0.5 font-mono text-[10px] font-bold text-emerald-700 dark:text-emerald-300">
                              ${lead.deal_value_usd.toLocaleString()}
                            </span>
                          )}
                          <span className="rounded bg-[var(--surface-muted)] px-1.5 py-0.5 text-[10px] font-semibold uppercase text-[var(--text-muted)]">
                            {lead.priority || "medium"}
                          </span>
                        </div>
                        <div className="mt-3 flex items-center justify-between gap-2">
                          <span className="inline-flex items-center gap-1 text-[11px] text-[var(--text-muted)]">
                            <Clock className="h-3 w-3" /> {daysInStage}d in stage
                          </span>
                          <select
                            value={lead.stage_id}
                            aria-label={`Move ${lead.first_name}`}
                            onChange={(e) => moveStage.mutate({ lead, stage_id: e.target.value })}
                            className="lp-input px-1.5 py-0.5 text-[11px]"
                          >
                            {(activePipeline?.stages ?? []).map((s) => (
                              <option key={s.id} value={s.id}>
                                {s.name}
                              </option>
                            ))}
                          </select>
                        </div>
                      </div>
                    );
                  })}

                  {colLeads.length === 0 && (
                    <div className="flex h-28 items-center justify-center rounded-xl border border-dashed border-[var(--border-strong)] text-xs text-[var(--text-muted)]">
                      Drop lead card here
                    </div>
                  )}
                </div>

                <button
                  type="button"
                  onClick={() => setQuickAddStage(stage.id)}
                  className="mt-3 flex w-full items-center justify-center gap-1 rounded-xl border border-dashed border-[var(--border-strong)] py-2 text-xs font-semibold text-[var(--text-muted)] transition hover:bg-[var(--surface)] hover:text-[var(--text)]"
                >
                  <Plus className="h-3.5 w-3.5" /> Add to {stage.name}
                </button>
              </div>
            );
          })}
        </div>
      </div>

      {quickAddStage && activePipeline && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => setQuickAddStage(null)}
        >
          <div
            className="w-full max-w-sm rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between pb-3">
              <h2 className="text-base font-bold">Quick Add Deal</h2>
              <button type="button" onClick={() => setQuickAddStage(null)}>
                <X className="h-4 w-4 text-[var(--text-muted)]" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                quickCreate.mutate({
                  ...quickForm,
                  pipeline_id: activePipeline.id,
                  stage_id: quickAddStage,
                  assign_strategy: "round_robin",
                });
              }}
              className="space-y-3"
            >
              <input
                required
                placeholder="First Name *"
                value={quickForm.first_name}
                onChange={(e) => setQuickForm({ ...quickForm, first_name: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <input
                placeholder="Last Name"
                value={quickForm.last_name}
                onChange={(e) => setQuickForm({ ...quickForm, last_name: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <input
                placeholder="Company"
                value={quickForm.company}
                onChange={(e) => setQuickForm({ ...quickForm, company: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <input
                type="email"
                placeholder="Work Email"
                value={quickForm.email}
                onChange={(e) => setQuickForm({ ...quickForm, email: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <button type="submit" disabled={quickCreate.isPending} className="lp-btn-primary w-full py-2 text-xs">
                {quickCreate.isPending ? "Creating..." : "Create Lead"}
              </button>
            </form>
          </div>
        </div>
      )}
    </AppShell>
  );
}
