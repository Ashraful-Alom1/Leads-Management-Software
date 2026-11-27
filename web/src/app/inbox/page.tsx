"use client";

import Link from "next/link";
import { useMemo, useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Mail, MessageCircle, Search, Send, Sparkles, ExternalLink } from "lucide-react";
import { AppShell } from "@/components/AppShell";
import { api } from "@/lib/api";
import { useToast } from "@/components/ui/Toast";

export default function InboxPage() {
  const qc = useQueryClient();
  const { toast } = useToast();
  const [channel, setChannel] = useState<"all" | "email" | "whatsapp">("all");
  const [search, setSearch] = useState("");
  const [selectedLeadId, setSelectedLeadId] = useState<string | null>(null);
  const [replyChannel, setReplyChannel] = useState<"email" | "whatsapp">("email");
  const [subject, setSubject] = useState("");
  const [body, setBody] = useState("");
  const [aiDecisionId, setAiDecisionId] = useState<string | undefined>(undefined);

  const inboxQuery = useQuery({ queryKey: ["inbox"], queryFn: api.listInbox });
  const leadsQuery = useQuery({ queryKey: ["leads", "inbox"], queryFn: () => api.listLeads({ limit: 50 }) });

  const messages = inboxQuery.data?.items ?? [];

  // Build threads grouped by lead_id, falling back to leads when inbox is empty so rep can start conversations
  const threads = useMemo(() => {
    const map = new Map<
      string,
      {
        lead_id: string;
        lead_name: string;
        lead_email: string;
        lead_phone: string;
        company: string;
        latestAt: string;
        preview: string;
        type: "email" | "whatsapp";
        items: typeof messages;
      }
    >();

    messages.forEach((m) => {
      if (channel !== "all" && m.type !== channel) return;
      const existing = map.get(m.lead_id);
      if (!existing) {
        map.set(m.lead_id, {
          lead_id: m.lead_id,
          lead_name: m.lead_name,
          lead_email: m.lead_email,
          lead_phone: m.lead_phone,
          company: m.company,
          latestAt: m.occurred_at,
          preview: m.subject || m.body,
          type: m.type,
          items: [m],
        });
      } else {
        existing.items.push(m);
      }
    });

    if (map.size === 0 && channel === "all") {
      (leadsQuery.data?.items ?? []).slice(0, 10).forEach((l) => {
        map.set(l.id, {
          lead_id: l.id,
          lead_name: `${l.first_name} ${l.last_name}`.trim(),
          lead_email: l.email,
          lead_phone: l.phone,
          company: l.company,
          latestAt: l.updated_at,
          preview: "Start an outreach thread with this lead",
          type: "email",
          items: [],
        });
      });
    }

    return Array.from(map.values()).filter((t) => {
      if (!search.trim()) return true;
      const q = search.toLowerCase();
      return (
        t.lead_name.toLowerCase().includes(q) ||
        t.company.toLowerCase().includes(q) ||
        t.lead_email.toLowerCase().includes(q)
      );
    });
  }, [messages, leadsQuery.data, channel, search]);

  const activeThread = threads.find((t) => t.lead_id === selectedLeadId) ?? threads[0] ?? null;

  const draftMutation = useMutation({
    mutationFn: () =>
      api.draftEmail({
        lead_id: activeThread!.lead_id,
        intent: "Follow up concisely and ask for a 15-minute discovery call",
        tone: "warm",
      }),
    onSuccess: (res) => {
      setSubject(res.subject);
      setBody(res.body);
      setAiDecisionId(res.decision_id);
      toast("AI draft generated for review", { description: "Edit or approve before sending.", kind: "info" });
    },
    onError: (err: Error) => toast("Failed to draft reply", { description: err.message, kind: "error" }),
  });

  const sendMutation = useMutation({
    mutationFn: async () => {
      if (!activeThread) return;
      await api.createActivity({
        lead_id: activeThread.lead_id,
        type: replyChannel,
        direction: "outbound",
        subject: replyChannel === "email" ? subject || "Follow-up from LeadPulse" : "WhatsApp outreach",
        body,
        outcome: "sent",
        ai_decision_id: aiDecisionId,
      });
      if (aiDecisionId) {
        await api.submitAIFeedback(aiDecisionId, "accepted", 1);
      }
    },
    onSuccess: () => {
      setSubject("");
      setBody("");
      setAiDecisionId(undefined);
      toast("Message logged & sent", { kind: "success" });
      qc.invalidateQueries({ queryKey: ["inbox"] });
      qc.invalidateQueries({ queryKey: ["leads"] });
    },
    onError: (err: Error) => toast("Failed to send message", { description: err.message, kind: "error" }),
  });

  return (
    <AppShell>
      <div className="space-y-4">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div>
            <h1 className="text-2xl font-bold tracking-tight">Omnichannel Inbox</h1>
            <p className="mt-0.5 text-sm text-[var(--text-muted)]">
              Email and WhatsApp threads per lead, with human-approved AI drafting.
            </p>
          </div>
          <div className="flex gap-1.5 rounded-xl border border-[var(--border)] bg-[var(--surface)] p-1">
            {(["all", "email", "whatsapp"] as const).map((c) => (
              <button
                key={c}
                type="button"
                onClick={() => setChannel(c)}
                className={`rounded-lg px-3 py-1.5 text-xs font-semibold capitalize transition ${
                  channel === c ? "bg-[var(--accent)] text-white" : "text-[var(--text-muted)] hover:text-[var(--text)]"
                }`}
              >
                {c}
              </button>
            ))}
          </div>
        </div>

        <div className="lp-card grid min-h-[580px] overflow-hidden lg:grid-cols-12">
          {/* Left Thread List */}
          <div className="border-b border-[var(--border)] lg:col-span-4 lg:border-b-0 lg:border-r">
            <div className="border-b border-[var(--border)] p-3">
              <div className="flex items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] px-3 py-2">
                <Search className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                <input
                  value={search}
                  onChange={(e) => setSearch(e.target.value)}
                  placeholder="Filter conversations..."
                  className="w-full bg-transparent text-xs outline-none"
                />
              </div>
            </div>
            <div className="max-h-[520px] divide-y divide-[var(--border)] overflow-y-auto">
              {threads.map((t) => {
                const selected = activeThread?.lead_id === t.lead_id;
                return (
                  <button
                    key={t.lead_id}
                    type="button"
                    onClick={() => setSelectedLeadId(t.lead_id)}
                    className={`flex w-full items-start gap-3 px-4 py-3.5 text-left transition ${
                      selected ? "bg-[var(--accent-soft)]" : "hover:bg-[var(--surface-muted)]/50"
                    }`}
                  >
                    <span
                      className={`mt-0.5 rounded-lg p-2 ${
                        t.type === "whatsapp"
                          ? "bg-emerald-500/15 text-emerald-600 dark:text-emerald-400"
                          : "bg-blue-500/15 text-blue-600 dark:text-blue-400"
                      }`}
                    >
                      {t.type === "whatsapp" ? <MessageCircle className="h-4 w-4" /> : <Mail className="h-4 w-4" />}
                    </span>
                    <div className="min-w-0 flex-1">
                      <div className="flex items-center justify-between gap-2">
                        <span className="truncate text-sm font-bold">{t.lead_name}</span>
                        <span className="shrink-0 text-[10px] text-[var(--text-muted)]">
                          {new Date(t.latestAt).toLocaleDateString()}
                        </span>
                      </div>
                      <div className="text-[11px] font-medium text-[var(--text-muted)]">{t.company || t.lead_email}</div>
                      <div className="mt-1 truncate text-xs text-[var(--text-secondary)]">{t.preview}</div>
                    </div>
                  </button>
                );
              })}
              {threads.length === 0 && (
                <div className="px-4 py-16 text-center text-xs text-[var(--text-muted)]">
                  No matching email or WhatsApp conversations yet.
                </div>
              )}
            </div>
          </div>

          {/* Right Conversation Pane */}
          <div className="flex flex-col justify-between lg:col-span-8">
            {activeThread ? (
              <>
                <div className="flex flex-wrap items-center justify-between gap-2 border-b border-[var(--border)] px-5 py-3.5">
                  <div>
                    <div className="text-sm font-bold">{activeThread.lead_name}</div>
                    <div className="text-xs text-[var(--text-muted)]">
                      {activeThread.lead_email || activeThread.lead_phone || "No contact channel"} ·{" "}
                      {activeThread.company || "Independent"}
                    </div>
                  </div>
                  <Link
                    href={`/leads/${activeThread.lead_id}`}
                    className="inline-flex items-center gap-1 rounded-lg border border-[var(--border)] px-3 py-1.5 text-xs font-semibold hover:bg-[var(--surface-muted)]"
                  >
                    Open Lead Profile
                    <ExternalLink className="h-3.5 w-3.5" />
                  </Link>
                </div>

                <div className="flex-1 space-y-3 overflow-y-auto bg-[var(--bg)]/40 p-5">
                  {activeThread.items.map((msg) => {
                    const outbound = msg.direction !== "inbound";
                    return (
                      <div key={msg.id} className={`flex ${outbound ? "justify-end" : "justify-start"}`}>
                        <div
                          className={`max-w-lg rounded-2xl border px-4 py-3 text-xs shadow-xs ${
                            outbound
                              ? "border-blue-500/20 bg-[var(--accent)] text-white"
                              : "border-[var(--border)] bg-[var(--surface)] text-[var(--text)]"
                          }`}
                        >
                          <div className="mb-1 flex items-center justify-between gap-4 opacity-80">
                            <span className="font-semibold uppercase">{msg.type}</span>
                            <span>{new Date(msg.occurred_at).toLocaleString()}</span>
                          </div>
                          {msg.subject && <div className="mb-1 font-bold">{msg.subject}</div>}
                          <p className="whitespace-pre-wrap leading-relaxed">{msg.body || "(no body)"}</p>
                        </div>
                      </div>
                    );
                  })}
                  {activeThread.items.length === 0 && (
                    <div className="py-16 text-center text-xs text-[var(--text-muted)]">
                      No messages exchanged with {activeThread.lead_name} yet. Draft one below.
                    </div>
                  )}
                </div>

                <form
                  onSubmit={(e) => {
                    e.preventDefault();
                    if (!body.trim()) return;
                    sendMutation.mutate();
                  }}
                  className="border-t border-[var(--border)] bg-[var(--surface)] p-4 space-y-3"
                >
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <div className="flex items-center gap-2">
                      <select
                        value={replyChannel}
                        onChange={(e) => setReplyChannel(e.target.value as "email" | "whatsapp")}
                        className="lp-input px-2.5 py-1.5 text-xs font-semibold"
                      >
                        <option value="email">Email</option>
                        <option value="whatsapp">WhatsApp</option>
                      </select>
                      {replyChannel === "email" && (
                        <input
                          value={subject}
                          onChange={(e) => setSubject(e.target.value)}
                          placeholder="Email subject..."
                          className="lp-input w-64 px-3 py-1.5 text-xs"
                        />
                      )}
                    </div>
                    <button
                      type="button"
                      disabled={draftMutation.isPending}
                      onClick={() => draftMutation.mutate()}
                      className="inline-flex items-center gap-1.5 rounded-xl bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-semibold text-[var(--accent)] hover:brightness-95"
                    >
                      <Sparkles className="h-3.5 w-3.5" />
                      {draftMutation.isPending ? "Drafting..." : "AI Draft Reply"}
                    </button>
                  </div>
                  <textarea
                    rows={3}
                    required
                    value={body}
                    onChange={(e) => setBody(e.target.value)}
                    placeholder={`Write ${replyChannel} message to ${activeThread.lead_name}...`}
                    className="lp-input w-full p-3 text-sm"
                  />
                  <div className="flex items-center justify-between">
                    <span className="text-[11px] text-[var(--text-muted)]">
                      Human approval required before outbound send. Recorded on lead timeline.
                    </span>
                    <button
                      type="submit"
                      disabled={sendMutation.isPending}
                      className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
                    >
                      <Send className="h-3.5 w-3.5" />
                      {sendMutation.isPending ? "Sending..." : `Send ${replyChannel}`}
                    </button>
                  </div>
                </form>
              </>
            ) : (
              <div className="flex flex-1 items-center justify-center p-10 text-sm text-[var(--text-muted)]">
                Select a conversation on the left to view messages and compose replies.
              </div>
            )}
          </div>
        </div>
      </div>
    </AppShell>
  );
}
