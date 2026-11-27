"use client";

import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useRef, useState } from "react";
import { onAuthStateChanged } from "firebase/auth";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import {
  LayoutDashboard,
  Inbox,
  CalendarCheck,
  Users,
  Building2,
  Kanban,
  BarChart3,
  Bot,
  Settings,
  ShieldCheck,
  Sun,
  Moon,
  Search,
  LogOut,
  Bell,
  Menu,
  X,
  HelpCircle,
  Sparkles,
  Check,
  ChevronRight,
  RefreshCw,
  Send,
  AlertCircle,
} from "lucide-react";
import { getFirebaseAuth, logoutFirebase } from "@/lib/firebase";
import { api, AgentRun } from "@/lib/api";
import { trackEvent } from "@/lib/tracking";
import { ShortcutModal } from "@/components/ui/ShortcutModal";
import { useToast } from "@/components/ui/Toast";

const NAV_GROUPS = [
  {
    label: "Workspace",
    items: [
      { href: "/", label: "My Day", icon: LayoutDashboard, key: "D" },
      { href: "/inbox", label: "Inbox", icon: Inbox, key: "I" },
      { href: "/tasks", label: "Tasks & Calendar", icon: CalendarCheck, key: "T" },
    ],
  },
  {
    label: "Revenue CRM",
    items: [
      { href: "/leads", label: "Leads", icon: Users, key: "L" },
      { href: "/accounts", label: "Accounts (ABM)", icon: Building2, key: "A" },
      { href: "/pipeline", label: "Pipeline", icon: Kanban, key: "P" },
      { href: "/reports", label: "Reports", icon: BarChart3, key: "R" },
    ],
  },
  {
    label: "AI & Engineering Ops",
    items: [
      { href: "/agent", label: "PulseAgent OS", icon: Bot, key: "O" },
      { href: "/settings", label: "Settings", icon: Settings, key: "S" },
      { href: "/profile", label: "My Tracking Data", icon: ShieldCheck, key: "M" },
    ],
  },
];

const FLAT_NAV = NAV_GROUPS.flatMap((g) => g.items);

export function AppShell({ children }: { children: React.ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const qc = useQueryClient();
  const { toast } = useToast();
  const [ready, setReady] = useState(false);
  const [authed, setAuthed] = useState(false);
  const [fbEmail, setFbEmail] = useState<string | null>(null);
  const [dark, setDark] = useState(false);
  const [mobileOpen, setMobileOpen] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [cmdSearch, setCmdSearch] = useState("");
  const [notifOpen, setNotifOpen] = useState(false);
  const [helpOpen, setHelpOpen] = useState(false);
  const [agentOpen, setAgentOpen] = useState(false);
  const [agentPrompt, setAgentPrompt] = useState("");
  const [lastAgentRun, setLastAgentRun] = useState<AgentRun | null>(null);
  const gPrefixRef = useRef<number>(0);

  useEffect(() => {
    const saved = typeof window !== "undefined" ? localStorage.getItem("lp_theme") : null;
    if (saved === "dark") {
      document.documentElement.classList.add("dark");
      setDark(true);
    }
  }, []);

  useEffect(() => {
    const auth = getFirebaseAuth();
    return onAuthStateChanged(auth, (user) => {
      setAuthed(!!user);
      setFbEmail(user?.email ?? null);
      setReady(true);
      if (!user && pathname !== "/login") {
        router.replace("/login");
      }
    });
  }, [pathname, router]);

  const sessionQuery = useQuery({
    queryKey: ["session"],
    queryFn: api.createSession,
    enabled: authed && pathname !== "/login",
    retry: 1,
  });

  useEffect(() => {
    if (authed && pathname !== "/login" && sessionQuery.isSuccess) {
      trackEvent("page.view", { path: pathname });
    }
    setMobileOpen(false);
  }, [authed, pathname, sessionQuery.isSuccess]);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      const target = e.target as HTMLElement | null;
      const inInput = target && ["INPUT", "TEXTAREA", "SELECT"].includes(target.tagName);

      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setCmdOpen((v) => !v);
        return;
      }
      if (e.key === "Escape") {
        setCmdOpen(false);
        setNotifOpen(false);
        setHelpOpen(false);
        setMobileOpen(false);
        setAgentOpen(false);
        return;
      }
      if (inInput) return;

      if (e.key === "?") {
        e.preventDefault();
        setHelpOpen((v) => !v);
        return;
      }
      const lower = e.key.toLowerCase();
      if (lower === "g") {
        gPrefixRef.current = Date.now();
        return;
      }
      if (Date.now() - gPrefixRef.current < 900) {
        gPrefixRef.current = 0;
        const map: Record<string, string> = {
          d: "/",
          i: "/inbox",
          t: "/tasks",
          l: "/leads",
          a: "/accounts",
          p: "/pipeline",
          r: "/reports",
          o: "/agent",
          s: "/settings",
          m: "/profile",
        };
        if (map[lower]) {
          e.preventDefault();
          router.push(map[lower]);
        }
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [router]);

  const toggleTheme = () => {
    setDark((prev) => {
      const next = !prev;
      document.documentElement.classList.toggle("dark", next);
      localStorage.setItem("lp_theme", next ? "dark" : "light");
      return next;
    });
  };

  const notifQuery = useQuery({
    queryKey: ["notifications"],
    queryFn: api.listNotifications,
    enabled: authed && pathname !== "/login" && sessionQuery.isSuccess,
    refetchInterval: 30_000,
  });

  const cmdLeadsQuery = useQuery({
    queryKey: ["cmd-leads", cmdSearch],
    queryFn: () => api.listLeads({ search: cmdSearch || undefined, limit: 6 }),
    enabled: cmdOpen && authed && sessionQuery.isSuccess,
  });

  const markReadMutation = useMutation({
    mutationFn: api.markNotificationRead,
    onSuccess: () => qc.invalidateQueries({ queryKey: ["notifications"] }),
  });

  const agentChatMutation = useMutation({
    mutationFn: (prompt: string) => api.chatAgent(prompt, true),
    onSuccess: (run) => {
      setAgentPrompt("");
      setLastAgentRun(run);
      toast("PulseAgent completed task", { description: run.summary, kind: "success" });
      qc.invalidateQueries({ queryKey: ["leads"] });
      qc.invalidateQueries({ queryKey: ["tasks"] });
      qc.invalidateQueries({ queryKey: ["agent-runs"] });
    },
    onError: (err: Error) => toast("PulseAgent error", { description: err.message, kind: "error" }),
  });

  if (pathname === "/login") {
    return <>{children}</>;
  }

  if (!ready || (!authed && pathname !== "/login")) {
    return (
      <div className="flex min-h-screen items-center justify-center bg-[var(--bg)]">
        <div className="flex items-center gap-3 rounded-xl border border-[var(--border)] bg-[var(--surface)] px-5 py-3 text-sm font-medium shadow-sm">
          <span className="h-2.5 w-2.5 animate-ping rounded-full bg-[var(--accent)]" />
          <span>Verifying secure workspace session...</span>
        </div>
      </div>
    );
  }

  const user = sessionQuery.data?.user;
  const needsAck = sessionQuery.data?.first_login && pathname !== "/profile";
  const notifications = notifQuery.data?.items ?? [];
  const unreadCount = notifications.filter((n) => !n.read_at).length;

  const initials = (user?.full_name || user?.email || fbEmail || "U")
    .split(/\s+/)
    .slice(0, 2)
    .map((p) => p[0]?.toUpperCase() ?? "")
    .join("");

  const activeTitle =
    FLAT_NAV.find((n) => pathname === n.href || (n.href !== "/" && pathname.startsWith(n.href)))?.label ?? "Lead Detail";

  const errMsg = sessionQuery.error instanceof Error ? sessionQuery.error.message : "";
  const isNetworkErr = errMsg.toLowerCase().includes("failed to fetch") || errMsg.toLowerCase().includes("network");

  const sidebarBody = (
    <div className="flex h-full flex-col bg-[var(--sidebar-bg)] text-[var(--sidebar-text)]">
      <div className="flex h-15 items-center justify-between border-b border-[var(--sidebar-border)] px-4">
        <Link href="/" className="flex items-center gap-2.5 font-semibold tracking-tight text-white">
          <span className="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-gradient-to-br from-blue-500 to-indigo-600 text-xs font-bold text-white shadow-md shadow-blue-950/50">
            LP
          </span>
          <div className="leading-tight">
            <div className="text-sm font-bold">LeadPulse</div>
            <div className="text-[10px] font-medium text-blue-300/80">Enterprise Revenue OS</div>
          </div>
        </Link>
        <button
          type="button"
          onClick={() => setMobileOpen(false)}
          className="rounded-lg p-1 text-slate-400 hover:text-white lg:hidden"
          aria-label="Close navigation"
        >
          <X className="h-5 w-5" />
        </button>
      </div>

      <div className="flex-1 space-y-5 overflow-y-auto px-3 py-4">
        {NAV_GROUPS.map((group) => (
          <div key={group.label}>
            <div className="mb-1.5 px-2.5 text-[10px] font-semibold uppercase tracking-widest text-[var(--sidebar-muted)]">
              {group.label}
            </div>
            <div className="space-y-0.5">
              {group.items.map((item) => {
                const Icon = item.icon;
                const active = pathname === item.href || (item.href !== "/" && pathname.startsWith(item.href));
                return (
                  <Link
                    key={item.href}
                    href={item.href}
                    className={`group flex items-center justify-between rounded-xl px-2.5 py-2 text-sm font-medium transition ${active
                      ? "bg-[var(--sidebar-active)] text-white shadow-xs"
                      : "text-[var(--sidebar-text)]/80 hover:bg-white/5 hover:text-white"
                      }`}
                  >
                    <span className="flex items-center gap-2.5">
                      <Icon className={`h-4 w-4 ${active ? "text-blue-400" : "text-slate-400 group-hover:text-slate-200"}`} />
                      {item.label}
                    </span>
                    <kbd className="hidden rounded bg-white/5 px-1.5 py-0.5 font-mono text-[10px] text-slate-400 group-hover:inline-block">
                      G {item.key}
                    </kbd>
                  </Link>
                );
              })}
            </div>
          </div>
        ))}
      </div>

      <div className="border-t border-[var(--sidebar-border)] p-3 pb-14">
        <div className="rounded-xl bg-white/5 p-3 text-xs">
          <div className="flex items-center gap-1.5 font-semibold text-white">
            <Sparkles className="h-3.5 w-3.5 text-blue-400" />
            Transparent Telemetry
          </div>
          <p className="mt-1 leading-relaxed text-[11px] text-slate-400">
            In-app CRM focus &amp; outreach logs only.{" "}
            <Link href="/profile" className="text-blue-400 underline hover:text-blue-300">
              Inspect your data
            </Link>
          </p>
        </div>
      </div>
    </div>
  );

  return (
    <div className="flex min-h-screen bg-[var(--bg)] text-[var(--text)]">
      {/* Desktop Sidebar */}
      <aside className="sticky top-0 hidden h-screen w-62 shrink-0 border-r border-[var(--sidebar-border)] lg:block">
        {sidebarBody}
      </aside>

      {/* Mobile Sidebar */}
      {mobileOpen && (
        <div className="fixed inset-0 z-50 flex lg:hidden">
          <div className="fixed inset-0 bg-black/50 backdrop-blur-xs" onClick={() => setMobileOpen(false)} />
          <aside className="relative z-10 h-full w-64 shadow-2xl">{sidebarBody}</aside>
        </div>
      )}

      {/* Main Content Column */}
      <div className="flex min-w-0 flex-1 flex-col">
        <header className="sticky top-0 z-30 border-b border-[var(--border)] bg-[var(--surface)]/95 backdrop-blur-md">
          <div className="mx-auto flex h-15 max-w-[1440px] items-center justify-between gap-3 px-4 sm:px-6">
            <div className="flex items-center gap-3">
              <button
                type="button"
                onClick={() => setMobileOpen(true)}
                aria-label="Open menu"
                className="rounded-lg border border-[var(--border)] p-2 text-[var(--text-muted)] hover:text-[var(--text)] lg:hidden"
              >
                <Menu className="h-4 w-4" />
              </button>
              <div>
                <div className="text-[11px] font-medium text-[var(--text-muted)]">LeadPulse Enterprise</div>
                <div className="text-sm font-bold tracking-tight">{activeTitle}</div>
              </div>
            </div>

            <div className="flex items-center gap-2">
              <button
                type="button"
                onClick={() => setAgentOpen(true)}
                className="inline-flex items-center gap-1.5 rounded-xl border border-blue-500/30 bg-[var(--accent-soft)] px-3 py-1.5 text-xs font-bold text-[var(--accent)] transition hover:brightness-95"
              >
                <Bot className="h-3.5 w-3.5" />
                <span className="hidden sm:inline">Ask PulseAgent</span>
              </button>

              <button
                type="button"
                onClick={() => setCmdOpen(true)}
                className="flex items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--surface-muted)]/70 px-3 py-1.5 text-xs text-[var(--text-muted)] transition hover:border-[var(--border-strong)] hover:text-[var(--text)]"
              >
                <Search className="h-3.5 w-3.5" />
                <span className="hidden md:inline">Search leads or jump...</span>
                <kbd className="hidden rounded border border-[var(--border)] bg-[var(--surface)] px-1.5 py-0.5 font-mono text-[10px] sm:inline">
                  Ctrl+K
                </kbd>
              </button>

              {/* Notifications Popover */}
              <div className="relative">
                <button
                  type="button"
                  onClick={() => setNotifOpen((v) => !v)}
                  aria-label="Notifications"
                  className="relative rounded-xl border border-[var(--border)] p-2 text-[var(--text-muted)] transition hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
                >
                  <Bell className="h-4 w-4" />
                  {unreadCount > 0 && (
                    <span className="absolute -right-1 -top-1 flex h-4 min-w-4 items-center justify-center rounded-full bg-[var(--danger)] px-1 text-[10px] font-bold text-white">
                      {unreadCount}
                    </span>
                  )}
                </button>
                {notifOpen && (
                  <div className="absolute right-0 mt-2 w-80 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-3 shadow-2xl">
                    <div className="flex items-center justify-between border-b border-[var(--border)] pb-2">
                      <span className="text-xs font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                        Notifications
                      </span>
                      <span className="text-xs text-[var(--text-muted)]">{unreadCount} unread</span>
                    </div>
                    <div className="mt-2 max-h-72 space-y-1.5 overflow-y-auto">
                      {notifications.map((n) => (
                        <div
                          key={n.id}
                          className={`rounded-xl p-2.5 text-xs transition ${n.read_at ? "bg-transparent opacity-70" : "bg-[var(--accent-soft)]"
                            }`}
                        >
                          <div className="flex items-start justify-between gap-2">
                            <span className="font-semibold text-[var(--text)]">{n.title}</span>
                            {!n.read_at && (
                              <button
                                type="button"
                                onClick={() => markReadMutation.mutate(n.id)}
                                title="Mark read"
                                className="rounded p-0.5 text-[var(--accent)] hover:bg-[var(--surface)]"
                              >
                                <Check className="h-3.5 w-3.5" />
                              </button>
                            )}
                          </div>
                          {n.body && <p className="mt-0.5 text-[var(--text-secondary)]">{n.body}</p>}
                          <div className="mt-1 text-[10px] text-[var(--text-muted)]">
                            {new Date(n.created_at).toLocaleString()}
                          </div>
                        </div>
                      ))}
                      {notifications.length === 0 && (
                        <div className="py-6 text-center text-xs text-[var(--text-muted)]">
                          You&apos;re all caught up.
                        </div>
                      )}
                    </div>
                  </div>
                )}
              </div>

              <button
                type="button"
                onClick={() => setHelpOpen(true)}
                aria-label="Keyboard shortcuts"
                className="hidden rounded-xl border border-[var(--border)] p-2 text-[var(--text-muted)] transition hover:bg-[var(--surface-muted)] hover:text-[var(--text)] sm:inline-flex"
              >
                <HelpCircle className="h-4 w-4" />
              </button>

              <button
                type="button"
                onClick={toggleTheme}
                aria-label="Toggle theme"
                className="rounded-xl border border-[var(--border)] p-2 text-[var(--text-muted)] transition hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
              >
                {dark ? <Sun className="h-4 w-4" /> : <Moon className="h-4 w-4" />}
              </button>

              {(user || fbEmail) && (
                <div className="hidden items-center gap-2 rounded-xl border border-[var(--border)] bg-[var(--surface-muted)]/60 py-1 pl-1.5 pr-2.5 sm:flex">
                  <span className="inline-flex h-6 w-6 items-center justify-center rounded-lg bg-[var(--accent)] text-[10px] font-bold text-white">
                    {initials}
                  </span>
                  <div className="leading-none">
                    <div className="text-xs font-semibold">{user?.full_name || user?.email || fbEmail}</div>
                    <div className="mt-0.5 text-[10px] uppercase tracking-wider text-[var(--text-muted)]">
                      {user?.role || "pending sync"}
                    </div>
                  </div>
                </div>
              )}

              <button
                type="button"
                onClick={() => logoutFirebase()}
                aria-label="Sign out"
                title="Sign out"
                className="rounded-xl border border-[var(--border)] p-2 text-[var(--text-muted)] transition hover:bg-[var(--danger-soft)] hover:text-[var(--danger)]"
              >
                <LogOut className="h-4 w-4" />
              </button>
            </div>
          </div>
        </header>

        {needsAck && (
          <div className="border-b border-amber-300 bg-amber-50 px-4 py-2.5 text-sm text-amber-950 dark:border-amber-800 dark:bg-amber-950/40 dark:text-amber-100">
            <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-2">
              <span>
                Welcome to LeadPulse. Please review and acknowledge our transparent in-app activity tracking notice.
              </span>
              <Link
                href="/profile"
                className="rounded-lg bg-amber-600 px-3 py-1 text-xs font-semibold text-white hover:bg-amber-700"
              >
                Review &amp; Acknowledge
              </Link>
            </div>
          </div>
        )}

        {sessionQuery.isError ? (
          <main className="mx-auto flex w-full max-w-[1440px] flex-1 items-center justify-center px-4 py-10 sm:px-6">
            <div className="lp-card max-w-xl space-y-4 p-7">
              <div className="flex items-start gap-3">
                <span className="rounded-xl bg-rose-500/15 p-2.5 text-rose-600 dark:text-rose-400">
                  <AlertCircle className="h-5 w-5" />
                </span>
                <div>
                  <h2 className="text-base font-bold">
                    {isNetworkErr
                      ? "Cannot reach LeadPulse API Server (localhost:8080)"
                      : "Signed in to Firebase, waiting for PostgreSQL tenant provisioning"}
                  </h2>
                  <p className="mt-1 text-xs leading-relaxed text-[var(--text-secondary)]">
                    Signed-in Firebase account: <span className="font-mono font-semibold">{fbEmail || "unknown"}</span>
                    <br />
                    Error: <span className="font-mono text-rose-600 dark:text-rose-300">{errMsg}</span>
                  </p>
                </div>
              </div>

              <div className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-3.5 text-xs space-y-1.5">
                <div className="font-semibold">How to fix right now:</div>
                {isNetworkErr ? (
                  <pre className="overflow-x-auto font-mono text-[11px] text-[var(--text-secondary)]">
{`docker compose up -d
go run ./cmd/api`}
                  </pre>
                ) : (
                  <pre className="overflow-x-auto font-mono text-[11px] text-[var(--text-secondary)]">
{`$env:SEED_ADMIN_EMAIL = "${fbEmail || "ashrafulalom12042002@gmail.com"}"
go run ./cmd/seed`}
                  </pre>
                )}
              </div>

              <div className="flex flex-wrap gap-2">
                <button
                  type="button"
                  onClick={() => void sessionQuery.refetch()}
                  className="lp-btn-primary inline-flex items-center gap-1.5 px-4 py-2 text-xs"
                >
                  <RefreshCw className="h-3.5 w-3.5" /> Retry Connection
                </button>
                <button
                  type="button"
                  onClick={() => void logoutFirebase()}
                  className="inline-flex items-center gap-1.5 rounded-xl border border-[var(--border)] px-4 py-2 text-xs font-semibold hover:bg-[var(--surface-muted)]"
                >
                  <LogOut className="h-3.5 w-3.5" /> Switch Google / Email Account
                </button>
              </div>
            </div>
          </main>
        ) : sessionQuery.isLoading ? (
          <main className="mx-auto flex w-full max-w-[1440px] flex-1 items-center justify-center px-4 py-10 sm:px-6">
            <div className="lp-card flex items-center gap-3 px-6 py-4 text-sm font-medium">
              <span className="h-2.5 w-2.5 animate-ping rounded-full bg-[var(--accent)]" />
              <span>Connecting to LeadPulse API gateway...</span>
            </div>
          </main>
        ) : (
          <main className="mx-auto w-full max-w-[1440px] flex-1 px-4 py-6 sm:px-6">{children}</main>
        )}

        <footer className="border-t border-[var(--border)] bg-[var(--surface)]/80 px-4 py-3 text-xs text-[var(--text-muted)] sm:px-6">
          <div className="mx-auto flex max-w-[1440px] flex-wrap items-center justify-between gap-2">
            <span>
              Activity tracking on ·{" "}
              <Link href="/profile" className="font-medium text-[var(--accent)] hover:underline">
                See what&apos;s recorded
              </Link>
            </span>
            <span className="font-mono text-[11px]">LeadPulse Enterprise · Postgres FORCE RLS Enforced</span>
          </div>
        </footer>
      </div>

      {/* PulseAgent Quick Slide-Over Drawer */}
      {agentOpen && (
        <div className="fixed inset-0 z-50 flex justify-end bg-black/45 backdrop-blur-xs" onClick={() => setAgentOpen(false)}>
          <div
            className="flex h-full w-full max-w-md flex-col border-l border-[var(--border)] bg-[var(--surface)] p-5 shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center justify-between border-b border-[var(--border)] pb-3">
              <div className="flex items-center gap-2">
                <span className="inline-flex h-8 w-8 items-center justify-center rounded-xl bg-[var(--accent)] text-white">
                  <Bot className="h-4 w-4" />
                </span>
                <div>
                  <h2 className="text-sm font-bold">PulseAgent Copilot</h2>
                  <p className="text-[11px] text-[var(--text-muted)]">Autonomous Engineering &amp; Revenue Agent</p>
                </div>
              </div>
              <button type="button" onClick={() => setAgentOpen(false)} className="rounded-lg p-1 text-[var(--text-muted)]">
                <X className="h-4 w-4" />
              </button>
            </div>

            <div className="mt-4 flex-1 space-y-4 overflow-y-auto">
              <div>
                <div className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                  One-Click Autonomous Commands
                </div>
                <div className="grid grid-cols-2 gap-2">
                  {[
                    { label: "Triage SLA Breaches", prompt: "Triage all SLA-breached leads now" },
                    { label: "AI Score Unscored", prompt: "Score all unscored leads" },
                    { label: "SRE Health & RLS Audit", prompt: "Run engineering system health and RLS audit" },
                    { label: "Scan Duplicates", prompt: "Scan active leads for duplicate clusters" },
                  ].map((q) => (
                    <button
                      key={q.label}
                      type="button"
                      disabled={agentChatMutation.isPending}
                      onClick={() => agentChatMutation.mutate(q.prompt)}
                      className="rounded-xl border border-[var(--border)] bg-[var(--bg-elevated)] p-2.5 text-left text-xs font-semibold transition hover:border-[var(--accent)] hover:bg-[var(--accent-soft)]"
                    >
                      {q.label}
                    </button>
                  ))}
                </div>
              </div>

              {lastAgentRun && (
                <div className="rounded-2xl border border-[var(--border)] bg-[var(--bg-elevated)] p-4 text-xs space-y-2">
                  <div className="flex items-center justify-between">
                    <span className="font-mono font-bold text-[var(--accent)]">{lastAgentRun.playbook}</span>
                    <span className="rounded-full bg-[var(--success-soft)] px-2 py-0.5 text-[10px] font-bold text-[var(--success)]">
                      {lastAgentRun.status}
                    </span>
                  </div>
                  <p className="leading-relaxed font-medium text-[var(--text)]">{lastAgentRun.summary}</p>
                  {lastAgentRun.findings.length > 0 && (
                    <ul className="space-y-1 border-t border-[var(--border)] pt-2 text-[var(--text-secondary)]">
                      {lastAgentRun.findings.map((f, i) => (
                        <li key={i}>• {f}</li>
                      ))}
                    </ul>
                  )}
                </div>
              )}

              <div className="rounded-xl bg-[var(--surface-muted)]/60 p-3 text-xs">
                Need full Postgres pool telemetry, RLS table audit, or run logs?{" "}
                <Link href="/agent" onClick={() => setAgentOpen(false)} className="font-bold text-[var(--accent)] hover:underline">
                  Open PulseAgent Command Center →
                </Link>
              </div>
            </div>

            <form
              onSubmit={(e) => {
                e.preventDefault();
                if (!agentPrompt.trim()) return;
                agentChatMutation.mutate(agentPrompt.trim());
              }}
              className="mt-4 flex gap-2 border-t border-[var(--border)] pt-3"
            >
              <input
                value={agentPrompt}
                onChange={(e) => setAgentPrompt(e.target.value)}
                placeholder="Ask PulseAgent to inspect or automate..."
                className="lp-input flex-1 px-3 py-2 text-xs"
              />
              <button
                type="submit"
                disabled={agentChatMutation.isPending}
                className="lp-btn-primary inline-flex items-center gap-1 px-3.5 py-2 text-xs"
              >
                <Send className="h-3.5 w-3.5" />
              </button>
            </form>
          </div>
        </div>
      )}

      {/* Quick Jump Command Palette */}
      {cmdOpen && (
        <div
          className="fixed inset-0 z-50 flex items-start justify-center bg-black/50 p-4 pt-20 backdrop-blur-xs"
          onClick={() => setCmdOpen(false)}
        >
          <div
            className="w-full max-w-lg overflow-hidden rounded-2xl border border-[var(--border)] bg-[var(--surface)] shadow-2xl"
            onClick={(e) => e.stopPropagation()}
          >
            <div className="flex items-center gap-2 border-b border-[var(--border)] px-4 py-3">
              <Search className="h-4 w-4 text-[var(--text-muted)]" />
              <input
                autoFocus
                value={cmdSearch}
                onChange={(e) => setCmdSearch(e.target.value)}
                placeholder="Search leads by name, company, email or jump to a section..."
                className="w-full bg-transparent text-sm outline-none"
              />
              <kbd className="rounded border border-[var(--border)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                ESC
              </kbd>
            </div>
            <div className="max-h-96 overflow-y-auto p-2">
              {cmdLeadsQuery.data?.items && cmdLeadsQuery.data.items.length > 0 && (
                <div className="mb-2">
                  <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                    Matching Leads
                  </div>
                  {cmdLeadsQuery.data.items.map((l) => (
                    <button
                      key={l.id}
                      type="button"
                      onClick={() => {
                        setCmdOpen(false);
                        setCmdSearch("");
                        router.push(`/leads/${l.id}`);
                      }}
                      className="flex w-full items-center justify-between rounded-xl px-3 py-2 text-left text-sm hover:bg-[var(--surface-muted)]"
                    >
                      <div>
                        <span className="font-medium">
                          {l.first_name} {l.last_name}
                        </span>
                        <span className="ml-2 text-xs text-[var(--text-muted)]">{l.company || l.email}</span>
                      </div>
                      <ChevronRight className="h-3.5 w-3.5 text-[var(--text-muted)]" />
                    </button>
                  ))}
                </div>
              )}

              <div className="px-2 py-1 text-[10px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                Navigation
              </div>
              {FLAT_NAV.filter((i) => i.label.toLowerCase().includes(cmdSearch.toLowerCase())).map((item) => (
                <button
                  key={item.href}
                  type="button"
                  onClick={() => {
                    setCmdOpen(false);
                    setCmdSearch("");
                    router.push(item.href);
                  }}
                  className="flex w-full items-center justify-between rounded-xl px-3 py-2 text-left text-sm hover:bg-[var(--surface-muted)]"
                >
                  <span className="flex items-center gap-2.5">
                    <item.icon className="h-4 w-4 text-[var(--accent)]" />
                    <span>{item.label}</span>
                  </span>
                  <kbd className="rounded border border-[var(--border)] px-1.5 py-0.5 font-mono text-[10px] text-[var(--text-muted)]">
                    G {item.key}
                  </kbd>
                </button>
              ))}
            </div>
          </div>
        </div>
      )}

      <ShortcutModal open={helpOpen} onClose={() => setHelpOpen(false)} />
    </div>
  );
}
