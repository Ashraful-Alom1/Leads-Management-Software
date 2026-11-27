import Link from "next/link";

export default function NotFound() {
  return (
    <div className="flex min-h-screen flex-col items-center justify-center bg-[var(--bg)] px-4 text-center">
      <div className="lp-card max-w-md space-y-4 p-8">
        <span className="inline-flex h-10 w-10 items-center justify-center rounded-xl bg-[var(--accent)] text-sm font-bold text-white">
          LP
        </span>
        <h1 className="text-xl font-bold tracking-tight">Page not found</h1>
        <p className="text-xs text-[var(--text-muted)]">
          The LeadPulse route or record you requested could not be found in this workspace.
        </p>
        <Link href="/" className="lp-btn-primary inline-block px-5 py-2 text-xs">
          Return to My Day
        </Link>
      </div>
    </div>
  );
}
