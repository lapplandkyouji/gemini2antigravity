// Injected into Antigravity's hub renderer by `agyb serve` over the Chrome
// DevTools Protocol. It adds a "View Usage" item to the model picker and shows
// a flyout that mirrors the native quota panel: the same header, group titles,
// limit rows, percentages, rings and reset text.
//
// Antigravity's native quota API is backed by Google Cloud and returns an empty
// summary when the app runs through this gateway. The flyout therefore reports
// a local rolling request budget (see AGY_5H_LIMIT and AGY_WEEKLY_LIMIT), not
// Google quota. It only reads local usage metadata; it never touches prompts,
// replies, cookies or account identifiers.
//
// This file is embedded in the agyb binary. The __AGYB_*__ placeholders are
// replaced before injection.
(() => {
  "use strict";

  const GATEWAY_DEFAULT = "__AGYB_GATEWAY_URL__";
  const FIVE_HOUR_LIMIT_DEFAULT = "__AGYB_5H_LIMIT__";
  const WEEKLY_LIMIT_DEFAULT = "__AGYB_WEEKLY_LIMIT__";

  const STYLE_ID = "agyb-usage-menu-style";
  const ROW_ID = "agyb-usage-menu-row";
  const POP_ID = "agyb-usage-menu-popover";
  const INSTALL_FLAG = "__agybUsageMenuInstalled";
  const FIVE_HOURS = 5 * 60 * 60 * 1000;
  const WEEK = 7 * 24 * 60 * 60 * 1000;

  const installed = window[INSTALL_FLAG];
  if (installed && typeof installed.configure === "function") {
    installed.configure(GATEWAY_DEFAULT, FIVE_HOUR_LIMIT_DEFAULT, WEEKLY_LIMIT_DEFAULT);
    installed.ensure();
    return;
  }
  if (installed) return;
  window[INSTALL_FLAG] = true;

  function normalizeGateway(value) {
    return String(value || "").trim().replace(/\/+$/, "");
  }

  function positiveInt(value, fallback) {
    const number = Number(value);
    if (!Number.isFinite(number) || number <= 0) return fallback;
    return Math.max(1, Math.round(number));
  }

  const SPEED_ICON =
    "M479.04-325.92q33.58-1.08 49.27-24.23L689.64-583.84q8.59-12.93-1.95-23.47t-23.49-1.97L430.15-448.31q-23.54,15.69-25.42,48.27t19.42,53.88t54.88,20.23ZM480-780q39.46,0 75.42,7.15t70.12,22.08q12.15,4.85 24.19,17.31t6.15,23.61t-25.42,14.81t-32.31-1.19q-28.08-12.08-57.23-17.92T480-720q-133,0-226.5,93.5T160-400q0,42 11.5,83T204-240H756q23-38 33.5-79T800-404q0-28.31-5.65-58.12t-17.73-57.27q-4.85-12.77-2-24.92t13.46-20.13q9.85-7.25 21.51-4.02t16.5,14.15q17.31,37.69 25.31,74.19T860-405.23q0.62,54.31-12.23,102.65T809.08-208q-7.92,13-22.31,20.5T756-180H204q-16,0-30.19-7.69t-22.88-21.85Q128-249.54 114-296.77T100-400q0-78.38 29.74-147.37t81.19-120.85t120.99-81.82T480-780Zm4.31,295.69Z";
  const CHEVRON_ICON = "M517.85-480l-184-184L376-706.15L602.15-480L376-253.85L333.85-296l184-184Z";

  function start() {
    let gatewayUrl = normalizeGateway(GATEWAY_DEFAULT);
    let fiveHourLimit = positiveInt(FIVE_HOUR_LIMIT_DEFAULT, 13);
    let weeklyLimit = positiveInt(WEEKLY_LIMIT_DEFAULT, 50);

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

    function recentTotals(data, spanMs) {
      const totals = { requests: 0, errors: 0, total_tokens: 0 };
      const now = Date.now();
      for (const entry of data.recent || []) {
        const time = Date.parse(entry.time);
        if (!Number.isFinite(time) || time > now || now - time > spanMs) continue;
        totals.requests += 1;
        if (entry.status === "error") totals.errors += 1;
        totals.total_tokens += Number(entry.total_tokens) || 0;
      }
      return totals;
    }

    function windowTotals(data, key, spanMs) {
      const value = data.windows && data.windows[key];
      if (value && typeof value.requests === "number") return value;
      return recentTotals(data, spanMs);
    }

    function windowReset(data, key, spanMs) {
      const value = data.windows && data.windows[key];
      if (value && value.resets_at) {
        const time = Date.parse(value.resets_at);
        if (Number.isFinite(time)) return time;
      }
      let oldest = 0;
      const now = Date.now();
      for (const entry of data.recent || []) {
        const time = Date.parse(entry.time);
        if (!Number.isFinite(time) || time > now || now - time > spanMs) continue;
        if (!oldest || time < oldest) oldest = time;
      }
      return oldest ? oldest + spanMs : 0;
    }

    function ring(fraction) {
      const radius = 13;
      const circumference = 2 * Math.PI * radius;
      const value = Math.max(0, Math.min(1, fraction));
      const color =
        value < 0.1
          ? "stroke-red-500 dark:stroke-red-600"
          : value < 0.25
            ? "stroke-yellow-500 dark:stroke-yellow-600"
            : "stroke-green-500 dark:stroke-green-600";

      const wrapper = element(
        "div",
        "relative rounded-full bg-muted/20 dark:bg-muted/10 flex items-center justify-center flex-shrink-0 w-4 h-4",
      );
      const ns = "http://www.w3.org/2000/svg";
      const svg = document.createElementNS(ns, "svg");
      svg.setAttribute("aria-hidden", "true");
      svg.setAttribute("viewBox", "0 0 32 32");
      svg.setAttribute("shape-rendering", "geometricPrecision");
      svg.setAttribute("class", "w-full h-full transform -rotate-90");

      const track = document.createElementNS(ns, "circle");
      track.setAttribute("cx", "16");
      track.setAttribute("cy", "16");
      track.setAttribute("r", String(radius));
      track.setAttribute("fill", "transparent");
      track.setAttribute("stroke", "currentColor");
      track.setAttribute("stroke-opacity", "0.4");
      track.setAttribute("class", "text-muted-foreground");
      track.setAttribute("stroke-width", "3");

      const progress = document.createElementNS(ns, "circle");
      progress.setAttribute("data-testid", "quota-progress-circle");
      progress.setAttribute("cx", "16");
      progress.setAttribute("cy", "16");
      progress.setAttribute("r", String(radius));
      progress.setAttribute("fill", "transparent");
      progress.setAttribute("class", color);
      progress.setAttribute("stroke-width", "4");
      progress.setAttribute("stroke-dasharray", String(circumference));
      progress.setAttribute("stroke-dashoffset", String(circumference - value * circumference));
      progress.setAttribute("stroke-linecap", "butt");

      svg.append(track, progress);
      wrapper.append(svg);
      return wrapper;
    }

    function limitRow(label, totals, limit, resetAt) {
      const used = Number(totals.requests) || 0;
      const fraction = Math.max(0, Math.min(1, 1 - used / limit));
      const percent = Math.round(fraction * 100);

      const row = element(
        "div",
        "grid grid-cols-[minmax(0,1fr)_auto] items-center gap-x-3 px-2 py-1 rounded-md text-sm",
      );
      row.append(element("span", "truncate text-muted-foreground", label));

      const right = element("span", "flex items-center justify-end gap-1.5");
      right.append(
        element(
          "span",
          percent <= 20 ? "font-medium text-warning" : "text-muted-foreground",
          percent + "% left",
        ),
      );
      right.append(ring(fraction));
      row.append(right);

      let subtext = formatReset(resetAt);
      if (!subtext && used === 0) subtext = "No requests in this window";
      if (subtext) row.append(element("span", "col-span-2 truncate text-muted-foreground", subtext));
      return row;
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
      const group = element("div", "flex flex-col gap-px p-1");
      group.append(element("div", "text-sm px-2 pb-0 pt-1 text-foreground font-medium select-none", "Gemini Models"));

      const weekly = windowTotals(data, "last_7d", WEEK);
      const fiveHour = windowTotals(data, "last_5h", FIVE_HOURS);
      group.append(
        limitRow("Weekly limit", weekly, weeklyLimit, windowReset(data, "last_7d", WEEK)),
        limitRow("5h limit", fiveHour, fiveHourLimit, windowReset(data, "last_5h", FIVE_HOURS)),
      );
      body.append(group);
      panel.append(body);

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
      link.textContent = "Local gateway budget";
      note.append(link, document.createTextNode(" · " + weeklyLimit + "/week · " + fiveHourLimit + "/5h"));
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

    function configure(gateway, fiveHour, weekly) {
      const nextGateway = normalizeGateway(gateway);
      const nextFiveHour = positiveInt(fiveHour, fiveHourLimit);
      const nextWeekly = positiveInt(weekly, weeklyLimit);
      if (nextGateway === gatewayUrl && nextFiveHour === fiveHourLimit && nextWeekly === weeklyLimit) return;
      gatewayUrl = nextGateway;
      fiveHourLimit = nextFiveHour;
      weeklyLimit = nextWeekly;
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
