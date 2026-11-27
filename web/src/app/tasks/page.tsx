"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CalendarDays, CheckCircle2, Clock, Plus, UserCheck } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { trackEvent } from "@/lib/tracking";
import { useToast } from "@/components/ui/Toast";

type TabFilter = "overdue" | "today" | "upcoming" | "completed" | "all";

export default function TasksCalendarPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [tab, setTab] = useState<TabFilter>("all");
  const [selectedDay, setSelectedDay] = useState<string | null>(null);
  const [title, setTitle] = useState("");
  const [leadId, setLeadId] = useState("");
  const [assigneeId, setAssigneeId] = useState("");
  const [dueAt, setDueAt] = useState(() => new Date(Date.now() + 86_400_000).toISOString().slice(0, 16));

  const openQuery = useQuery({ queryKey: ["tasks", "open"], queryFn: () => api.listTasks(true) });
  const allQuery = useQuery({ queryKey: ["tasks", "all"], queryFn: () => api.listTasks(false) });
  const leadsQuery = useQuery({ queryKey: ["leads", "tasks"], queryFn: () => api.listLeads({ limit: 100 }) });
  const usersQuery = useQuery({ queryKey: ["users"], queryFn: api.listUsers });

  const createTask = useMutation({
    mutationFn: api.createTask,
    onSuccess: () => {
      setTitle("");
      toast("Task scheduled", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["tasks"] });
    },
    onError: (err: Error) => toast("Could not schedule task", { description: err.message, kind: "error" }),
  });

  const completeTask = useMutation({
    mutationFn: api.completeTask,
    onSuccess: () => {
      trackEvent("lead.field_edit", { action: "task.completed" });
      toast("Task marked complete", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["tasks"] });
    },
    onError: (err: Error) => toast("Failed to update task", { description: err.message, kind: "error" }),
  });

  const leadMap = useMemo(() => {
    const m = new Map<string, string>();
    (leadsQuery.data?.items ?? []).forEach((l) => m.set(l.id, `${l.first_name} ${l.last_name}`.trim()));
    return m;
  }, [leadsQuery.data]);

  const userMap = useMemo(() => {
    const m = new Map<string, string>();
    (usersQuery.data?.items ?? []).forEach((u) => m.set(u.id, u.full_name || u.email));
    return m;
  }, [usersQuery.data]);

  const tasks = tab === "completed" || tab === "all" ? allQuery.data?.items ?? [] : openQuery.data?.items ?? [];

  // 7-day calendar strip starting today
  const weekDays = useMemo(() => {
    const arr: { iso: string; label: string; dayNum: string; count: number }[] = [];
    const open = openQuery.data?.items ?? [];
    for (let i = 0; i < 7; i++) {
      const d = new Date();
      d.setDate(d.getDate() + i);
      const iso = d.toISOString().slice(0, 10);
      const count = open.filter((t) => t.due_at && t.due_at.slice(0, 10) === iso).length;
      arr.push({
        iso,
        label: i === 0 ? "Today" : d.toLocaleDateString(undefined, { weekday: "short" }),
        dayNum: String(d.getDate()),
        count,
      });
    }
    return arr;
  }, [openQuery.data]);

  const todayIso = new Date().toISOString().slice(0, 10);
  const nowMs = Date.now();

  const filtered = tasks.filter((t) => {
    if (selectedDay) {
      return t.due_at?.slice(0, 10) === selectedDay;
    }
    if (tab === "completed") return !!t.completed_at;
    if (tab === "all") return true;
    if (t.completed_at) return false;
    const dueMs = t.due_at ? new Date(t.due_at).getTime() : null;
    if (tab === "overdue") return dueMs !== null && dueMs < nowMs;
    if (tab === "today") return t.due_at?.slice(0, 10) === todayIso;
    if (tab === "upcoming") return dueMs === null || (dueMs >= nowMs && t.due_at?.slice(0, 10) !== todayIso);
    return true;
  });

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Tasks &amp; Calendar</h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              Stay ahead of follow-ups, call reminders, and SLA commitments across the week.
            </p>
          </div>
          {selectedDay && (
            <button
              type="button"
              onClick={() => setSelectedDay(null)}
              className="rounded-xl border border-[var(--border)] bg-[var(--surface)] px-3 py-1.5 text-xs font-semibold"
            >
              Clear date filter ({selectedDay})
            </button>
          )}
        </div>

        {/* 7-day calendar strip */}
        <div className="grid grid-cols-2 gap-2.5 sm:grid-cols-4 lg:grid-cols-7">
          {weekDays.map((d) => {
            const active = selectedDay === d.iso;
            return (
              <button
                key={d.iso}
                type="button"
                onClick={() => setSelectedDay(active ? null : d.iso)}
                className={`lp-card flex flex-col items-start p-3.5 text-left transition ${
                  active ? "border-[var(--accent)] ring-2 ring-[var(--accent-soft)]" : "hover:border-[var(--border-strong)]"
                }`}
              >
                <span className="text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  {d.label}
                </span>
                <div className="mt-1 flex w-full items-baseline justify-between">
                  <span className="text-xl font-bold tabular-nums">{d.dayNum}</span>
                  <span
                    className={`rounded-full px-2 py-0.5 text-[11px] font-semibold ${
                      d.count > 0
                        ? "bg-[var(--accent-soft)] text-[var(--accent)]"
                        : "bg-[var(--surface-muted)] text-[var(--text-muted)]"
                    }`}
                  >
                    {d.count} due
                  </span>
                </div>
              </button>
            );
          })}
        </div>

        <div className="grid gap-6 lg:grid-cols-12">
          {/* Task List */}
          <section className="lp-card overflow-hidden lg:col-span-8">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] px-5 py-3.5">
              <div className="flex flex-wrap gap-1.5">
                {(["all", "overdue", "today", "upcoming", "completed"] as TabFilter[]).map((key) => (
                  <button
                    key={key}
                    type="button"
                    onClick={() => {
                      setSelectedDay(null);
                      setTab(key);
                    }}
                    className={`rounded-lg px-3 py-1.5 text-xs font-semibold capitalize transition ${
                      tab === key && !selectedDay
                        ? "bg-[var(--accent)] text-white"
                        : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
                    }`}
                  >
                    {key}
                  </button>
                ))}
              </div>
              <span className="text-xs text-[var(--text-muted)]">{filtered.length} tasks</span>
            </div>

            <div className="divide-y divide-[var(--border)]">
              {filtered.map((task) => {
                const isOverdue = !task.completed_at && task.due_at && new Date(task.due_at).getTime() < nowMs;
                const leadName = task.lead_id ? leadMap.get(task.lead_id) : undefined;
                const ownerName = task.assignee_id ? userMap.get(task.assignee_id) : undefined;
                return (
                  <div
                    key={task.id}
                    className="flex flex-wrap items-center justify-between gap-3 px-5 py-3.5 transition hover:bg-[var(--surface-muted)]/40"
                  >
                    <div className="flex min-w-0 items-start gap-3">
                      <button
                        type="button"
                        disabled={!!task.completed_at || completeTask.isPending}
                        onClick={() => completeTask.mutate(task.id)}
                        aria-label="Complete task"
                        className={`mt-0.5 rounded-full p-0.5 transition ${
                          task.completed_at
                            ? "text-[var(--success)]"
                            : "text-[var(--text-muted)] hover:text-[var(--success)]"
                        }`}
                      >
                        <CheckCircle2 className="h-5 w-5" />
                      </button>
                      <div className="min-w-0">
                        <div className={`text-sm font-semibold ${task.completed_at ? "line-through opacity-60" : ""}`}>
                          {task.title}
                        </div>
                        <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-[var(--text-muted)]">
                          {task.due_at && (
                            <span
                              className={`inline-flex items-center gap-1 rounded-md px-2 py-0.5 text-[11px] font-medium ${
                                isOverdue
                                  ? "bg-[var(--danger-soft)] text-[var(--danger)]"
                                  : "bg-[var(--surface-muted)] text-[var(--text-secondary)]"
                              }`}
                            >
                              <Clock className="h-3 w-3" />
                              {new Date(task.due_at).toLocaleString()}
                            </span>
                          )}
                          {leadName && task.lead_id && (
                            <Link
                              href={`/leads/${task.lead_id}`}
                              className="rounded-md bg-[var(--accent-soft)] px-2 py-0.5 text-[11px] font-semibold text-[var(--accent)] hover:underline"
                            >
                              Lead: {leadName}
                            </Link>
                          )}
                          {ownerName && (
                            <span className="inline-flex items-center gap-1 text-[11px]">
                              <UserCheck className="h-3 w-3" />
                              {ownerName}
                            </span>
                          )}
                        </div>
                      </div>
                    </div>

                    {!task.completed_at ? (
                      <button
                        type="button"
                        onClick={() => completeTask.mutate(task.id)}
                        className="rounded-lg border border-[var(--border)] px-3 py-1.5 text-xs font-semibold transition hover:bg-[var(--success-soft)] hover:text-[var(--success)]"
                      >
                        Complete
                      </button>
                    ) : (
                      <span className="rounded-full bg-[var(--success-soft)] px-2.5 py-0.5 text-[11px] font-semibold text-[var(--success)]">
                        Done
                      </span>
                    )}
                  </div>
                );
              })}
              {filtered.length === 0 && (
                <div className="py-14 text-center text-sm text-[var(--text-muted)]">
                  <CalendarDays className="mx-auto mb-2 h-8 w-8 opacity-40" />
                  No tasks match this view.
                </div>
              )}
            </div>
          </section>

          {/* Create Task Card */}
          <section className="lp-card h-fit p-5 lg:col-span-4">
            <h2 className="flex items-center gap-2 text-sm font-bold">
              <Plus className="h-4 w-4 text-[var(--accent)]" />
              Schedule Follow-Up
            </h2>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!title.trim()) return;
                createTask.mutate({
                  title: title.trim(),
                  lead_id: leadId || undefined,
                  assignee_id: assigneeId || undefined,
                  due_at: dueAt ? new Date(dueAt).toISOString() : undefined,
                });
              }}
              className="mt-4 space-y-3"
            >
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Task Title</label>
                <input
                  required
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                  placeholder="Call back regarding pricing proposal"
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Related Lead</label>
                <select value={leadId} onChange={(e) => setLeadId(e.target.value)} className="lp-input w-full px-3 py-2 text-sm">
                  <option value="">General task (no lead)</option>
                  {(leadsQuery.data?.items ?? []).map((l) => (
                    <option key={l.id} value={l.id}>
                      {l.first_name} {l.last_name} ({l.company || l.email})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Assignee</label>
                <select
                  value={assigneeId}
                  onChange={(e) => setAssigneeId(e.target.value)}
                  className="lp-input w-full px-3 py-2 text-sm"
                >
                  <option value="">Assign to me</option>
                  {(usersQuery.data?.items ?? []).map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.full_name || u.email} ({u.role})
                    </option>
                  ))}
                </select>
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Due Date &amp; Time</label>
                <input
                  type="datetime-local"
                  value={dueAt}
                  onChange={(e) => setDueAt(e.target.value)}
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>
              <button type="submit" disabled={createTask.isPending} className="lp-btn-primary w-full py-2.5 text-sm">
                {createTask.isPending ? "Scheduling..." : "Create Task"}
              </button>
            </form>
          </section>
        </div>
      </div>
    </AppShell>
  );
}
