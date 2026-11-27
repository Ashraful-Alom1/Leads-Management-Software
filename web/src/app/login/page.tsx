"use client";

import { useEffect, useState } from "react";
import { useRouter } from "next/navigation";
import { onAuthStateChanged } from "firebase/auth";
import { Sparkles, ShieldCheck, Zap, BarChart3, Lock, ArrowRight, KeyRound, UserPlus, CheckCircle2 } from "lucide-react";
import {
  completeGoogleRedirect,
  formatFirebaseAuthError,
  getFirebaseAuth,
  loginWithEmail,
  loginWithGoogle,
  logoutFirebase,
  registerWithEmail,
  resetPassword,
} from "@/lib/firebase";
import { api } from "@/lib/api";

const DEMO_USERS = [
  { label: "Sales Rep (Sam)", email: "rep1@leadpulse.local" },
  { label: "Manager (Jordan)", email: "manager@leadpulse.local" },
  { label: "Admin (Alex)", email: "admin@leadpulse.local" },
];

const SHOW_DEMO = !!process.env.NEXT_PUBLIC_FIREBASE_AUTH_EMULATOR_HOST;

type AuthMode = "signin" | "reset" | "activate";

export default function LoginPage() {
  const router = useRouter();
  const [mode, setMode] = useState<AuthMode>("signin");
  const [email, setEmail] = useState(SHOW_DEMO ? "rep1@leadpulse.local" : "");
  const [password, setPassword] = useState(SHOW_DEMO ? "Password123!" : "");
  const [confirmPass, setConfirmPass] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [info, setInfo] = useState<string | null>(null);
  const [loading, setLoading] = useState(false);
  const [pendingFbEmail, setPendingFbEmail] = useState<string | null>(null);

  async function completeSession() {
    setPendingFbEmail(null);
    try {
      const session = await api.createSession();
      if (session.first_login) {
        router.push("/profile");
      } else {
        router.push("/");
      }
    } catch (err) {
      const u = getFirebaseAuth().currentUser;
      if (u) {
        setPendingFbEmail(u.email || u.uid);
      }
      throw err;
    }
  }

  useEffect(() => {
    const auth = getFirebaseAuth();
    const unsub = onAuthStateChanged(auth, (user) => {
      if (user) {
        setPendingFbEmail(user.email || user.uid);
      } else {
        setPendingFbEmail(null);
      }
    });
    void completeGoogleRedirect()
      .then(async (res) => {
        if (res?.user) {
          setLoading(true);
          try {
            await completeSession();
          } catch (err) {
            setError(formatFirebaseAuthError(err));
          } finally {
            setLoading(false);
          }
        }
      })
      .catch((err) => setError(formatFirebaseAuthError(err)));
    return () => unsub();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, []);

  async function handleSignIn(targetEmail: string, targetPass: string) {
    setError(null);
    setInfo(null);
    setLoading(true);
    try {
      await loginWithEmail(targetEmail, targetPass);
      await completeSession();
    } catch (err) {
      setError(formatFirebaseAuthError(err));
    } finally {
      setLoading(false);
    }
  }

  async function handleGoogle() {
    setError(null);
    setInfo(null);
    setLoading(true);
    try {
      const res = await loginWithGoogle();
      if (res) {
        await completeSession();
      }
    } catch (err) {
      setError(formatFirebaseAuthError(err));
    } finally {
      setLoading(false);
    }
  }

  async function handleReset(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    setLoading(true);
    try {
      await resetPassword(email);
      setInfo(`Password reset link sent to ${email}. Check your inbox (and spam folder), then return here to sign in.`);
    } catch (err) {
      setError(formatFirebaseAuthError(err));
    } finally {
      setLoading(false);
    }
  }

  async function handleActivate(e: React.FormEvent) {
    e.preventDefault();
    setError(null);
    setInfo(null);
    if (password !== confirmPass) {
      setError("Passwords do not match.");
      return;
    }
    setLoading(true);
    try {
      await registerWithEmail(email, password);
      setInfo("Account created and verification email sent! Verify your email, then click Sign In (must be invited in workspace).");
      setMode("signin");
    } catch (err) {
      setError(formatFirebaseAuthError(err));
    } finally {
      setLoading(false);
    }
  }

  return (
    <div className="grid min-h-screen lg:grid-cols-2">
      {/* Left Hero Panel */}
      <div className="relative hidden flex-col justify-between overflow-hidden bg-slate-950 p-10 text-white lg:flex">
        <div className="pointer-events-none absolute -left-24 -top-24 h-96 w-96 rounded-full bg-blue-600/20 blur-3xl" />
        <div className="pointer-events-none absolute -bottom-24 right-0 h-96 w-96 rounded-full bg-indigo-600/20 blur-3xl" />

        <div className="relative z-10 flex items-center gap-3">
          <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-gradient-to-br from-blue-500 to-indigo-600 text-sm font-bold shadow-lg shadow-blue-900/50">
            LP
          </span>
          <div>
            <div className="text-lg font-bold tracking-tight">LeadPulse</div>
            <div className="text-xs text-blue-300/80">Enterprise Revenue &amp; Lead OS</div>
          </div>
        </div>

        <div className="relative z-10 max-w-lg space-y-6">
          <div className="inline-flex items-center gap-2 rounded-full border border-white/10 bg-white/5 px-3 py-1 text-xs font-medium text-blue-300">
            <Sparkles className="h-3.5 w-3.5" />
            AI-Assisted · Human-Approved · Tenant Isolated
          </div>
          <h1 className="text-4xl font-bold leading-tight tracking-tight">
            Convert inbound demand faster with full transparency.
          </h1>
          <p className="text-sm leading-relaxed text-slate-300">
            Built for high-velocity enterprise revenue teams: explainable AI lead prioritization, SLA timers, buying committees, and PulseAgent SRE/RevOps automation.
          </p>

          <div className="grid gap-3 pt-2 sm:grid-cols-3">
            <div className="rounded-xl border border-white/10 bg-white/5 p-3.5">
              <Zap className="h-4 w-4 text-blue-400" />
              <div className="mt-2 text-xs font-semibold">15-Min SLA Engine</div>
              <div className="mt-0.5 text-[11px] text-slate-400">Live countdowns &amp; stuck-lead triage</div>
            </div>
            <div className="rounded-xl border border-white/10 bg-white/5 p-3.5">
              <BarChart3 className="h-4 w-4 text-emerald-400" />
              <div className="mt-2 text-xs font-semibold">Explainable AI</div>
              <div className="mt-0.5 text-[11px] text-slate-400">Drafts require rep approval before send</div>
            </div>
            <div className="rounded-xl border border-white/10 bg-white/5 p-3.5">
              <ShieldCheck className="h-4 w-4 text-indigo-400" />
              <div className="mt-2 text-xs font-semibold">Postgres FORCE RLS</div>
              <div className="mt-0.5 text-[11px] text-slate-400">Strict per-tenant isolation &amp; audit logs</div>
            </div>
          </div>
        </div>

        <div className="relative z-10 flex items-center justify-between border-t border-white/10 pt-5 text-xs text-slate-400">
          <span>Firebase Project: {process.env.NEXT_PUBLIC_FIREBASE_PROJECT_ID || "leads-management--software"}</span>
          <span className="flex items-center gap-1.5">
            <Lock className="h-3.5 w-3.5" /> TLS · Firebase JWT Verified
          </span>
        </div>
      </div>

      {/* Right Sign-in / Reset / Activate Card */}
      <div className="flex items-center justify-center bg-[var(--bg)] px-6 py-12">
        <div className="w-full max-w-md space-y-5 rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-8 shadow-xl">
          <div className="flex items-center gap-3 lg:hidden">
            <span className="inline-flex h-9 w-9 items-center justify-center rounded-xl bg-[var(--accent)] text-sm font-bold text-white">
              LP
            </span>
            <div>
              <div className="text-base font-bold">LeadPulse</div>
              <div className="text-xs text-[var(--text-muted)]">Enterprise Revenue Workspace</div>
            </div>
          </div>

          <div className="flex gap-1 rounded-xl border border-[var(--border)] bg-[var(--surface-muted)]/60 p-1">
            {(
              [
                { id: "signin", label: "Sign In" },
                { id: "reset", label: "Reset Password" },
                { id: "activate", label: "Set Password" },
              ] as const
            ).map((t) => (
              <button
                key={t.id}
                type="button"
                onClick={() => {
                  setMode(t.id);
                  setError(null);
                  setInfo(null);
                }}
                className={`flex-1 rounded-lg py-1.5 text-xs font-semibold transition ${
                  mode === t.id ? "bg-[var(--surface)] text-[var(--text)] shadow-xs" : "text-[var(--text-muted)] hover:text-[var(--text)]"
                }`}
              >
                {t.label}
              </button>
            ))}
          </div>

          {mode === "signin" && (
            <>
              <div>
                <h2 className="text-2xl font-bold tracking-tight">Welcome back</h2>
                <p className="mt-1 text-sm text-[var(--text-muted)]">
                  Sign in with Google or your workspace email &amp; password.
                </p>
              </div>

              <button
                type="button"
                disabled={loading}
                onClick={() => void handleGoogle()}
                className="flex w-full items-center justify-center gap-2.5 rounded-xl border border-[var(--border-strong)] bg-[var(--bg-elevated)] px-4 py-2.5 text-sm font-semibold transition hover:bg-[var(--surface-muted)] disabled:opacity-60"
              >
                <svg className="h-4 w-4" viewBox="0 0 24 24" aria-hidden="true">
                  <path
                    fill="#4285F4"
                    d="M23.745 12.27c0-.7-.06-1.4-.19-2.07H12v4.51h6.6c-.29 1.52-1.14 2.82-2.4 3.68v3.05h3.88c2.27-2.09 3.665-5.17 3.665-9.17Z"
                  />
                  <path
                    fill="#34A853"
                    d="M12 24c3.24 0 5.95-1.08 7.93-2.91l-3.88-3.05c-1.08.72-2.45 1.16-4.05 1.16-3.12 0-5.77-2.11-6.72-4.96H1.29v3.14C3.26 21.3 7.31 24 12 24Z"
                  />
                  <path
                    fill="#FBBC05"
                    d="M5.28 14.24c-.24-.72-.38-1.49-.38-2.24s.14-1.52.38-2.24V6.62H1.29C.47 8.24 0 10.06 0 12s.47 3.76 1.29 5.38l3.99-3.14Z"
                  />
                  <path
                    fill="#EA4335"
                    d="M12 4.75c1.77 0 3.35.61 4.6 1.8l3.42-3.42C17.95 1.19 15.24 0 12 0 7.31 0 3.26 2.7 1.29 6.62l3.99 3.14c.95-2.85 3.6-4.96 6.72-4.96Z"
                  />
                </svg>
                Continue with Google
              </button>

              <div className="relative flex items-center py-1">
                <div className="flex-grow border-t border-[var(--border)]" />
                <span className="mx-3 text-[11px] font-medium uppercase tracking-wider text-[var(--text-muted)]">
                  Or with email
                </span>
                <div className="flex-grow border-t border-[var(--border)]" />
              </div>

              <form
                onSubmit={(e) => {
                  e.preventDefault();
                  void handleSignIn(email, password);
                }}
                className="space-y-4"
              >
                <div>
                  <label className="mb-1.5 block text-xs font-semibold text-[var(--text-secondary)]">Work Email</label>
                  <input
                    type="email"
                    required
                    value={email}
                    onChange={(e) => setEmail(e.target.value)}
                    placeholder="name@company.com"
                    className="lp-input w-full px-3.5 py-2.5 text-sm"
                  />
                </div>

                <div>
                  <div className="mb-1.5 flex items-center justify-between">
                    <label className="block text-xs font-semibold text-[var(--text-secondary)]">Password</label>
                    <button
                      type="button"
                      onClick={() => {
                        setMode("reset");
                        setError(null);
                      }}
                      className="text-xs font-semibold text-[var(--accent)] hover:underline"
                    >
                      Forgot password?
                    </button>
                  </div>
                  <input
                    type="password"
                    required
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="Enter your password"
                    className="lp-input w-full px-3.5 py-2.5 text-sm"
                  />
                </div>

                <button
                  type="submit"
                  disabled={loading}
                  className="lp-btn-primary flex w-full items-center justify-center gap-2 px-4 py-2.5 text-sm"
                >
                  <span>{loading ? "Signing in..." : "Sign in to Workspace"}</span>
                  <ArrowRight className="h-4 w-4" />
                </button>
              </form>
            </>
          )}

          {mode === "reset" && (
            <form onSubmit={(e) => void handleReset(e)} className="space-y-4">
              <div className="flex items-center gap-2">
                <span className="rounded-lg bg-[var(--accent-soft)] p-2 text-[var(--accent)]">
                  <KeyRound className="h-4 w-4" />
                </span>
                <div>
                  <h2 className="text-lg font-bold tracking-tight">Reset your password</h2>
                  <p className="text-xs text-[var(--text-muted)]">We&apos;ll email you a secure Firebase reset link.</p>
                </div>
              </div>
              <div>
                <label className="mb-1.5 block text-xs font-semibold text-[var(--text-secondary)]">Account Email</label>
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="ashrafulalom12042002@gmail.com"
                  className="lp-input w-full px-3.5 py-2.5 text-sm"
                />
              </div>
              <button type="submit" disabled={loading} className="lp-btn-primary w-full py-2.5 text-sm">
                {loading ? "Sending link..." : "Send Password Reset Email"}
              </button>
            </form>
          )}

          {mode === "activate" && (
            <form onSubmit={(e) => void handleActivate(e)} className="space-y-4">
              <div className="flex items-center gap-2">
                <span className="rounded-lg bg-[var(--accent-soft)] p-2 text-[var(--accent)]">
                  <UserPlus className="h-4 w-4" />
                </span>
                <div>
                  <h2 className="text-lg font-bold tracking-tight">Activate invited account</h2>
                  <p className="text-xs text-[var(--text-muted)]">
                    Set a password for an email already invited by your Admin.
                  </p>
                </div>
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Invited Email</label>
                <input
                  type="email"
                  required
                  value={email}
                  onChange={(e) => setEmail(e.target.value)}
                  placeholder="you@company.com"
                  className="lp-input w-full px-3.5 py-2.5 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">New Password (6+ chars)</label>
                <input
                  type="password"
                  required
                  minLength={6}
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  className="lp-input w-full px-3.5 py-2.5 text-sm"
                />
              </div>
              <div>
                <label className="mb-1 block text-xs font-semibold text-[var(--text-secondary)]">Confirm Password</label>
                <input
                  type="password"
                  required
                  minLength={6}
                  value={confirmPass}
                  onChange={(e) => setConfirmPass(e.target.value)}
                  className="lp-input w-full px-3.5 py-2.5 text-sm"
                />
              </div>
              <button type="submit" disabled={loading} className="lp-btn-primary w-full py-2.5 text-sm">
                {loading ? "Creating account..." : "Set Password & Send Verification"}
              </button>
            </form>
          )}

          {error && (
            <div className="space-y-2 rounded-xl border border-rose-300 bg-rose-50 px-3.5 py-2.5 text-xs font-medium text-rose-700 dark:border-rose-900 dark:bg-rose-950/50 dark:text-rose-200">
              <div>{error}</div>
              {pendingFbEmail && (
                <div className="flex flex-wrap items-center gap-2 pt-1">
                  <button
                    type="button"
                    disabled={loading}
                    onClick={() => {
                      setError(null);
                      setLoading(true);
                      void completeSession()
                        .catch((err) => setError(formatFirebaseAuthError(err)))
                        .finally(() => setLoading(false));
                    }}
                    className="rounded-lg bg-rose-600 px-2.5 py-1 text-[11px] font-semibold text-white hover:bg-rose-700"
                  >
                    Retry Gateway ({pendingFbEmail})
                  </button>
                  <button
                    type="button"
                    onClick={() => {
                      void logoutFirebase();
                      setPendingFbEmail(null);
                      setError(null);
                    }}
                    className="rounded-lg border border-rose-400 px-2.5 py-1 text-[11px] font-semibold hover:bg-rose-100 dark:hover:bg-rose-900/40"
                  >
                    Sign Out / Switch Account
                  </button>
                </div>
              )}
            </div>
          )}

          {info && (
            <div className="flex items-start gap-2 rounded-xl border border-emerald-300 bg-emerald-50 px-3.5 py-2.5 text-xs font-medium text-emerald-800 dark:border-emerald-900 dark:bg-emerald-950/50 dark:text-emerald-200">
              <CheckCircle2 className="mt-0.5 h-4 w-4 shrink-0" />
              <span>{info}</span>
            </div>
          )}

          {SHOW_DEMO && mode === "signin" && (
            <div className="border-t border-[var(--border)] pt-4">
              <div className="mb-2 text-[11px] font-semibold uppercase tracking-wider text-[var(--text-muted)]">
                Emulator Quick Demo Accounts
              </div>
              <div className="grid gap-1.5">
                {DEMO_USERS.map((u) => (
                  <button
                    key={u.email}
                    type="button"
                    disabled={loading}
                    onClick={() => void handleSignIn(u.email, "Password123!")}
                    className="flex items-center justify-between rounded-xl border border-[var(--border)] px-3 py-2 text-xs transition hover:bg-[var(--surface-muted)]"
                  >
                    <span className="font-semibold">{u.label}</span>
                    <span className="font-mono text-[var(--text-muted)]">{u.email}</span>
                  </button>
                ))}
              </div>
            </div>
          )}

          <p className="text-center text-[11px] leading-relaxed text-[var(--text-muted)]">
            Google login works automatically once your email is invited in LeadPulse (or seeded via <code className="font-mono">SEED_ADMIN_EMAIL</code>).
          </p>
        </div>
      </div>
    </div>
  );
}
