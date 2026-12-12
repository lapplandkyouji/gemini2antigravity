// Injected into Antigravity's hub renderer by `agyb serve` over the Chrome
// DevTools Protocol. It adds a "View Usage" item to the model picker and shows
// a flyout that follows the native quota panel layout: the same header, group
// title, rows and reset text.
//
// Antigravity's native quota API is backed by Google Cloud and returns an empty
// summary when the app runs through this gateway. Google does publish the real
// account limits on gemini.google.com/u/<n>/usage, and the gateway reads that
// page with the signed-in cookies and exposes it at /usage.json. The flyout
// shows only those observed percentages and reset times. If Google's numbers
// are unavailable it falls back to clearly labelled gateway request counts
// instead of inventing a quota. It never touches prompts, replies, cookies or
// account identifiers.
//
// This file is embedded in the agyb binary. __AGYB_GATEWAY_URL__ is replaced
// before injection.
(() => {
  "use strict";

  const GATEWAY_DEFAULT = "__AGYB_GATEWAY_URL__";

  const STYLE_ID = "agyb-usage-menu-style";
  const ROW_ID = "agyb-usage-menu-row";
  const POP_ID = "agyb-usage-menu-popover";
  const INSTALL_FLAG = "__agybUsageMenuInstalled";
  const FIVE_HOURS = 5 * 60 * 60 * 1000;
  const WEEK = 7 * 24 * 60 * 60 * 1000;

  const installed = window[INSTALL_FLAG];
  if (installed && typeof installed.configure === "function") {
    installed.configure(GATEWAY_DEFAULT);
    installed.ensure();
    return;
  }
  if (installed) return;
  window[INSTALL_FLAG] = true;

  function normalizeGateway(value) {
    return String(value || "").trim().replace(/\/+$/, "");
  }

  const SPEED_ICON =
    "M479.04-325.92q33.58-1.08 49.27-24.23L689.64-583.84q8.59-12.93-1.95-23.47t-23.49-1.97L430.15-448.31q-23.54,15.69-25.42,48.27t19.42,53.88t54.88,20.23ZM480-780q39.46,0 75.42,7.15t70.12,22.08q12.15,4.85 24.19,17.31t6.15,23.61t-25.42,14.81t-32.31-1.19q-28.08-12.08-57.23-17.92T480-720q-133,0-226.5,93.5T160-400q0,42 11.5,83T204-240H756q23-38 33.5-79T800-404q0-28.31-5.65-58.12t-17.73-57.27q-4.85-12.77-2-24.92t13.46-20.13q9.85-7.25 21.51-4.02t16.5,14.15q17.31,37.69 25.31,74.19T860-405.23q0.62,54.31-12.23,102.65T809.08-208q-7.92,13-22.31,20.5T756-180H204q-16,0-30.19-7.69t-22.88-21.85Q128-249.54 114-296.77T100-400q0-78.38 29.74-147.37t81.19-120.85t120.99-81.82T480-780Zm4.31,295.69Z";
  const CHEVRON_ICON = "M517.85-480l-184-184L376-706.15L602.15-480L376-253.85L333.85-296l184-184Z";

  function start() {
    let gatewayUrl = normalizeGateway(GATEWAY_DEFAULT);

    const style = document.createElement("style");
    style.id = STYLE_ID;
    style.textContent = `
      #${ROW_ID} { display: flex; flex-direction: column; }
      #${POP_ID} {
        position: fixed;
        z-index: 2147483000;
        width: 320px;
        max-width: calc(100vw - 16px);
        max-height: 320px;
        overflow-x: hidden;
        overflow-y: auto;
        box-sizing: border-box;
        background-color: var(--card, #131317);
        font-family: inherit;
        text-align: left;
        overscroll-behavior: contain;
      }
      .agyb-quota-spinner {
        display: inline-block;
        width: 12px;
        height: 12px;
        flex: none;
        border-radius: 9999px;
        border: 2px solid currentColor;
        border-top-color: transparent;
        animation: agyb-quota-spin 0.8s linear infinite;
      }
      .agyb-quota-spinner-lg { width: 20px; height: 20px; }
      @keyframes agyb-quota-spin { to { transform: rotate(360deg); } }
    `;

    function element(tag, className, text) {
      const node = document.createElement(tag);
      if (className) node.className = className;
      if (text !== undefined) node.textContent = text;
      return node;
    }

    function icon(pathData, size, className) {
      const ns = "http://www.w3.org/2000/svg";
      const svg = document.createElementNS(ns, "svg");
      svg.setAttribute("xmlns", ns);
      svg.setAttribute("width", String(size));
      svg.setAttribute("height", String(size));
      svg.setAttribute("viewBox", "0 -960 960 960");
      svg.setAttribute("fill", "currentColor");
      svg.setAttribute("aria-hidden", "true");
      if (className) svg.setAttribute("class", className);
      const path = document.createElementNS(ns, "path");
      path.setAttribute("d", pathData);
      svg.append(path);
      return svg;
    }

    function formatReset(resetAt) {
      if (!resetAt) return "";
      const diff = resetAt - Date.now();
      if (diff <= 0) return "Resets in <1m";
      const totalMinutes = Math.floor(diff / 60000);
      const days = Math.floor(totalMinutes / 1440);
      const hours = Math.floor((totalMinutes % 1440) / 60);
      const minutes = totalMinutes % 60;
      if (days > 0) return "Resets in " + (hours > 0 ? days + "d " + hours + "h" : days + "d");
      if (hours > 0) return "Resets in " + (minutes > 0 ? hours + "h " + minutes + "m" : hours + "h");
      if (minutes > 0) return "Resets in " + minutes + "m";
      return "Resets in <1m";
    }

    function ring(fractionUsed, size) {
      const ns = "http://www.w3.org/2000/svg";
      const svg = document.createElementNS(ns, "svg");
      svg.setAttribute("width", String(size));
      svg.setAttribute("height", String(size));
      svg.setAttribute("viewBox", "0 0 " + size + " " + size);
      svg.setAttribute("aria-hidden", "true");
      const radius = (size - 4) / 2;
      const center = size / 2;
      const circumference = 2 * Math.PI * radius;
      const fraction = Math.max(0, Math.min(1, Number(fractionUsed) || 0));

      const track = document.createElementNS(ns, "circle");
      track.setAttribute("cx", String(center));
      track.setAttribute("cy", String(center));
      track.setAttribute("r", String(radius));
      track.setAttribute("fill", "none");
      track.setAttribute("stroke", "currentColor");
      track.setAttribute("stroke-opacity", "0.2");
      track.setAttribute("stroke-width", "2");
      svg.append(track);

      const arc = document.createElementNS(ns, "circle");
      arc.setAttribute("cx", String(center));
      arc.setAttribute("cy", String(center));
      arc.setAttribute("r", String(radius));
      arc.setAttribute("fill", "none");
      arc.setAttribute("stroke", "currentColor");
      arc.setAttribute("stroke-width", "2");
      arc.setAttribute("stroke-linecap", "round");
      arc.setAttribute("stroke-dasharray", circumference.toFixed(2));
      arc.setAttribute("stroke-dashoffset", (circumference * (1 - fraction)).toFixed(2));
      arc.setAttribute("transform", "rotate(-90 " + center + " " + center + ")");
      svg.append(arc);
      return svg;
    }

    function quotaWindow(quota, poolType) {
      for (const window of (quota && quota.windows) || []) {
        if (window && window.pool_type === poolType) return window;
      }
      return null;
    }

    function quotaPercent(window) {
      const value = Number(window && window.used_percent);
      if (!Number.isFinite(value)) return null;
      return Math.max(0, Math.min(100, Math.round(value)));
    }

    function quotaReset(window) {
      if (!window || !window.resets_at) return 0;
      const time = Date.parse(window.resets_at);
      return Number.isFinite(time) ? time : 0;
    }

    function planLabel(plan) {
      const value = String(plan || "").trim();
      if (!value) return "";
      return value.toUpperCase() === "TIER1" ? "Pro" : value;
    }

    function quotaRow(label, window) {
      const percent = quotaPercent(window);
      const row = element(
        "div",
        "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 px-2 py-1 rounded-md text-sm",
      );
      row.append(element("span", "truncate text-muted-foreground", label));

      const right = element("span", "flex items-center justify-end gap-1.5");
      if (percent === null) {
        right.append(element("span", "text-muted-foreground", "—"));
      } else {
        const fraction = Number(window && window.fraction_used);
        const badge = element("span", "flex items-center gap-1.5");
        badge.append(
          ring(Number.isFinite(fraction) ? fraction : percent / 100, 14),
          element("span", "text-muted-foreground", percent + "% used"),
        );
        right.append(badge);
      }
      row.append(right);

      const reset = formatReset(quotaReset(window));
      if (reset) row.append(element("span", "col-span-2 truncate text-muted-foreground", reset));
      if (window && window.resets_at) {
        const exact = new Date(window.resets_at).toLocaleString();
        if (exact !== "Invalid Date") row.title = exact;
      }
      return row;
    }

    // Fallback data: gateway request counts. These are traffic the gateway
    // observed, not a quota, so the panel labels them explicitly.
    function recentTotals(data, spanMs) {
      const totals = { requests: 0, errors: 0, successful: 0, total_tokens: 0 };
      const now = Date.now();
      for (const entry of data.recent || []) {
        const time = Date.parse(entry.time);
        if (!Number.isFinite(time) || time > now || now - time > spanMs) continue;
        totals.requests += 1;
        if (entry.status === "error") {
          totals.errors += 1;
        } else {
          totals.successful += 1;
        }
        totals.total_tokens += Number(entry.total_tokens) || 0;
      }
      return totals;
    }

    function windowTotals(data, key, spanMs) {
      const value = data.windows && data.windows[key];
      if (value && typeof value.requests === "number") return value;
      return recentTotals(data, spanMs);
    }

    function successfulCount(totals) {
      if (!totals) return 0;
      if (typeof totals.successful === "number") return Math.max(0, totals.successful);
      const requests = Number(totals.requests) || 0;
      const errors = Number(totals.errors) || 0;
      return Math.max(0, requests - errors);
    }

    function windowReset(data, key, spanMs) {
      const value = data.windows && data.windows[key];
      if (value && value.success_resets_at) {
        const time = Date.parse(value.success_resets_at);
        if (Number.isFinite(time)) return time;
      }
      let oldest = 0;
      const now = Date.now();
      for (const entry of data.recent || []) {
        if (entry.status === "error") continue;
        const time = Date.parse(entry.time);
        if (!Number.isFinite(time) || time > now || now - time > spanMs) continue;
        if (!oldest || time < oldest) oldest = time;
      }
      return oldest ? oldest + spanMs : 0;
    }

    function usageRow(label, totals, resetAt) {
      const count = successfulCount(totals);
      const failures = Number(totals && totals.errors) || 0;

      const row = element(
        "div",
        "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 px-2 py-1 rounded-md text-sm",
      );
      row.append(element("span", "truncate text-muted-foreground", label));

      const right = element("span", "flex items-center justify-end gap-1.5");
      right.append(element("span", "text-muted-foreground", count === 1 ? "1 request" : count + " requests"));
      row.append(right);

      if (failures > 0) {
        row.title = failures === 1 ? "1 failed attempt in this window" : failures + " failed attempts in this window";
      }
      const parts = [];
      if (failures > 0) parts.push(failures === 1 ? "1 failed" : failures + " failed");
      const reset = formatReset(resetAt);
      if (reset) parts.push(reset);
      let subtext = parts.join(" · ");
      if (!subtext && count === 0) subtext = "No successful requests in this window";
      if (subtext) row.append(element("span", "col-span-2 truncate text-muted-foreground", subtext));
      return row;
    }

    function footerNote(text, suffix) {
      const note = element(
        "div",
        "truncate px-2 pb-1 pt-1 text-[11px] leading-tight text-muted-foreground",
      );
      note.style.opacity = "0.65";
      const link = document.createElement("a");
      link.href = gatewayUrl + "/usage";
      link.target = "_blank";
      link.rel = "noreferrer";
      link.className = "underline-offset-2 hover:text-foreground hover:underline";
      link.textContent = text;
      note.append(link);
      if (suffix) note.append(document.createTextNode(suffix));
      return note;
    }

    function buildPanel(data) {
      const panel = element("div", "flex flex-col min-h-0 select-none");
      panel.setAttribute("data-testid", "model-quota-panel");

      const header = element(
        "div",
        "flex items-center justify-between gap-2 px-2 pb-1 text-sm font-medium text-muted-foreground",
      );
      header.append(element("span", "", "Usage"));
      header.append(element("span", "flex w-3 h-3 shrink-0 items-center justify-center"));
      panel.append(header);

      const body = element("div", "flex flex-col gap-1 min-h-0");
      const quota = data && data.quota;
      const fiveHour = quotaWindow(quota, "GXU_FIVE_HOURLY");
      const weekly = quotaWindow(quota, "GXU_WEEKLY");

      if (fiveHour || weekly) {
        const group = element("div", "flex flex-col gap-px p-1");
        const plan = planLabel(quota.plan);
        group.append(
          element(
            "div",
            "text-sm px-2 pb-0 pt-1 text-foreground font-medium select-none",
            plan ? "Gemini Web · " + plan : "Gemini Web account",
          ),
        );
        if (fiveHour) group.append(quotaRow("Current usage", fiveHour));
        if (weekly) group.append(quotaRow("Weekly limit", weekly));
        body.append(group);
        panel.append(body);

        const note = footerNote("Google-reported", " · gemini.google.com");
        if (quota.stale) {
          note.append(document.createTextNode(" · cached"));
          note.title = quota.error
            ? "Last refresh failed: " + quota.error
            : "Showing the last successful refresh";
        }
        panel.append(note);
        return panel;
      }

      const group = element("div", "flex flex-col gap-px p-1");
      group.append(
        element(
          "div",
          "text-sm px-2 pb-0 pt-1 text-foreground font-medium select-none",
          "Gateway requests",
        ),
      );
      group.append(
        usageRow("Weekly window", windowTotals(data, "last_7d", WEEK), windowReset(data, "last_7d", WEEK)),
        usageRow("5h window", windowTotals(data, "last_5h", FIVE_HOURS), windowReset(data, "last_5h", FIVE_HOURS)),
      );
      body.append(group);
      panel.append(body);

      const note = footerNote("Google quota unavailable", "");
      if (data && data.quota_error) note.title = String(data.quota_error);
      panel.append(note);
      return panel;
    }

    function buildLoading() {
      const panel = element("div", "flex flex-col min-h-0 select-none");
      panel.setAttribute("data-testid", "model-quota-panel");
      const header = element(
        "div",
        "flex items-center justify-between gap-2 px-2 pb-1 text-sm font-medium text-muted-foreground",
      );
      header.append(element("span", "", "Usage"));
      const slot = element("span", "flex w-3 h-3 shrink-0 items-center justify-center");
      slot.append(element("span", "agyb-quota-spinner"));
      header.append(slot);
      panel.append(header);

      const status = element(
        "div",
        "flex flex-col items-center justify-center gap-2 py-8 text-sm text-muted-foreground",
      );
      status.setAttribute("role", "status");
      status.setAttribute("aria-live", "polite");
      status.append(element("span", "agyb-quota-spinner agyb-quota-spinner-lg"), element("span", "", "Refreshing..."));
      panel.append(status);
      return panel;
    }

    function buildError(error) {
      const panel = element("div", "flex flex-col min-h-0 select-none");
      panel.setAttribute("data-testid", "model-quota-panel");
      const header = element(
        "div",
        "flex items-center justify-between gap-2 px-2 pb-1 text-sm font-medium text-muted-foreground",
      );
      header.append(element("span", "", "Usage"));
      panel.append(header);
      const message = element(
        "div",
        "px-3 py-4 text-sm text-muted-foreground text-center",
        "No usage information available.",
      );
      message.title = error && error.message ? String(error.message) : String(error || "");
      panel.append(message);
      return panel;
    }

    let hideTimer = null;
    let refreshTimer = null;
    let currentPop = null;
    let currentRow = null;

    function closePopover() {
      if (hideTimer) {
        clearTimeout(hideTimer);
        hideTimer = null;
      }
      if (refreshTimer) {
        clearInterval(refreshTimer);
        refreshTimer = null;
      }
      if (currentPop) currentPop.remove();
      if (currentRow) delete currentRow.dataset.highlighted;
      currentPop = null;
      currentRow = null;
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
      const rowRect = row.getBoundingClientRect();
      const popRect = pop.getBoundingClientRect();
      const margin = 8;
      let top = rowRect.top;
      if (top + popRect.height > window.innerHeight - margin) {
        top = window.innerHeight - popRect.height - margin;
      }
      if (top < margin) top = margin;
      let left = rowRect.right + margin;
      if (left + popRect.width > window.innerWidth - margin) {
        left = rowRect.left - popRect.width - margin;
      }
      if (left < margin) {
        left = Math.max(margin, Math.min(window.innerWidth - popRect.width - margin, rowRect.left));
      }
      pop.style.top = Math.round(top) + "px";
      pop.style.left = Math.round(left) + "px";
    }

    async function fetchUsage() {
      const controller = new AbortController();
      const timeout = setTimeout(() => controller.abort(), 3000);
      try {
        const response = await fetch(gatewayUrl + "/usage.json", {
          cache: "no-store",
          headers: { Accept: "application/json" },
          signal: controller.signal,
        });
        if (!response.ok) throw new Error("HTTP " + response.status);
        return await response.json();
      } finally {
        clearTimeout(timeout);
      }
    }

    async function refreshOpen() {
      const pop = currentPop;
      const row = currentRow;
      if (!pop || !row) return;
      if (!document.body.contains(row)) {
        closePopover();
        return;
      }
      try {
        const data = await fetchUsage();
        if (currentPop !== pop) return;
        pop.replaceChildren(buildPanel(data));
      } catch (error) {
        if (currentPop !== pop) return;
        pop.replaceChildren(buildError(error));
      }
      position(pop, row);
    }

    async function openPopover(row) {
      keepOpen();
      if (currentPop && currentRow === row) return;
      closePopover();
      currentRow = row;
      row.dataset.highlighted = "true";

      const pop = element(
        "div",
        "agy-overlay surface-glass bg-card text-foreground rounded-[10px] border border-border shadow-md outline-none no-focus-ring",
      );
      pop.id = POP_ID;
      pop.setAttribute("role", "dialog");
      pop.setAttribute("aria-label", "Usage");
      pop.style.visibility = "hidden";
      pop.append(buildLoading());
      document.body.append(pop);
      currentPop = pop;
      position(pop, row);
      pop.style.visibility = "";

      pop.addEventListener("mouseenter", keepOpen);
      pop.addEventListener("mouseleave", scheduleClose);
      pop.addEventListener("pointerdown", (event) => event.stopPropagation());
      pop.addEventListener("click", (event) => event.stopPropagation());

      await refreshOpen();
      if (currentPop === pop) refreshTimer = setInterval(refreshOpen, 5000);
    }

    function findFooter(panel) {
      for (const child of panel.children) {
        if (
          child.classList.contains("flex") &&
          child.classList.contains("flex-col") &&
          child.classList.contains("gap-0.5")
        ) {
          return child;
        }
      }
      const footer = element("div", "flex flex-col gap-0.5");
      panel.append(footer);
      return footer;
    }

    function makeRow() {
      const wrap = element("div", "flex flex-col");
      wrap.id = ROW_ID;
      const separator = element("div", "h-px bg-border my-1 -mx-1 shrink-0");
      separator.setAttribute("aria-hidden", "true");

      const row = element(
        "div",
        "agy-overlay-item group w-full pr-2 pl-2 text-left text-compact cursor-pointer outline-none no-focus-ring transition-colors select-none flex items-center rounded-md pointer-coarse:min-h-11 py-1 gap-1.5 text-secondary-foreground justify-between hover:bg-secondary hover:text-foreground focus:bg-secondary focus:text-foreground data-[highlighted]:bg-secondary data-[highlighted]:text-foreground",
      );
      row.setAttribute("role", "menuitem");
      row.tabIndex = 0;
      row.setAttribute("data-testid", "agyb-model-selector-view-usage");

      const label = element("span", "flex items-center gap-1.5 min-w-0 flex-1 truncate");
      label.append(icon(SPEED_ICON, 16), element("span", "text-sm flex-1", "View Usage"));
      row.append(label);
      row.append(icon(CHEVRON_ICON, 18, "shrink-0 opacity-50"));

      row.addEventListener("mouseenter", () => {
        void openPopover(row);
      });
      row.addEventListener("mouseleave", scheduleClose);
      row.addEventListener("mousedown", (event) => {
        event.preventDefault();
        event.stopPropagation();
      });
      row.addEventListener("click", (event) => {
        event.preventDefault();
        event.stopPropagation();
        void openPopover(row);
      });
      row.addEventListener("focus", () => {
        void openPopover(row);
      });
      row.addEventListener("keydown", (event) => {
        if (event.key === "Enter" || event.key === " ") {
          event.preventDefault();
          void openPopover(row);
        }
      });

      wrap.append(separator, row);
      return wrap;
    }

    function ensureRow() {
      if (!document.body) return;
      const panel = document.querySelector('[data-testid="model-selector-panel"]');
      if (!panel) {
        closePopover();
        return;
      }
      const existing = document.getElementById(ROW_ID);
      if (existing && panel.contains(existing)) return;
      if (existing) existing.remove();
      closePopover();

      const footer = findFooter(panel);
      if (footer.querySelector('[data-testid="model-selector-view-usage"]')) return;
      footer.prepend(makeRow());
    }

    function configure(gateway) {
      const nextGateway = normalizeGateway(gateway);
      if (nextGateway === gatewayUrl) return;
      gatewayUrl = nextGateway;
      if (currentPop) void refreshOpen();
    }

    let ensureTimer = null;
    function scheduleEnsure() {
      if (ensureTimer) return;
      ensureTimer = setTimeout(() => {
        ensureTimer = null;
        ensureRow();
      }, 100);
    }

    document.head.append(style);
    const observer = new MutationObserver(scheduleEnsure);
    observer.observe(document.body, { childList: true, subtree: true });
    document.addEventListener(
      "keydown",
      (event) => {
        if (event.key === "Escape") closePopover();
      },
      true,
    );
    document.addEventListener(
      "pointerdown",
      (event) => {
        if (!currentPop) return;
        if (currentPop.contains(event.target)) return;
        if (currentRow && currentRow.contains(event.target)) return;
        closePopover();
      },
      true,
    );
    window.addEventListener("resize", () => {
      if (currentPop && currentRow) position(currentPop, currentRow);
    });

    window[INSTALL_FLAG] = { configure, ensure: ensureRow };
    ensureRow();
  }

  if (document.readyState === "loading") {
    document.addEventListener("DOMContentLoaded", start, { once: true });
  } else {
    start();
  }
})();
