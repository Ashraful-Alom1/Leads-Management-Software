"use client";

import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { CheckCircle2, Eye, Lock, ShieldCheck, Activity } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { Sparkline } from "@/components/ui/Sparkline";
import { useToast } from "@/components/ui/Toast";

export default function ProfilePage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [nameInput, setNameInput] = useState("");

  const meQuery = useQuery({ queryKey: ["me"], queryFn: api.getMe });
  const trackingQuery = useQuery({ queryKey: ["my-tracking-data"], queryFn: api.getMyTrackingData });

  const ackMutation = useMutation({
    mutationFn: api.acknowledgeTracking,
    onSuccess: () => {
      toast("Tracking notice acknowledged", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["me"] });
      qc.invalidateQueries({ queryKey: ["my-tracking-data"] });
      qc.invalidateQueries({ queryKey: ["session"] });
    },
  });

  const nameMutation = useMutation({
    mutationFn: (name: string) => api.updateMe(name),
    onSuccess: () => {
      setNameInput("");
      toast("Profile updated", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["me"] });
      qc.invalidateQueries({ queryKey: ["session"] });
    },
  });

  const me = meQuery.data;
  const tracking = trackingQuery.data;
  const daily = tracking?.daily_summary ?? [];
  const sparkActive = [...daily].reverse().map((d) => Math.round(d.active_ms / 60_000));

  return (
    <AppShell>
      <div className="space-y-6">
        <div>
          <h1 className="text-2xl font-bold tracking-tight">Profile &amp; My Tracking Data</h1>
          <p className="mt-0.5 text-sm text-[var(--text-muted)]">
            Every signal LeadPulse records about your in-app work is visible to you right here.
          </p>
        </div>

        {/* Profile & Notice Grid */}
        <div className="grid gap-6 lg:grid-cols-2">
          <section className="lp-card p-6 space-y-4">
            <div className="flex items-center justify-between">
              <div>
                <h2 className="text-base font-bold">Account Details</h2>
                <p className="text-xs text-[var(--text-muted)]">
                  Signed in as <span className="font-semibold text-[var(--text)]">{me?.email ?? "Loading..."}</span>
                </p>
              </div>
              {me?.role && (
                <span className="rounded-full bg-[var(--accent-soft)] px-3 py-1 text-xs font-bold uppercase text-[var(--accent)]">
                  {me.role}
                </span>
              )}
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (nameInput.trim()) nameMutation.mutate(nameInput.trim());
              }}
              className="flex gap-2"
            >
              <input
                value={nameInput}
                onChange={(e) => setNameInput(e.target.value)}
                placeholder={me?.full_name || "Update display name"}
                className="lp-input flex-1 px-3.5 py-2 text-sm"
              />
              <button type="submit" disabled={nameMutation.isPending} className="lp-btn-primary px-4 py-2 text-xs">
                Save Name
              </button>
            </form>
          </section>

          <section className="lp-card p-6 flex flex-col justify-between space-y-4">
            <div className="flex items-start gap-3">
              <span className="rounded-xl bg-[var(--accent-soft)] p-2.5 text-[var(--accent)]">
                <ShieldCheck className="h-5 w-5" />
              </span>
              <div>
                <h2 className="text-base font-bold">Transparent In-App Tracking Notice</h2>
                <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">
                  LeadPulse only measures CRM engagement inside this tab (active lead views, outreach logs, task completion) to calculate workload and SLA health.
                </p>
              </div>
            </div>

            {meQuery.isLoading ? (
              <div className="rounded-xl bg-[var(--surface-muted)] px-3.5 py-2 text-xs text-[var(--text-muted)]">
                Loading tracking notice status...
              </div>
            ) : !me ? (
              <div className="rounded-xl border border-amber-300 bg-amber-50 px-3.5 py-2 text-xs font-medium text-amber-900 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-200">
                Sign in &amp; connect to workspace API to verify tracking notice acknowledgement.
              </div>
            ) : !me.tracking_acknowledged ? (
              <button
                type="button"
                disabled={ackMutation.isPending}
                onClick={() => ackMutation.mutate()}
                className="lp-btn-primary w-full py-2.5 text-xs"
              >
                {ackMutation.isPending ? "Saving..." : "Acknowledge & Continue"}
              </button>
            ) : (
              <div className="inline-flex items-center gap-2 rounded-xl bg-[var(--success-soft)] px-3.5 py-2 text-xs font-semibold text-[var(--success)]">
                <CheckCircle2 className="h-4 w-4" />
                Notice acknowledged
                {me.tracking_acknowledged_at && ` (${new Date(me.tracking_acknowledged_at).toLocaleDateString()})`}
              </div>
            )}
          </section>
        </div>

        {/* Guarantees & Retention */}
        {tracking && (
          <div className="grid gap-6 lg:grid-cols-2">
            <section className="lp-card p-6">
              <h2 className="flex items-center gap-2 text-sm font-bold text-rose-600 dark:text-rose-400">
                <Lock className="h-4 w-4" /> Never Recorded Guarantee
              </h2>
              <ul className="mt-3 space-y-2 text-xs text-[var(--text-secondary)]">
                {(tracking.never_recorded ?? []).map((item) => (
                  <li key={item} className="flex items-center gap-2">
                    <span className="h-1.5 w-1.5 rounded-full bg-rose-500" />
                    <span>{item}</span>
                  </li>
                ))}
              </ul>
            </section>

            <section className="lp-card p-6">
              <h2 className="flex items-center gap-2 text-sm font-bold">
                <Eye className="h-4 w-4 text-[var(--accent)]" /> Data Retention Schedule
              </h2>
              <div className="mt-3 space-y-2">
                {Object.entries(tracking.retention ?? {}).map(([k, v]) => (
                  <div
                    key={k}
                    className="flex items-center justify-between rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] px-3.5 py-2 text-xs"
                  >
                    <span className="font-mono text-[var(--text-secondary)]">{k}</span>
                    <span className="font-bold">{v}</span>
                  </div>
                ))}
              </div>
            </section>
          </div>
        )}

        {/* Daily Summary + Sparkline */}
        <section className="lp-card p-6 space-y-4">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div>
              <h2 className="flex items-center gap-2 text-sm font-bold">
                <Activity className="h-4 w-4 text-[var(--accent)]" /> Your Daily Activity Rollup
              </h2>
              <p className="text-xs text-[var(--text-muted)]">Aggregated active minutes and CRM touches.</p>
            </div>
            <Sparkline values={sparkActive} width={140} height={32} />
          </div>

          <div className="overflow-x-auto rounded-xl border border-[var(--border)]">
            <table className="w-full text-left text-xs">
              <thead className="border-b border-[var(--border)] bg-[var(--surface-muted)]/60 text-[10px] uppercase text-[var(--text-muted)]">
                <tr>
                  <th className="px-4 py-2.5">Day</th>
                  <th className="px-4 py-2.5">Active</th>
                  <th className="px-4 py-2.5">Leads Touched</th>
                  <th className="px-4 py-2.5">Calls</th>
                  <th className="px-4 py-2.5">Emails</th>
                  <th className="px-4 py-2.5">Tasks Done</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {daily.map((d) => (
                  <tr key={d.day}>
                    <td className="px-4 py-2.5 font-mono">{d.day}</td>
                    <td className="px-4 py-2.5">{Math.round(d.active_ms / 60_000)}m</td>
                    <td className="px-4 py-2.5">{d.leads_touched}</td>
                    <td className="px-4 py-2.5">{d.calls}</td>
                    <td className="px-4 py-2.5">{d.emails}</td>
                    <td className="px-4 py-2.5">{d.tasks_done}</td>
                  </tr>
                ))}
                {daily.length === 0 && (
                  <tr>
                    <td colSpan={6} className="px-4 py-6 text-center text-[var(--text-muted)]">
                      No daily summaries yet — navigate leads to populate live rollups.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </section>

        {/* Raw Recent Events */}
        <section className="lp-card p-6">
          <h2 className="mb-3 text-sm font-bold">Recent Raw Telemetry Events</h2>
          <div className="max-h-72 divide-y divide-[var(--border)] overflow-y-auto rounded-xl border border-[var(--border)] text-xs">
            {(tracking?.recent_events ?? []).map((e) => (
              <div key={e.event_id} className="flex items-center justify-between px-4 py-2.5">
                <span className="font-mono font-semibold text-[var(--accent)]">{e.type}</span>
                <span className="text-[var(--text-muted)]">{new Date(e.ts_server).toLocaleString()}</span>
              </div>
            ))}
            {(tracking?.recent_events ?? []).length === 0 && (
              <p className="py-8 text-center text-[var(--text-muted)]">No raw events persisted yet.</p>
            )}
          </div>
        </section>
      </div>
    </AppShell>
  );
}
