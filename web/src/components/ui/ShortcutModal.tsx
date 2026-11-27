"use client";

import { X, Keyboard } from "lucide-react";

const SHORTCUTS = [
  { keys: ["Ctrl / ⌘", "K"], description: "Open Quick Jump Command Palette" },
  { keys: ["?"], description: "Toggle Keyboard Shortcuts reference" },
  { keys: ["Esc"], description: "Close open drawer, modal, or palette" },
  { keys: ["G", "D"], description: "Go to My Day dashboard" },
  { keys: ["G", "L"], description: "Go to Leads workspace" },
  { keys: ["G", "P"], description: "Go to Pipeline Kanban board" },
  { keys: ["G", "I"], description: "Go to Omnichannel Inbox" },
  { keys: ["G", "T"], description: "Go to Tasks & Calendar" },
];

export function ShortcutModal({ open, onClose }: { open: boolean; onClose: () => void }) {
  if (!open) return null;
  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center bg-black/50 p-4 backdrop-blur-xs"
      onClick={onClose}
    >
      <div
        className="w-full max-w-md rounded-2xl border border-[var(--border)] bg-[var(--surface)] p-5 shadow-2xl"
        onClick={(e) => e.stopPropagation()}
      >
        <div className="flex items-center justify-between border-b border-[var(--border)] pb-3">
          <div className="flex items-center gap-2 font-semibold">
            <Keyboard className="h-4 w-4 text-[var(--accent)]" />
            Keyboard Shortcuts
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Close shortcuts"
            className="rounded-lg p-1 text-[var(--text-muted)] hover:bg-[var(--surface-muted)] hover:text-[var(--text)]"
          >
            <X className="h-4 w-4" />
          </button>
        </div>
        <div className="mt-3 divide-y divide-[var(--border)]">
          {SHORTCUTS.map((s) => (
            <div key={s.description} className="flex items-center justify-between py-2.5 text-sm">
              <span className="text-[var(--text-secondary)]">{s.description}</span>
              <div className="flex items-center gap-1">
                {s.keys.map((k) => (
                  <kbd
                    key={k}
                    className="rounded-md border border-[var(--border-strong)] bg-[var(--surface-muted)] px-1.5 py-0.5 font-mono text-[11px] font-semibold"
                  >
                    {k}
                  </kbd>
                ))}
              </div>
            </div>
          ))}
        </div>
      </div>
    </div>
  );
}
