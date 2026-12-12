// Injected into Antigravity's hub renderer by `agyb serve` over the Chrome
// DevTools Protocol. It adds a "View Usage" item to the model picker and shows
// local Gemini Web gateway usage in a flyout that follows the native design.
//
// This file is embedded in the agyb binary. __AGYB_GATEWAY_URL__ is replaced
// with the local gateway origin before injection. It only reads local usage
// metadata; it never touches prompts, replies, cookies or account identifiers.
(() => {
  "use strict";

  const GATEWAY = "__AGYB_GATEWAY_URL__";
  const STYLE_ID = "agyb-usage-menu-style";
  const ROW_ID = "agyb-usage-menu-row";
  const POP_ID = "agyb-usage-menu-popover";
  const INSTALL_FLAG = "__agybUsageMenuInstalled";

  if (window[INSTALL_FLAG]) return;

  function start() {
    if (window[INSTALL_FLAG]) return;
    window[INSTALL_FLAG] = true;

    const style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = `
      #${ROW_ID} {
        display: flex;
        align-items: center;
        gap: 8px;
        margin: 4px 8px 2px;
        padding: 6px 8px;
        border-radius: 8px;
        color: var(--foreground, #fff);
        font-size: 14px;
        cursor: default;
        user-select: none;
      }
      #${ROW_ID}:hover, #${ROW_ID}[data-open="true"] { background: var(--secondary, rgba(255,255,255,.075)); }
      #${ROW_ID} .agyb-row-label { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      #${ROW_ID} svg { flex: none; opacity: .9; }
      .agyb-usage-sep { margin: 4px 8px 2px; border-top: 1px solid var(--border, rgba(255,255,255,.06)); }
      #${POP_ID} {
        position: fixed;
        z-index: 2147483000;
        width: 320px;
        max-height: 420px;
        overflow: auto;
        box-sizing: border-box;
        padding: 10px 12px 12px;
        border-radius: 12px;
        background: var(--card, #131317);
        color: var(--foreground, #fff);
        border: 1px solid var(--border, rgba(255,255,255,.08));
        box-shadow: 0 12px 32px rgba(0,0,0,.45);
        font-family: inherit;
        font-size: 13px;
        line-height: 1.45;
        text-align: left;
      }
      #${POP_ID} .agyb-pop-title { color: var(--muted-foreground, #87888F); font-size: 12px; font-weight: 500; margin: 0 2px 8px; }
      #${POP_ID} .agyb-group { margin-top: 10px; }
      #${POP_ID} .agyb-group-title { display: flex; align-items: center; gap: 6px; font-weight: 600; font-size: 13px; margin: 0 2px 4px; }
      #${POP_ID} .agyb-live-dot { width: 7px; height: 7px; border-radius: 50%; background: #4ade80; flex: none; }
      #${POP_ID} .agyb-row { display: flex; align-items: center; gap: 10px; padding: 3px 2px; }
      #${POP_ID} .agyb-row-label { color: var(--muted-foreground, #87888F); flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
      #${POP_ID} .agyb-value { color: var(--foreground, #fff); font-variant-numeric: tabular-nums; white-space: nowrap; }
      #${POP_ID} .agyb-ring { width: 14px; height: 14px; flex: none; }
      #${POP_ID} .agyb-ring circle { fill: none; stroke-width: 3.4; }
      #${POP_ID} .agyb-ring .bg { stroke: rgba(255,255,255,.14); }
      #${POP_ID} .agyb-ring .fg { stroke: #4ade80; transform: rotate(-90deg); transform-origin: 50% 50%; stroke-linecap: butt; }
      #${POP_ID} .agyb-foot { margin-top: 12px; padding-top: 8px; border-top: 1px solid var(--border, rgba(255,255,255,.06)); display: flex; justify-content: space-between; gap: 8px; color: var(--muted-foreground, #87888F); font-size: 11px; }
      #${POP_ID} a { color: inherit; text-decoration: none; }
      #${POP_ID} a:hover { color: var(--foreground, #fff); }
      #${POP_ID} .agyb-error { color: #f87171; padding: 6px 2px; }
      #${POP_ID} .agyb-muted { color: var(--muted-foreground, #87888F); }
    `;

    function num(value) {
      return Number(value || 0).toLocaleString();
    }
    function tokens(value) {
      const n = Number(value || 0);
      if (n < 10000) return num(n);
      return new Intl.NumberFormat(undefined, { notation: "compact", maximumFractionDigits: 1 }).format(n);
    }
    function shortModel(id) {
      const name = String(id || "unknown")
        .replace(/^gemini-/, "")
        .replace(/-web$/, "")
        .replace(/-/g, " ");
      return name.replace(/\b\w/g, (c) => c.toUpperCase());
    }
    function shortEffort(value) {
      const effort = String(value || "").trim();
      return effort ? effort.charAt(0).toUpperCase() + effort.slice(1) : "";
    }
    function statsFromRecent(recent, ms) {
      const cutoff = Date.now() - ms;
      const out = { requests: 0, errors: 0, total_tokens: 0 };
      for (const entry of recent || []) {
        const time = new Date(entry.time).getTime();
        if (!Number.isFinite(time) || time < cutoff) continue;
        out.requests += 1;
        if (entry.status === "error") out.errors += 1;
        out.total_tokens += Number(entry.total_tokens) || 0;
      }
      return out;
    }
    function windowStats(data, key, ms) {
      const windows = data.windows || {};
      const value = windows[key];
      if (value && typeof value.requests === "number") return value;
      return statsFromRecent(data.recent, ms);
    }
    function successRate(stats) {
      if (!stats.requests) return 1;
      return Math.max(0, Math.min(1, 1 - stats.errors / stats.requests));
    }

    function ring(fraction) {
      const C = 2 * Math.PI * 5.5;
      const f = Math.max(0, Math.min(1, fraction));
      const ns = "http://www.w3.org/2000/svg";
      const svg = document.createElementNS(ns, "svg");
      svg.setAttribute("viewBox", "0 0 14 14");
      svg.setAttribute("class", "agyb-ring");
      svg.setAttribute("aria-label", "Success rate");
      const bg = document.createElementNS(ns, "circle");
      bg.setAttribute("cx", "7");
      bg.setAttribute("cy", "7");
      bg.setAttribute("r", "5.5");
      bg.setAttribute("class", "bg");
      const fg = document.createElementNS(ns, "circle");
      fg.setAttribute("cx", "7");
      fg.setAttribute("cy", "7");
      fg.setAttribute("r", "5.5");
      fg.setAttribute("class", "fg");
      fg.setAttribute("stroke-dasharray", String(C));
      fg.setAttribute("stroke-dashoffset", String(C - f * C));
      svg.append(bg, fg);
      return svg;
    }
    function usageRow(label, value, ringNode) {
      const row = document.createElement("div");
      row.className = "agyb-row";
      const labelNode = document.createElement("span");
      labelNode.className = "agyb-row-label";
      labelNode.textContent = label;
      const valueNode = document.createElement("span");
      valueNode.className = "agyb-value";
      valueNode.textContent = value;
      row.append(labelNode, valueNode);
      if (ringNode) row.append(ringNode);
      return row;
    }
    function group(titleText) {
      const box = document.createElement("div");
      box.className = "agyb-group";
      const title = document.createElement("div");
      title.className = "agyb-group-title";
      title.textContent = titleText;
      box.append(title);
      return box;
    }

    function buildPopover(data) {
      const pop = document.createElement("div");
      pop.id = POP_ID;
      pop.setAttribute("role", "dialog");
      pop.setAttribute("aria-label", "Gemini Web Gateway usage");

      const title = document.createElement("div");
      title.className = "agyb-pop-title";
      title.textContent = "Usage";
      pop.append(title);

      const h5 = windowStats(data, "last_5h", 5 * 3600 * 1000);
      const d7 = windowStats(data, "last_7d", 7 * 24 * 3600 * 1000);

      const windows = group("Gemini Web Gateway");
      const dot = document.createElement("span");
      dot.className = "agyb-live-dot";
      windows.querySelector(".agyb-group-title").prepend(dot);
      windows.append(usageRow("5-hour window", `${num(h5.requests)} req · ${tokens(h5.total_tokens)} tok`, ring(successRate(h5))));
      windows.append(usageRow("Weekly window", `${num(d7.requests)} req · ${tokens(d7.total_tokens)} tok`, ring(successRate(d7))));
      pop.append(windows);

      const models = group("By model");
      const rows = (data.by_model || []).slice(0, 5);
      if (rows.length === 0) {
        const empty = document.createElement("div");
        empty.className = "agyb-row agyb-muted";
        empty.textContent = "No requests yet.";
        models.append(empty);
      }
      for (const row of rows) {
        const effort = shortEffort(row.effort);
        models.append(usageRow(
          shortModel(row.model) + (effort ? " · " + effort : ""),
          `${num(row.requests)} req · ${tokens(row.total_tokens)} tok`,
        ));
      }
      pop.append(models);

      const foot = document.createElement("div");
      foot.className = "agyb-foot";
      const updated = document.createElement("span");
      updated.textContent = data.generated_at ? "Updated " + new Date(data.generated_at).toLocaleTimeString() : "";
      const link = document.createElement("a");
      link.href = GATEWAY.replace(/\/+$/, "") + "/usage";
      link.target = "_blank";
      link.rel = "noreferrer";
      link.textContent = "Open full dashboard ↗";
      foot.append(updated, link);
      pop.append(foot);
      return pop;
    }

    let hideTimer = null;
    let refreshTimer = null;
    let currentRow = null;

    function closePopover() {
      const pop = document.getElementById(POP_ID);
      if (pop) pop.remove();
      if (currentRow) currentRow.dataset.open = "false";
      currentRow = null;
      if (refreshTimer) {
        clearInterval(refreshTimer);
        refreshTimer = null;
      }
    }
    function scheduleClose() {
      if (hideTimer) clearTimeout(hideTimer);
      hideTimer = setTimeout(closePopover, 220);
    }
    function keepOpen() {
      if (hideTimer) {
        clearTimeout(hideTimer);
        hideTimer = null;
      }
    }
    function position(pop, row) {
      const rect = row.getBoundingClientRect();
      const width = 320;
      pop.style.top = Math.max(8, Math.min(rect.top, window.innerHeight - 440)) + "px";
      let left = rect.right + 8;
      if (left + width > window.innerWidth - 8) left = rect.left - width - 8;
      if (left < 8) left = Math.max(8, window.innerWidth - width - 8);
      pop.style.left = left + "px";
    }

    async function fetchUsage() {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 3000);
      try {
        const response = await fetch(GATEWAY.replace(/\/+$/, "") + "/usage.json", {
          cache: "no-store",
          signal: controller.signal,
        });
        if (!response.ok) throw new Error("HTTP " + response.status);
        return await response.json();
      } finally {
        clearTimeout(timeout);
      }
    }

    async function openPopover(row) {
      keepOpen();
      closePopover();
      currentRow = row;
      row.dataset.open = "true";
      const pop = document.createElement("div");
      pop.id = POP_ID;
      pop.textContent = "Loading…";
      document.body.append(pop);
      position(pop, row);

      const load = async () => {
        if (!document.body.contains(row)) {
          closePopover();
          return;
        }
        try {
          const data = await fetchUsage();
          const fresh = buildPopover(data);
          position(fresh, row);
          pop.replaceWith(fresh);
          fresh.addEventListener("mouseenter", keepOpen);
          fresh.addEventListener("mouseleave", scheduleClose);
        } catch (error) {
          pop.replaceChildren();
          const message = document.createElement("div");
          message.className = "agyb-error";
          message.textContent = "Gateway offline: " + (error && error.message ? error.message : error);
          pop.append(message);
        }
      };
      await load();
      if (document.body.contains(pop)) {
        refreshTimer = setInterval(load, 5000);
      }
    }

    function makeRow() {
      const wrap = document.createElement("div");
      const sep = document.createElement("div");
      sep.className = "agyb-usage-sep";
      const row = document.createElement("div");
      row.id = ROW_ID;
      row.setAttribute("role", "menuitem");
      row.tabIndex = 0;
      row.innerHTML = `
        <svg width="16" height="16" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
          <path d="M20.38 8.57l-1.23 1.85a8 8 0 0 1-.22 7.58H5.07A8 8 0 0 1 15.58 6.85l1.85-1.23A10 10 0 0 0 3.35 19a2 2 0 0 0 1.72 1h13.85a2 2 0 0 0 1.74-1 10 10 0 0 0-.28-10.43z"></path>
          <path d="M10.59 15.41a2 2 0 0 0 2.83 0l5.66-8.49-8.49 5.66a2 2 0 0 0 0 2.83z"></path>
        </svg>
        <span class="agyb-row-label">View Usage</span>
        <svg width="14" height="14" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true" style="opacity:.6">
          <path d="M9.29 6.71a1 1 0 0 1 1.42 0l5 5a1 1 0 0 1 0 1.41l-5 5a1 1 0 1 1-1.42-1.41L13.59 12l-4.3-4.29a1 1 0 0 1 0-1.42z"></path>
        </svg>`;
      row.addEventListener("mouseenter", () => openPopover(row));
      row.addEventListener("mouseleave", scheduleClose);
      row.addEventListener("mousedown", (event) => event.stopPropagation());
      row.addEventListener("click", (event) => {
        event.preventDefault();
        event.stopPropagation();
        openPopover(row);
      });
      row.addEventListener("focus", () => openPopover(row));
      wrap.append(sep, row);
      return wrap;
    }

    function ensureRow() {
      if (!document.body) return;
      const existing = document.getElementById(ROW_ID);
      if (existing) {
        if (!document.body.contains(existing)) closePopover();
        return;
      }
      const panel = document.querySelector('[data-testid="model-selector-panel"]');
      if (!panel) {
        closePopover();
        return;
      }
      const scroller = panel.querySelector('[data-testid="model-selector-header"]')?.parentElement;
      if (!scroller) return;
      scroller.append(makeRow());
    }

    document.head.append(style);
    const observer = new MutationObserver(() => ensureRow());
    observer.observe(document.body, { childList: true, subtree: true });
    document.addEventListener("keydown", (event) => {
      if (event.key === "Escape") closePopover();
    }, true);
    ensureRow();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start, { once: true });
  } else {
    start();
  }
})();
