"use client";

import { getIdToken } from "./firebase";

function getIngestBase(): string {
  const envUrl = process.env.NEXT_PUBLIC_INGEST_URL;
  if (typeof window !== "undefined") {
    const host = window.location.hostname;
    if (envUrl && (!envUrl.includes("localhost") || host === "localhost" || host === "127.0.0.1")) {
      return envUrl;
    }
    return `${window.location.protocol}//${host}:8081`;
  }
  return envUrl || "http://localhost:8081";
}
const DB_NAME = "leadpulse_tracking";
const STORE_NAME = "events";
const BATCH_SIZE = 20;
const FLUSH_INTERVAL_MS = 5_000;

export interface TrackingEvent {
  event_id: string;
  type:
    | "lead.view"
    | "lead.heartbeat"
    | "lead.field_edit"
    | "call.end"
    | "email.sent"
    | "email.open"
    | "page.view"
    | "search"
    | "suggestion.shown"
    | "suggestion.accepted";
  ts_client: string;
  session_id: string;
  entity?: { type: string; id: string };
  props: Record<string, unknown>;
}

let sessionId = "";
let lastInputAt = Date.now();
let buffer: TrackingEvent[] = [];
let initialized = false;
let flushTimer: ReturnType<typeof setInterval> | null = null;

function getSessionId(): string {
  if (!sessionId && typeof crypto !== "undefined") {
    sessionId = crypto.randomUUID();
  }
  return sessionId;
}

function openQueueDB(): Promise<IDBDatabase> {
  return new Promise((resolve, reject) => {
    if (typeof indexedDB === "undefined") {
      reject(new Error("IndexedDB unavailable"));
      return;
    }
    const req = indexedDB.open(DB_NAME, 1);
    req.onupgradeneeded = () => {
      const db = req.result;
      if (!db.objectStoreNames.contains(STORE_NAME)) {
        db.createObjectStore(STORE_NAME, { keyPath: "event_id" });
      }
    };
    req.onsuccess = () => resolve(req.result);
    req.onerror = () => reject(req.error);
  });
}

async function saveToIndexedDB(events: TrackingEvent[]) {
  if (events.length === 0) return;
  try {
    const db = await openQueueDB();
    const tx = db.transaction(STORE_NAME, "readwrite");
    const store = tx.objectStore(STORE_NAME);
    for (const ev of events) {
      store.put(ev);
    }
    db.close();
  } catch {
    // ignore storage quota errors
  }
}

async function drainIndexedDB(limit = 50): Promise<TrackingEvent[]> {
  try {
    const db = await openQueueDB();
    return await new Promise((resolve) => {
      const tx = db.transaction(STORE_NAME, "readwrite");
      const store = tx.objectStore(STORE_NAME);
      const req = store.getAll(undefined, limit);
      req.onsuccess = () => {
        const rows = (req.result as TrackingEvent[]) || [];
        for (const r of rows) {
          store.delete(r.event_id);
        }
        db.close();
        resolve(rows);
      };
      req.onerror = () => {
        db.close();
        resolve([]);
      };
    });
  } catch {
    return [];
  }
}

export function initTrackingSDK() {
  if (initialized || typeof window === "undefined") return;
  initialized = true;

  const markInput = () => {
    lastInputAt = Date.now();
  };
  window.addEventListener("mousemove", markInput, { passive: true });
  window.addEventListener("keydown", markInput, { passive: true });
  window.addEventListener("click", markInput, { passive: true });
  window.addEventListener("scroll", markInput, { passive: true });
  window.addEventListener("online", () => {
    void flushEvents();
  });

  flushTimer = setInterval(() => {
    void flushEvents();
  }, FLUSH_INTERVAL_MS);
}

export function trackEvent(
  type: TrackingEvent["type"],
  props: Record<string, unknown> = {},
  entity?: { type: string; id: string }
) {
  if (typeof window === "undefined") return;
  initTrackingSDK();
  const ev: TrackingEvent = {
    event_id: crypto.randomUUID(),
    type,
    ts_client: new Date().toISOString(),
    session_id: getSessionId(),
    entity,
    props: { ...props, device: "desktop" },
  };
  buffer.push(ev);
  if (buffer.length >= BATCH_SIZE) {
    void flushEvents();
  }
}

export async function flushEvents() {
  if (typeof window === "undefined") return;
  const offlineSaved = navigator.onLine ? await drainIndexedDB(50) : [];
  const batch = [...offlineSaved, ...buffer.splice(0, BATCH_SIZE)];
  if (batch.length === 0) return;

  if (!navigator.onLine) {
    await saveToIndexedDB(batch);
    return;
  }

  try {
    const token = await getIdToken();
    if (!token) {
      await saveToIndexedDB(batch);
      return;
    }
    const res = await fetch(`${getIngestBase()}/v1/events`, {
      method: "POST",
      headers: {
        "Content-Type": "application/json",
        Authorization: `Bearer ${token}`,
      },
      body: JSON.stringify({ events: batch }),
      keepalive: true,
    });
    if (!res.ok) {
      await saveToIndexedDB(batch);
    }
  } catch {
    await saveToIndexedDB(batch);
  }
}

export function isUserActive(): boolean {
  if (typeof document === "undefined") return false;
  return document.visibilityState === "visible" && Date.now() - lastInputAt < 60_000;
}

export function startLeadHeartbeat(
  leadId: string,
  stage: string,
  onIdleChange?: (idle: boolean) => void
): () => void {
  initTrackingSDK();
  trackEvent("lead.view", { stage }, { type: "lead", id: leadId });

  const interval = setInterval(() => {
    const active = isUserActive();
    onIdleChange?.(!active);
    trackEvent(
      "lead.heartbeat",
      { active, interval_ms: 15_000, stage },
      { type: "lead", id: leadId }
    );
  }, 15_000);

  return () => {
    clearInterval(interval);
    void flushEvents();
  };
}

export function stopTrackingSDK() {
  if (flushTimer) {
    clearInterval(flushTimer);
    flushTimer = null;
  }
  initialized = false;
}
