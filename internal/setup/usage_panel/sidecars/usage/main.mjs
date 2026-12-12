// Gateway Usage sidecar for the Antigravity side pane.
//
// The sidecar serves a small self-contained dashboard and one JSON endpoint.
// Usage is metadata only (model, effort, status, durations and token counts),
// the same data as the gateway's /usage.json. Nothing here reads prompts,
// replies, cookies or account identifiers.
import { SidecarApp, Response } from 'sidecar_sdk';
import { readFileSync } from 'node:fs';
import { homedir } from 'node:os';
import { join } from 'node:path';

const DEFAULT_GATEWAY_URL = 'http://127.0.0.1:4981';
const CONFIG_PATH = join(homedir(), '.gemini', 'config', 'config.json');
const DASHBOARD_HTML = readFileSync(new URL('./dashboard.html', import.meta.url), 'utf8');

function gatewayURL() {
  try {
    const config = JSON.parse(readFileSync(CONFIG_PATH, 'utf8'));
    const url = typeof config?.gateway?.url === 'string' ? config.gateway.url.trim() : '';
    if (url) return url.replace(/\/+$/, '');
  } catch {
    // Fall through to the default endpoint.
  }
  return DEFAULT_GATEWAY_URL;
}

function usagePath() {
  const override = typeof process.env.AGY_USAGE_PATH === 'string' ? process.env.AGY_USAGE_PATH.trim() : '';
  return override || join(homedir(), '.gemini', 'agyb', 'usage.jsonl');
}

function readEntries() {
  let text = '';
  try {
    text = readFileSync(usagePath(), 'utf8');
  } catch {
    return [];
  }
  const entries = [];
  for (const rawLine of text.split(/\r?\n/)) {
    const line = rawLine.trim();
    if (!line) continue;
    try {
      entries.push(JSON.parse(line));
    } catch {
      // A partially written or hand-edited line must not hide the rest.
    }
  }
  return entries;
}

function emptyTotals() {
  return {
    requests: 0,
    errors: 0,
    duration_ms: 0,
    prompt_tokens: 0,
    completion_tokens: 0,
    thought_tokens: 0,
    total_tokens: 0,
  };
}

function addEntry(totals, entry) {
  totals.requests += 1;
  if (entry.status === 'error') totals.errors += 1;
  totals.duration_ms += Number(entry.duration_ms) || 0;
  totals.prompt_tokens += Number(entry.prompt_tokens) || 0;
  totals.completion_tokens += Number(entry.completion_tokens) || 0;
  totals.thought_tokens += Number(entry.thought_tokens) || 0;
  totals.total_tokens += Number(entry.total_tokens) || 0;
}

function localDay(time) {
  const date = new Date(time);
  if (Number.isNaN(date.getTime())) return '';
  const pad = (value) => String(value).padStart(2, '0');
  return `${date.getFullYear()}-${pad(date.getMonth() + 1)}-${pad(date.getDate())}`;
}

function summarize(entries) {
  const now = new Date();
  const todayKey = localDay(now);
  const summary = {
    generated_at: now.toISOString(),
    path: usagePath(),
    gateway_url: gatewayURL(),
    source: 'file',
    totals: emptyTotals(),
    today: emptyTotals(),
    windows: {
      last_5h: { ...emptyTotals(), successful: 0, success_resets_at: null, resets_at: null },
      last_7d: { ...emptyTotals(), successful: 0, success_resets_at: null, resets_at: null },
    },
    by_model: [],
    by_day: [],
    recent: [],
  };
  const byModel = new Map();
  const byDay = new Map();
  let oldest5h = 0;
  let oldest7d = 0;
  let oldestOK5h = 0;
  let oldestOK7d = 0;
  for (const entry of entries) {
    const normalized = {
      time: entry.time || now.toISOString(),
      model: entry.model || 'unknown',
      effort: entry.effort || '',
      stream: Boolean(entry.stream),
      status: entry.status === 'error' ? 'error' : 'ok',
      duration_ms: Number(entry.duration_ms) || 0,
      prompt_tokens: Number(entry.prompt_tokens) || 0,
      completion_tokens: Number(entry.completion_tokens) || 0,
      thought_tokens: Number(entry.thought_tokens) || 0,
      total_tokens: Number(entry.total_tokens) || 0,
    };
    addEntry(summary.totals, normalized);
    if (localDay(normalized.time) === todayKey) addEntry(summary.today, normalized);
    const entryTime = new Date(normalized.time).getTime();
    if (Number.isFinite(entryTime) && entryTime <= now.getTime()) {
      if (entryTime >= now.getTime() - 5 * 3600 * 1000) {
        addEntry(summary.windows.last_5h, normalized);
        if (!oldest5h || entryTime < oldest5h) oldest5h = entryTime;
        if (normalized.status !== 'error') {
          summary.windows.last_5h.successful += 1;
          if (!oldestOK5h || entryTime < oldestOK5h) oldestOK5h = entryTime;
        }
      }
      if (entryTime >= now.getTime() - 7 * 24 * 3600 * 1000) {
        addEntry(summary.windows.last_7d, normalized);
        if (!oldest7d || entryTime < oldest7d) oldest7d = entryTime;
        if (normalized.status !== 'error') {
          summary.windows.last_7d.successful += 1;
          if (!oldestOK7d || entryTime < oldestOK7d) oldestOK7d = entryTime;
        }
      }
    }

    const modelKey = `${normalized.model}\u0000${normalized.effort}`;
    let modelRow = byModel.get(modelKey);
    if (!modelRow) {
      modelRow = {
        model: normalized.model,
        effort: normalized.effort,
        ...emptyTotals(),
      };
      byModel.set(modelKey, modelRow);
    }
    addEntry(modelRow, normalized);

    const day = localDay(normalized.time);
    if (day) {
      let dayRow = byDay.get(day);
      if (!dayRow) {
        dayRow = { day, ...emptyTotals() };
        byDay.set(day, dayRow);
      }
      addEntry(dayRow, normalized);
    }
    summary.recent.push(normalized);
  }
  summary.by_model = [...byModel.values()].sort(
    (a, b) => b.requests - a.requests || a.model.localeCompare(b.model) || a.effort.localeCompare(b.effort),
  );
  summary.by_day = [...byDay.values()].sort((a, b) => b.day.localeCompare(a.day));
  if (oldest5h) summary.windows.last_5h.resets_at = new Date(oldest5h + 5 * 3600 * 1000).toISOString();
  if (oldest7d) summary.windows.last_7d.resets_at = new Date(oldest7d + 7 * 24 * 3600 * 1000).toISOString();
  if (oldestOK5h) summary.windows.last_5h.success_resets_at = new Date(oldestOK5h + 5 * 3600 * 1000).toISOString();
  if (oldestOK7d) summary.windows.last_7d.success_resets_at = new Date(oldestOK7d + 7 * 24 * 3600 * 1000).toISOString();
  summary.recent = summary.recent.slice(-100).reverse();
  return summary;
}

async function gatewaySummary() {
  const controller = new AbortController();
  const timeout = setTimeout(() => controller.abort(), 3000);
  let response;
  try {
    response = await fetch(`${gatewayURL()}/usage.json`, {
      headers: { Accept: 'application/json' },
      signal: controller.signal,
    });
  } finally {
    clearTimeout(timeout);
  }
  if (!response.ok) throw new Error(`gateway returned HTTP ${response.status}`);
  const summary = await response.json();
  return {
    ...summary,
    gateway_url: gatewayURL(),
    source: 'gateway',
    by_model: Array.isArray(summary.by_model) ? summary.by_model : [],
    by_day: Array.isArray(summary.by_day) ? summary.by_day : [],
    recent: Array.isArray(summary.recent) ? summary.recent : [],
  };
}

async function loadSummary() {
  try {
    return await gatewaySummary();
  } catch {
    // The gateway may be stopped or still starting; the JSONL file is the
    // source of truth and can be summarized locally.
    return summarize(readEntries());
  }
}

const app = new SidecarApp();

app.page('/', () => new Response(DASHBOARD_HTML, {
  contentType: 'text/html; charset=utf-8',
  headers: { 'Cache-Control': 'no-store' },
}));

app.api('/api/summary', async () => loadSummary(), 'GET');

await app.run();
