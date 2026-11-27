"use client";

export function Skeleton({ className = "h-4 w-full" }: { className?: string }) {
  return <div className={`animate-pulse rounded-lg bg-[var(--surface-muted)] ${className}`} />;
}
