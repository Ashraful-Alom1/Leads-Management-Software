"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  Plus,
  Search,
  Upload,
  Columns3,
  Trash2,
  UserPlus,
  ArrowRightLeft,
  X,
  AlertTriangle,
} from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api, Lead } from "@/lib/api";
import { ScoreGauge } from "@/components/ui/ScoreGauge";
import { useToast } from "@/components/ui/Toast";

type SavedView = "all" | "mine" | "hot" | "sla";
type OptionalCol = "email" | "company" | "source" | "owner" | "updated";

export default function LeadsPage() {
  const qc = useQueryClient();
  const { toast } = useToast();

  const [view, setView] = useState<SavedView>("all");
  const [search, setSearch] = useState("");
  const [stageFilter, setStageFilter] = useState("");
  const [ownerFilter, setOwnerFilter] = useState("");
  const [selectedIds, setSelectedIds] = useState<string[]>([]);
  const [bulkStage, setBulkStage] = useState("");
  const [bulkOwner, setBulkOwner] = useState("");

  const [colsOpen, setColsOpen] = useState(false);
  const [visibleCols, setVisibleCols] = useState<Record<OptionalCol, boolean>>({
    email: true,
    company: true,
    source: true,
    owner: true,
    updated: true,
  });

  const [createOpen, setCreateOpen] = useState(false);
  const [importOpen, setImportOpen] = useState(false);
  const [csvText, setCsvText] = useState("first_name,last_name,email,company,source\nAda,Lovelace,ada@analytical.io,Analytical Engine,web_form");

  const [form, setForm] = useState({
    first_name: "",
    last_name: "",
    email: "",
    phone: "",
    company: "",
    job_title: "",
    deal_value_usd: 50000,
    priority: "high" as "critical" | "high" | "medium" | "low",
    territory: "NA-West",
    source: "manual",
    campaign: "",
    assign_strategy: "round_robin" as "manual" | "round_robin",
  });

  const sessionQuery = useQuery({ queryKey: ["session"], queryFn: api.createSession });
  const leadsQuery = useQuery({
    queryKey: ["leads", search, stageFilter, ownerFilter, view],
    queryFn: () =>
      api.listLeads({
        search: search || undefined,
        stage: stageFilter || undefined,
        owner: view === "mine" ? sessionQuery.data?.user.id : ownerFilter || undefined,
        score_gt: view === "hot" ? 70 : undefined,
        limit: 100,
      }),
  });
  const pipelinesQuery = useQuery({ queryKey: ["pipelines"], queryFn: api.listPipelines });
  const usersQuery = useQuery({ queryKey: ["users"], queryFn: api.listUsers });

  const stages = useMemo(
    () => (pipelinesQuery.data?.items ?? []).flatMap((p) => p.stages),
    [pipelinesQuery.data]
  );
  const stageMap = useMemo(() => new Map(stages.map((s) => [s.id, s.name])), [stages]);
  const userMap = useMemo(
    () => new Map((usersQuery.data?.items ?? []).map((u) => [u.id, u.full_name || u.email])),
    [usersQuery.data]
  );

  const rawItems = leadsQuery.data?.items ?? [];
  const items = useMemo(() => {
    if (view === "sla") {
      return rawItems.filter((l) => !l.first_response_at);
    }
    return rawItems;
  }, [rawItems, view]);

  const parsedCsv = useMemo(() => {
    const lines = csvText
      .split(/\r?\n/)
      .map((l) => l.trim())
      .filter(Boolean);
    if (lines.length < 2) return [];
    const headers = lines[0].split(",").map((h) => h.trim().toLowerCase());
    return lines.slice(1).map((line) => {
      const cells = line.split(",").map((c) => c.trim());
      const obj: Record<string, string> = {};
      headers.forEach((h, i) => {
        obj[h] = cells[i] ?? "";
      });
      return {
        first_name: obj.first_name || "Unknown",
        last_name: obj.last_name || "",
        email: obj.email || "",
        phone: obj.phone || "",
        company: obj.company || "",
        source: obj.source || "csv_import",
      };
    });
  }, [csvText]);

  const createMutation = useMutation({
    mutationFn: api.createLead,
    onSuccess: (created) => {
      setCreateOpen(false);
      setForm({
        first_name: "",
        last_name: "",
        email: "",
        phone: "",
        company: "",
        job_title: "",
        deal_value_usd: 50000,
        priority: "high",
        territory: "NA-West",
        source: "manual",
        campaign: "",
        assign_strategy: "round_robin",
      });
      toast("Lead created", { description: `${created.first_name} ${created.last_name} added.`, kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Could not create lead", { description: err.message, kind: "error" }),
  });

  const importMutation = useMutation({
    mutationFn: api.importLeads,
    onSuccess: (res) => {
      setImportOpen(false);
      toast(`Imported ${res.created_count} leads`, {
        description: res.duplicate_warnings > 0 ? `${res.duplicate_warnings} potential duplicates flagged.` : undefined,
        kind: "success",
      });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Import failed", { description: err.message, kind: "error" }),
  });

  const inlineStageMutation = useMutation({
    mutationFn: ({ lead, stage_id }: { lead: Lead; stage_id: string }) =>
      api.updateLead(lead.id, { version: lead.version, stage_id }),
    onSuccess: () => {
      toast("Stage updated", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Stage update failed", { description: err.message, kind: "error" }),
  });

  const bulkMutation = useMutation({
    mutationFn: api.bulkLeadAction,
    onSuccess: (res) => {
      setSelectedIds([]);
      setBulkStage("");
      setBulkOwner("");
      toast(`Updated ${res.affected} lead(s)`, { kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Bulk action failed", { description: err.message, kind: "error" }),
  });

  const allSelected = items.length > 0 && selectedIds.length === items.length;
  const toggleAll = () => {
    setSelectedIds(allSelected ? [] : items.map((l) => l.id));
  };
  const toggleOne = (id: string) => {
    setSelectedIds((prev) => (prev.includes(id) ? prev.filter((x) => x !== id) : [...prev, id]));
  };

  return (
    <AppShell>
      <div className="space-y-5">
        {/* Header */}
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Leads</h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              Filter, bulk-manage, import, and prioritize qualified prospects across your funnel.
            </p>
          </div>
          <div className="flex flex-wrap items-center gap-2">
            <button
              type="button"
              onClick={() => setImportOpen(true)}
              className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-3.5 py-2 text-xs font-semibold transition hover:bg-[var(--surface-muted)]"
            >
              <Upload className="h-3.5 w-3.5 text-[var(--accent)]" />
              Import CSV
            </button>
            <button
              type="button"
              onClick={() => setCreateOpen(true)}
              className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
            >
              <Plus className="h-3.5 w-3.5" />
              New Lead
            </button>
          </div>
        </div>

        {/* Saved View Tabs + Toolbar */}
        <div className="lp-card p-4 space-y-3">
          <div className="flex flex-wrap items-center justify-between gap-3 border-b border-[var(--border)] pb-3">
            <div className="flex flex-wrap gap-1.5">
              {(
                [
                  { id: "all", label: "All Leads" },
                  { id: "mine", label: "My Leads" },
                  { id: "hot", label: "High Intent (70+)" },
                  { id: "sla", label: "Awaiting First Response" },
                ] as const
              ).map((t) => (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setView(t.id)}
                  className={`rounded-lg px-3 py-1.5 text-xs font-semibold transition ${
                    view === t.id
                      ? "bg-[var(--accent)] text-white"
                      : "text-[var(--text-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
                  }`}
                >
                  {t.label}
                </button>
              ))}
            </div>

            <div className="relative">
              <button
                type="button"
                onClick={() => setColsOpen((v) => !v)}
                className="inline-flex items-center gap-1.5 rounded-lg border border-[var(--border)] px-3 py-1.5 text-xs font-semibold hover:bg-[var(--surface-muted)]"
              >
                <Columns3 className="h-3.5 w-3.5" />
                Columns
              </button>
              {colsOpen && (
                <div className="absolute right-0 z-20 mt-2 w-48 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-2 shadow-xl">
                  {(Object.keys(visibleCols) as OptionalCol[]).map((c) => (
                    <label key={c} className="flex cursor-pointer items-center gap-2 rounded-lg px-2 py-1.5 text-xs capitalize hover:bg-[var(--surface-muted)]">
                      <input
                        type="checkbox"
                        checked={visibleCols[c]}
                        onChange={() => setVisibleCols((prev) => ({ ...prev, [c]: !prev[c] }))}
                      />
                      {c}
                    </label>
                  ))}
                </div>
              )}
            </div>
          </div>

          <div className="flex flex-wrap items-center gap-2.5">
            <div className="flex min-w-[240px] flex-1 items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] px-3 py-2">
              <Search className="h-4 w-4 text-[var(--text-muted)]" />
              <input
                value={search}
                onChange={(e) => setSearch(e.target.value)}
                placeholder="Search by name, company, email, phone..."
                className="w-full bg-transparent text-xs outline-none"
              />
            </div>

            <select
              value={stageFilter}
              onChange={(e) => setStageFilter(e.target.value)}
              className="lp-input px-3 py-2 text-xs"
            >
              <option value="">All stages</option>
              {stages.map((s) => (
                <option key={s.id} value={s.id}>
                  {s.name}
                </option>
              ))}
            </select>

            <select
              value={ownerFilter}
              onChange={(e) => setOwnerFilter(e.target.value)}
              className="lp-input px-3 py-2 text-xs"
            >
              <option value="">All owners</option>
              {(usersQuery.data?.items ?? []).map((u) => (
                <option key={u.id} value={u.id}>
                  {u.full_name || u.email}
                </option>
              ))}
            </select>
          </div>
        </div>

        {/* Bulk Action Bar */}
        {selectedIds.length > 0 && (
          <div className="flex flex-wrap items-center justify-between gap-3 rounded-2xl border border-[var(--accent)]/40 bg-[var(--accent-soft)] px-4 py-3 text-xs">
            <div className="font-bold text-[var(--accent)]">{selectedIds.length} lead(s) selected</div>
            <div className="flex flex-wrap items-center gap-2">
              <div className="flex items-center gap-1">
                <select
                  value={bulkStage}
                  onChange={(e) => setBulkStage(e.target.value)}
                  className="lp-input px-2.5 py-1.5 text-xs"
                >
                  <option value="">Move to stage...</option>
                  {stages.map((s) => (
                    <option key={s.id} value={s.id}>
                      {s.name}
                    </option>
                  ))}
                </select>
                {bulkStage && (
                  <button
                    type="button"
                    onClick={() => bulkMutation.mutate({ ids: selectedIds, action: "stage", stage_id: bulkStage })}
                    className="lp-btn-primary inline-flex items-center gap-1 px-2.5 py-1.5 text-xs"
                  >
                    <ArrowRightLeft className="h-3 w-3" /> Apply
                  </button>
                )}
              </div>

              <div className="flex items-center gap-1">
                <select
                  value={bulkOwner}
                  onChange={(e) => setBulkOwner(e.target.value)}
                  className="lp-input px-2.5 py-1.5 text-xs"
                >
                  <option value="">Reassign owner...</option>
                  {(usersQuery.data?.items ?? []).map((u) => (
                    <option key={u.id} value={u.id}>
                      {u.full_name || u.email}
                    </option>
                  ))}
                </select>
                {bulkOwner && (
                  <button
                    type="button"
                    onClick={() => bulkMutation.mutate({ ids: selectedIds, action: "assign", owner_id: bulkOwner })}
                    className="lp-btn-primary inline-flex items-center gap-1 px-2.5 py-1.5 text-xs"
                  >
                    <UserPlus className="h-3 w-3" /> Apply
                  </button>
                )}
              </div>

              <button
                type="button"
                onClick={() => bulkMutation.mutate({ ids: selectedIds, action: "delete" })}
                className="inline-flex items-center gap-1 rounded-lg bg-rose-600 px-3 py-1.5 font-semibold text-white hover:bg-rose-700"
              >
                <Trash2 className="h-3.5 w-3.5" /> Delete
              </button>
            </div>
          </div>
        )}

        {/* Table */}
        <div className="lp-card overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full text-left text-sm">
              <thead className="border-b border-[var(--border)] bg-[var(--surface-muted)]/60 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                <tr>
                  <th className="w-10 px-4 py-3">
                    <input type="checkbox" checked={allSelected} onChange={toggleAll} aria-label="Select all" />
                  </th>
                  <th className="px-4 py-3">Lead</th>
                  {visibleCols.company && <th className="px-4 py-3">Company</th>}
                  {visibleCols.email && <th className="px-4 py-3">Contact</th>}
                  <th className="px-4 py-3">Stage</th>
                  <th className="px-4 py-3">Deal Value</th>
                  <th className="px-4 py-3">AI Score</th>
                  {visibleCols.owner && <th className="px-4 py-3">Owner</th>}
                  {visibleCols.source && <th className="px-4 py-3">Source</th>}
                  {visibleCols.updated && <th className="px-4 py-3">Updated</th>}
                </tr>
              </thead>
              <tbody className="divide-y divide-[var(--border)]">
                {items.map((l) => (
                  <tr key={l.id} className="transition hover:bg-[var(--surface-muted)]/35">
                    <td className="px-4 py-3">
                      <input
                        type="checkbox"
                        checked={selectedIds.includes(l.id)}
                        onChange={() => toggleOne(l.id)}
                        aria-label={`Select ${l.first_name}`}
                      />
                    </td>
                    <td className="px-4 py-3">
                      <Link href={`/leads/${l.id}`} className="font-bold text-[var(--text)] hover:text-[var(--accent)]">
                        {l.first_name} {l.last_name}
                      </Link>
                      {!l.first_response_at && (
                        <div className="mt-0.5 inline-flex items-center gap-1 rounded bg-[var(--warning-soft)] px-1.5 py-0.5 text-[10px] font-semibold text-[var(--warning)] ml-2">
                          <AlertTriangle className="h-2.5 w-2.5" /> No reply yet
                        </div>
                      )}
                    </td>
                    {visibleCols.company && <td className="px-4 py-3 text-xs text-[var(--text-secondary)]">{l.company || "—"}</td>}
                    {visibleCols.email && (
                      <td className="px-4 py-3 text-xs text-[var(--text-muted)]">
                        <div>{l.email || "—"}</div>
                        {l.phone && <div className="font-mono text-[11px]">{l.phone}</div>}
                      </td>
                    )}
                    <td className="px-4 py-3">
                      <select
                        value={l.stage_id}
                        onChange={(e) => inlineStageMutation.mutate({ lead: l, stage_id: e.target.value })}
                        className="lp-input px-2 py-1 text-xs font-medium"
                      >
                        {stages.map((s) => (
                          <option key={s.id} value={s.id}>
                            {s.name}
                          </option>
                        ))}
                        {!stageMap.has(l.stage_id) && <option value={l.stage_id}>Current Stage</option>}
                      </select>
                    </td>
                    <td className="px-4 py-3 font-mono text-xs font-bold">
                      {l.deal_value_usd > 0 ? `$${l.deal_value_usd.toLocaleString()}` : "—"}
                    </td>
                    <td className="px-4 py-3">
                      <ScoreGauge score={l.score} size={36} strokeWidth={3.5} />
                    </td>
                    {visibleCols.owner && (
                      <td className="px-4 py-3 text-xs text-[var(--text-secondary)]">
                        {(l.owner_id && userMap.get(l.owner_id)) || "Unassigned"}
                      </td>
                    )}
                    {visibleCols.source && (
                      <td className="px-4 py-3">
                        <span className="rounded-md bg-[var(--surface-muted)] px-2 py-0.5 text-[11px] font-medium">
                          {l.source || "manual"}
                        </span>
                      </td>
                    )}
                    {visibleCols.updated && (
                      <td className="px-4 py-3 text-xs text-[var(--text-muted)]">
                        {new Date(l.updated_at).toLocaleDateString()}
                      </td>
                    )}
                  </tr>
                ))}
                {items.length === 0 && (
                  <tr>
                    <td colSpan={10} className="px-4 py-14 text-center text-sm text-[var(--text-muted)]">
                      No leads match your current filter. Click &quot;New Lead&quot; or clear filters to get started.
                    </td>
                  </tr>
                )}
              </tbody>
            </table>
          </div>
        </div>
      </div>

      {/* Slide-over Create Lead Drawer */}
      {createOpen && (
        <div className="fixed inset-0 z-50 flex justify-end bg-black/50 backdrop-blur-xs" onClick={() => setCreateOpen(false)}>
          <div
            className="flex h-full w-full max-w-md flex-col border-l border-[var(--border)] bg-[var(--surface)] p-6 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-[var(--border)] pb-4">
              <div>
                <h2 className="text-lg font-bold">Create New Lead</h2>
                <p className="text-xs text-[var(--text-muted)]">Duplicates by email/phone are flagged automatically.</p>
              </div>
              <button
                type="button"
                onClick={() => setCreateOpen(false)}
                className="rounded-lg p-1.5 text-[var(--text-muted)] hover:bg-[var(--surface-muted)]"
              >
                <X className="h-4 w-4" />
              </button>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                createMutation.mutate(form);
              }}
              className="mt-5 flex-1 space-y-4 overflow-y-auto pr-1"
            >
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="mb-1 block text-xs font-semibold">First Name *</label>
                  <input
                    required
                    value={form.first_name}
                    onChange={(e) => setForm({ ...form, first_name: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Last Name</label>
                  <input
                    value={form.last_name}
                    onChange={(e) => setForm({ ...form, last_name: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold">Work Email</label>
                <input
                  type="email"
                  value={form.email}
                  onChange={(e) => setForm({ ...form, email: e.target.value })}
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold">Phone</label>
                <input
                  value={form.phone}
                  onChange={(e) => setForm({ ...form, phone: e.target.value })}
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="mb-1 block text-xs font-semibold">Company</label>
                  <input
                    value={form.company}
                    onChange={(e) => setForm({ ...form, company: e.target.value })}
                    placeholder="NVIDIA, Microsoft..."
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Job Title</label>
                  <input
                    value={form.job_title}
                    onChange={(e) => setForm({ ...form, job_title: e.target.value })}
                    placeholder="VP Engineering"
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
              </div>
              <div className="grid grid-cols-3 gap-2">
                <div>
                  <label className="mb-1 block text-xs font-semibold">Deal ($ USD)</label>
                  <input
                    type="number"
                    value={form.deal_value_usd}
                    onChange={(e) => setForm({ ...form, deal_value_usd: Number(e.target.value) })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Priority</label>
                  <select
                    value={form.priority}
                    onChange={(e) => setForm({ ...form, priority: e.target.value as "critical" | "high" | "medium" | "low" })}
                    className="lp-input w-full px-2 py-2 text-sm"
                  >
                    <option value="critical">Critical</option>
                    <option value="high">High</option>
                    <option value="medium">Medium</option>
                    <option value="low">Low</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Territory</label>
                  <input
                    value={form.territory}
                    onChange={(e) => setForm({ ...form, territory: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  />
                </div>
              </div>
              <div className="grid grid-cols-2 gap-3">
                <div>
                  <label className="mb-1 block text-xs font-semibold">Source</label>
                  <select
                    value={form.source}
                    onChange={(e) => setForm({ ...form, source: e.target.value })}
                    className="lp-input w-full px-3 py-2 text-sm"
                  >
                    <option value="manual">Manual</option>
                    <option value="web_form">Web Form</option>
                    <option value="referral">Referral</option>
                    <option value="outbound">Outbound</option>
                    <option value="event">Event</option>
                  </select>
                </div>
                <div>
                  <label className="mb-1 block text-xs font-semibold">Routing</label>
                  <select
                    value={form.assign_strategy}
                    onChange={(e) =>
                      setForm({ ...form, assign_strategy: e.target.value as "manual" | "round_robin" })
                    }
                    className="lp-input w-full px-3 py-2 text-sm"
                  >
                    <option value="round_robin">Round Robin</option>
                    <option value="manual">Assign to me</option>
                  </select>
                </div>
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold">Campaign</label>
                <input
                  value={form.campaign}
                  onChange={(e) => setForm({ ...form, campaign: e.target.value })}
                  placeholder="Q4 Enterprise Inbound"
                  className="lp-input w-full px-3 py-2 text-sm"
                />
              </div>

              <div className="flex justify-end gap-2 border-t border-[var(--border)] pt-4">
                <button
                  type="button"
                  onClick={() => setCreateOpen(false)}
                  className="rounded-xl border border-[var(--border)] px-4 py-2 text-xs font-semibold"
                >
                  Cancel
                </button>
                <button type="submit" disabled={createMutation.isPending} className="lp-btn-primary px-5 py-2 text-xs">
                  {createMutation.isPending ? "Creating..." : "Create Lead"}
                </button>
              </div>
            </form>
          </div>
        </div>
      )}

      {/* CSV Import Preview Modal */}
      {importOpen && (
        <div
          className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
          onClick={() => setImportOpen(false)}
        >
          <div
            className="w-full max-w-2xl rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-6 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-[var(--border)] pb-3">
              <div>
                <h2 className="text-lg font-bold">CSV Lead Import</h2>
                <p className="text-xs text-[var(--text-muted)]">
                  Paste CSV rows below (up to 500 leads per batch). Leads are routed via tenant Round-Robin.
                </p>
              </div>
              <button type="button" onClick={() => setImportOpen(false)} className="rounded-lg p-1 text-[var(--text-muted)]">
                <X className="h-4 w-4" />
              </button>
            </div>

            <textarea
              rows={6}
              value={csvText}
              onChange={(e) => setCsvText(e.target.value)}
              className="lp-input mt-4 w-full p-3 font-mono text-xs"
            />

            <div className="mt-4">
              <div className="mb-2 text-xs font-semibold text-[var(--text-secondary)]">
                Live Preview ({parsedCsv.length} row{parsedCsv.length === 1 ? "" : "s"} parsed)
              </div>
              <div className="max-h-40 overflow-auto rounded-xl border border-[var(--border)]">
                <table className="w-full text-left text-xs">
                  <thead className="bg-[var(--surface-muted)] text-[10px] uppercase">
                    <tr>
                      <th className="px-3 py-1.5">Name</th>
                      <th className="px-3 py-1.5">Email</th>
                      <th className="px-3 py-1.5">Company</th>
                      <th className="px-3 py-1.5">Source</th>
                    </tr>
                  </thead>
                  <tbody className="divide-y divide-[var(--border)]">
                    {parsedCsv.slice(0, 6).map((r, idx) => (
                      <tr key={idx}>
                        <td className="px-3 py-1.5 font-medium">
                          {r.first_name} {r.last_name}
                        </td>
                        <td className="px-3 py-1.5">{r.email || "—"}</td>
                        <td className="px-3 py-1.5">{r.company || "—"}</td>
                        <td className="px-3 py-1.5">{r.source}</td>
                      </tr>
                    ))}
                  </tbody>
                </table>
              </div>
            </div>

            <div className="mt-5 flex justify-end gap-2">
              <button
                type="button"
                onClick={() => setImportOpen(false)}
                className="rounded-xl border border-[var(--border)] px-4 py-2 text-xs font-semibold"
              >
                Cancel
              </button>
              <button
                type="button"
                disabled={parsedCsv.length === 0 || importMutation.isPending}
                onClick={() => importMutation.mutate(parsedCsv)}
                className="lp-btn-primary px-5 py-2 text-xs"
              >
                {importMutation.isPending ? "Importing..." : `Import ${parsedCsv.length} Lead(s)`}
              </button>
            </div>
          </div>
        </div>
      )}
    </AppShell>
  );
}
