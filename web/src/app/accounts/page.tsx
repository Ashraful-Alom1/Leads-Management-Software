"use client";

import Link from "next/link";
import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Building2, Globe, Plus, Users, DollarSign, ShieldCheck, X } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { useToast } from "@/components/ui/Toast";

export default function AccountsPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [createOpen, setCreateOpen] = useState(false);
  const [form, setForm] = useState({
    name: "",
    domain: "",
    industry: "Cloud & Enterprise AI",
    size_band: "10,000+",
    arr_usd: 250000,
    tier: "strategic",
    territory: "NA-West",
  });

  const accountsQuery = useQuery({ queryKey: ["accounts"], queryFn: api.listAccounts });
  const detailQuery = useQuery({
    queryKey: ["account", selectedId],
    queryFn: () => api.getAccount(selectedId!),
    enabled: !!selectedId,
  });

  const createMutation = useMutation({
    mutationFn: api.createAccount,
    onSuccess: (created) => {
      setCreateOpen(false);
      setForm({
        name: "",
        domain: "",
        industry: "Cloud & Enterprise AI",
        size_band: "10,000+",
        arr_usd: 250000,
        tier: "strategic",
        territory: "NA-West",
      });
      setSelectedId(created.id);
      toast("Enterprise account created", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["accounts"] });
    },
    onError: (err: Error) => toast("Failed to create account", { description: err.message, kind: "error" }),
  });

  const accounts = accountsQuery.data?.items ?? [];
  const totalARR = accounts.reduce((a, x) => a + x.arr_usd, 0);
  const totalPipeline = accounts.reduce((a, x) => a + x.pipeline_value_usd, 0);
  const activeDetail = detailQuery.data;

  return (
    <AppShell>
      <div className="space-y-6">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Enterprise Accounts (ABM)</h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              Multi-threaded buying committees, ARR expansion, and territory rollups for strategic accounts.
            </p>
          </div>
          <button
            type="button"
            onClick={() => setCreateOpen(true)}
            className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
          >
            <Plus className="h-3.5 w-3.5" /> Add Enterprise Account
          </button>
        </div>

        {/* Account Summary Strip */}
        <div className="grid gap-4 sm:grid-cols-3">
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Strategic Accounts</span>
              <Building2 className="h-4 w-4 text-[var(--accent)]" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">{accounts.length}</div>
          </div>
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Combined ARR</span>
              <ShieldCheck className="h-4 w-4 text-emerald-500" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">${(totalARR / 1000).toFixed(0)}k</div>
          </div>
          <div className="lp-card p-5">
            <div className="flex items-center justify-between text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
              <span>Active Pipeline Value</span>
              <DollarSign className="h-4 w-4 text-indigo-500" />
            </div>
            <div className="mt-2 text-3xl font-bold tabular-nums">${(totalPipeline / 1000).toFixed(0)}k</div>
          </div>
        </div>

        <div className="grid gap-6 lg:grid-cols-12">
          {/* Accounts List */}
          <section className="lp-card overflow-hidden lg:col-span-7">
            <div className="divide-y divide-[var(--border)]">
              {accounts.map((acc) => {
                const selected = acc.id === (selectedId ?? accounts[0]?.id);
                return (
                  <button
                    key={acc.id}
                    type="button"
                    onClick={() => setSelectedId(acc.id)}
                    className={`flex w-full flex-wrap items-center justify-between gap-4 px-5 py-4 text-left transition ${
                      selected ? "bg-[var(--accent-soft)]/60" : "hover:bg-[var(--surface-muted)]/40"
                    }`}
                  >
                    <div className="min-w-0">
                      <div className="flex items-center gap-2">
                        <span className="text-sm font-bold">{acc.name}</span>
                        <span className="rounded-md bg-[var(--surface-muted)] px-2 py-0.5 text-[10px] font-bold uppercase">
                          {acc.tier}
                        </span>
                        <span className="rounded-md bg-[var(--success-soft)] px-2 py-0.5 text-[10px] font-bold text-[var(--success)]">
                          Health {acc.health_score}
                        </span>
                      </div>
                      <div className="mt-1 flex flex-wrap items-center gap-3 text-xs text-[var(--text-muted)]">
                        {acc.domain && (
                          <span className="inline-flex items-center gap-1">
                            <Globe className="h-3 w-3" /> {acc.domain}
                          </span>
                        )}
                        <span>{acc.industry || "Enterprise"}</span>
                        <span>· {acc.territory}</span>
                      </div>
                    </div>

                    <div className="flex items-center gap-5 text-right">
                      <div>
                        <div className="font-mono text-sm font-bold">${(acc.pipeline_value_usd / 1000).toFixed(0)}k</div>
                        <div className="text-[10px] text-[var(--text-muted)]">Pipeline</div>
                      </div>
                      <div>
                        <div className="inline-flex items-center gap-1 font-mono text-sm font-bold">
                          <Users className="h-3.5 w-3.5 text-[var(--accent)]" /> {acc.lead_count}
                        </div>
                        <div className="text-[10px] text-[var(--text-muted)]">Stakeholders</div>
                      </div>
                    </div>
                  </button>
                );
              })}
              {accounts.length === 0 && (
                <div className="py-16 text-center text-sm text-[var(--text-muted)]">
                  No enterprise accounts configured yet. Add an account to group buying committees automatically by corporate domain.
                </div>
              )}
            </div>
          </section>

          {/* Buying Committee Inspector */}
          <section className="lp-card p-5 lg:col-span-5">
            {activeDetail ? (
              <div className="space-y-4">
                <div className="border-b border-[var(--border)] pb-3">
                  <h2 className="text-base font-bold">{activeDetail.account.name} — Buying Committee</h2>
                  <p className="mt-0.5 text-xs text-[var(--text-muted)]">
                    ARR: ${activeDetail.account.arr_usd.toLocaleString()} · Size: {activeDetail.account.size_band || "Enterprise"}
                  </p>
                </div>

                <div className="space-y-2.5">
                  {activeDetail.committee.map((m) => (
                    <Link
                      key={m.id}
                      href={`/leads/${m.id}`}
                      className="flex items-center justify-between rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3 text-xs transition hover:border-[var(--accent)]"
                    >
                      <div>
                        <div className="font-bold">
                          {m.first_name} {m.last_name}
                        </div>
                        <div className="text-[11px] text-[var(--text-muted)]">
                          {m.job_title || "Stakeholder"} · {m.email}
                        </div>
                      </div>
                      <div className="text-right">
                        <div className="font-mono font-bold">${(m.deal_value_usd / 1000).toFixed(0)}k</div>
                        <span className="rounded bg-[var(--accent-soft)] px-1.5 py-0.5 text-[10px] font-semibold uppercase text-[var(--accent)]">
                          {m.priority}
                        </span>
                      </div>
                    </Link>
                  ))}
                  {activeDetail.committee.length === 0 && (
                    <p className="py-8 text-center text-xs text-[var(--text-muted)]">
                      No leads linked yet. Leads with domain @{activeDetail.account.domain || "company.com"} auto-link here!
                    </p>
                  )}
                </div>
              </div>
            ) : (
              <div className="py-16 text-center text-xs text-[var(--text-muted)]">
                Select an account on the left to inspect its multi-threaded buying committee.
              </div>
            )}
          </section>
        </div>
      </div>

      {createOpen && (
        <div className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs" onClick={() => setCreateOpen(false)}>
          <div className="w-full max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-2xl" onClick={(e) => e.stopPropagation()}>
            <div className="flex items-center justify-between pb-3">
              <h2 className="text-base font-bold">Add Strategic Enterprise Account</h2>
              <button type="button" onClick={() => setCreateOpen(false)}>
                <X className="h-4 w-4 text-[var(--text-muted)]" />
              </button>
            </div>
            <form
              onSubmit={(e) => {
                e.preventDefault();
                createMutation.mutate(form);
              }}
              className="space-y-3"
            >
              <input
                required
                placeholder="Account Name (e.g. NVIDIA Corporation)"
                value={form.name}
                onChange={(e) => setForm({ ...form, name: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <input
                placeholder="Corporate Domain (e.g. nvidia.com)"
                value={form.domain}
                onChange={(e) => setForm({ ...form, domain: e.target.value })}
                className="lp-input w-full px-3 py-2 text-sm"
              />
              <div className="grid grid-cols-2 gap-2">
                <input
                  placeholder="Industry"
                  value={form.industry}
                  onChange={(e) => setForm({ ...form, industry: e.target.value })}
                  className="lp-input px-3 py-2 text-sm"
                />
                <input
                  type="number"
                  placeholder="ARR ($ USD)"
                  value={form.arr_usd}
                  onChange={(e) => setForm({ ...form, arr_usd: Number(e.target.value) })}
                  className="lp-input px-3 py-2 text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-2">
                <select
                  value={form.tier}
                  onChange={(e) => setForm({ ...form, tier: e.target.value })}
                  className="lp-input px-3 py-2 text-sm"
                >
                  <option value="strategic">Strategic</option>
                  <option value="enterprise">Enterprise</option>
                  <option value="midmarket">Mid-Market</option>
                </select>
                <input
                  placeholder="Territory (e.g. NA-West)"
                  value={form.territory}
                  onChange={(e) => setForm({ ...form, territory: e.target.value })}
                  className="lp-input px-3 py-2 text-sm"
                />
              </div>
              <button type="submit" disabled={createMutation.isPending} className="lp-btn-primary w-full py-2.5 text-xs">
                {createMutation.isPending ? "Creating..." : "Create Account"}
              </button>
            </form>
          </div>
        </div>
      )}
    </AppShell>
  );
}
