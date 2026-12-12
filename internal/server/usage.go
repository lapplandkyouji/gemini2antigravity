package server

import (
	"gemini-web-to-api/internal/usage"

	"github.com/gofiber/fiber/v3"
	"go.uber.org/zap"
)

// RegisterUsageRoutes exposes the local usage viewer. It is read-only and
// contains only model names, token counts, durations and statuses; prompts,
// replies, cookies and account identifiers are never stored. The gateway binds
// to loopback by default, so the viewer is local to this machine.
func RegisterUsageRoutes(app *fiber.App, store *usage.Store, log *zap.Logger) {
	app.Get("/usage", func(c fiber.Ctx) error {
		c.Set(fiber.HeaderContentType, "text/html; charset=utf-8")
		c.Set(fiber.HeaderCacheControl, "no-store")
		return c.SendString(usageDashboardHTML)
	})
	app.Get("/usage.json", func(c fiber.Ctx) error {
		summary, err := store.Summary()
		if err != nil {
			log.Warn("could not read gateway usage", zap.Error(err))
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"error": fiber.Map{
					"code":    500,
					"message": "could not read gateway usage",
					"status":  "INTERNAL",
				},
			})
		}
		c.Set(fiber.HeaderCacheControl, "no-store")
		return c.JSON(summary)
	})
}

const usageDashboardHTML = `<!doctype html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Gemini Web gateway usage</title>
<style>
  :root {
    color-scheme: dark;
    --bg: #0b1020;
    --panel: #131a2e;
    --panel-2: #18213a;
    --border: #283451;
    --text: #e8edf9;
    --muted: #93a1c0;
    --accent: #7c9cff;
    --good: #4ade80;
    --bad: #f87171;
  }
  * { box-sizing: border-box; }
  body {
    margin: 0;
    font-family: ui-sans-serif, system-ui, -apple-system, "Segoe UI", sans-serif;
    background: radial-gradient(1200px 600px at 20% -10%, #1a2650 0%, var(--bg) 55%);
    color: var(--text);
    min-height: 100vh;
  }
  main { max-width: 1180px; margin: 0 auto; padding: 32px 20px 72px; }
  header { display: flex; gap: 16px; align-items: flex-start; justify-content: space-between; flex-wrap: wrap; }
  h1 { font-size: 24px; margin: 0 0 6px; letter-spacing: -0.02em; }
  .sub { color: var(--muted); font-size: 13px; line-height: 1.6; }
  .actions { display: flex; gap: 10px; align-items: center; }
  button, a.button {
    border: 1px solid var(--border);
    background: var(--panel);
    color: var(--text);
    border-radius: 8px;
    padding: 8px 12px;
    font-size: 13px;
    cursor: pointer;
    text-decoration: none;
  }
  button:hover, a.button:hover { border-color: var(--accent); }
  .dot { width: 7px; height: 7px; border-radius: 50%; background: var(--good); display: inline-block; margin-right: 6px; }
  .dot.paused { background: var(--muted); }
  section { margin-top: 26px; }
  h2 { font-size: 14px; text-transform: uppercase; letter-spacing: 0.08em; color: var(--muted); margin: 0 0 12px; }
  .cards { display: grid; grid-template-columns: repeat(auto-fit, minmax(150px, 1fr)); gap: 12px; }
  .card {
    background: linear-gradient(180deg, var(--panel-2), var(--panel));
    border: 1px solid var(--border);
    border-radius: 12px;
    padding: 14px 16px;
  }
  .label { color: var(--muted); font-size: 11px; text-transform: uppercase; letter-spacing: 0.07em; }
  .value { font-size: 24px; font-weight: 650; margin-top: 6px; font-variant-numeric: tabular-nums; }
  .hint { color: var(--muted); font-size: 12px; margin-top: 4px; }
  .panel { background: var(--panel); border: 1px solid var(--border); border-radius: 12px; overflow: hidden; }
  table { width: 100%; border-collapse: collapse; font-size: 13px; }
  th, td { padding: 10px 14px; text-align: left; border-bottom: 1px solid var(--border); white-space: nowrap; }
  th { color: var(--muted); font-weight: 600; font-size: 11px; text-transform: uppercase; letter-spacing: 0.06em; }
  tr:last-child td { border-bottom: none; }
  td.num, th.num { text-align: right; font-variant-numeric: tabular-nums; }
  .status-ok { color: var(--good); }
  .status-error { color: var(--bad); }
  .empty { padding: 28px 18px; color: var(--muted); text-align: center; }
  .path { margin-top: 10px; font-family: ui-monospace, SFMono-Regular, Consolas, monospace; font-size: 11px; color: var(--muted); word-break: break-all; }
  .error { margin-top: 18px; border: 1px solid #7f1d1d; background: #2a1114; color: #fecaca; padding: 12px 14px; border-radius: 10px; display: none; }
  footer { margin-top: 30px; color: var(--muted); font-size: 12px; }
</style>
</head>
<body>
<main>
  <header>
    <div>
      <h1>Gemini Web gateway usage</h1>
      <div class="sub">
        Local, metadata-only history for requests sent to Gemini Web.<br>
        No prompts, replies, cookies or account identifiers are stored.
      </div>
      <div class="path" id="path"></div>
    </div>
    <div class="actions">
      <span class="sub"><span class="dot" id="dot"></span><span id="state">live</span></span>
      <button id="toggle" type="button">Pause</button>
      <a class="button" href="/usage.json">JSON</a>
    </div>
  </header>

  <div class="error" id="error"></div>

  <section>
    <h2>All time</h2>
    <div class="cards" id="totals"></div>
  </section>

  <section>
    <h2>Today</h2>
    <div class="cards" id="today"></div>
  </section>

  <section>
    <h2>By model</h2>
    <div class="panel"><table>
      <thead><tr>
        <th>Model</th><th>Effort</th><th class="num">Requests</th><th class="num">Errors</th>
        <th class="num">Prompt</th><th class="num">Completion</th><th class="num">Thought</th>
        <th class="num">Total tokens</th><th class="num">Avg time</th>
      </tr></thead>
      <tbody id="models"></tbody>
    </table></div>
  </section>

  <section>
    <h2>By day</h2>
    <div class="panel"><table>
      <thead><tr>
        <th>Day</th><th class="num">Requests</th><th class="num">Errors</th>
        <th class="num">Prompt</th><th class="num">Completion</th><th class="num">Thought</th>
        <th class="num">Total tokens</th><th class="num">Time</th>
      </tr></thead>
      <tbody id="days"></tbody>
    </table></div>
  </section>

  <section>
    <h2>Recent attempts</h2>
    <div class="panel"><table>
      <thead><tr>
        <th>Time</th><th>Model</th><th>Effort</th><th>Mode</th><th>Status</th>
        <th class="num">Duration</th><th class="num">Prompt</th><th class="num">Completion</th>
        <th class="num">Thought</th><th class="num">Total</th>
      </tr></thead>
      <tbody id="recent"></tbody>
    </table></div>
  </section>

  <footer>Refresh every 5 seconds. Data is appended to the JSONL file shown above.</footer>
</main>
<script>
(function () {
  var paused = false;
  var timer = null;

  function el(tag, text, className) {
    var node = document.createElement(tag);
    if (text !== undefined && text !== null) node.textContent = String(text);
    if (className) node.className = className;
    return node;
  }
  function num(value) { return Number(value || 0).toLocaleString(); }
  function duration(ms) {
    ms = Number(ms || 0);
    if (ms < 1000) return Math.round(ms) + " ms";
    if (ms < 60000) return (ms / 1000).toFixed(1) + " s";
    return (ms / 60000).toFixed(1) + " min";
  }
  function card(label, value, hint) {
    var box = el("div", null, "card");
    box.appendChild(el("div", label, "label"));
    box.appendChild(el("div", value, "value"));
    if (hint) box.appendChild(el("div", hint, "hint"));
    return box;
  }
  function setCards(target, totals) {
    target.replaceChildren(
      card("Requests", num(totals.requests)),
      card("Errors", num(totals.errors)),
      card("Prompt tokens", num(totals.prompt_tokens)),
      card("Completion tokens", num(totals.completion_tokens)),
      card("Thought tokens", num(totals.thought_tokens)),
      card("Total tokens", num(totals.total_tokens)),
      card("Gateway time", duration(totals.duration_ms))
    );
  }
  function cell(text, className) { return el("td", text, className); }
  function numCell(text) { return cell(text, "num"); }
  function emptyRow(body, columns) {
    var row = el("tr");
    var td = el("td", "No data yet.", "empty");
    td.colSpan = columns;
    row.appendChild(td);
    body.replaceChildren(row);
  }
  function renderModels(rows) {
    var body = document.getElementById("models");
    if (!rows || rows.length === 0) { emptyRow(body, 9); return; }
    body.replaceChildren.apply(body, rows.map(function (row) {
      var tr = el("tr");
      tr.appendChild(cell(row.model || "unknown"));
      tr.appendChild(cell(row.effort || "auto"));
      tr.appendChild(numCell(num(row.requests)));
      tr.appendChild(numCell(num(row.errors)));
      tr.appendChild(numCell(num(row.prompt_tokens)));
      tr.appendChild(numCell(num(row.completion_tokens)));
      tr.appendChild(numCell(num(row.thought_tokens)));
      tr.appendChild(numCell(num(row.total_tokens)));
      tr.appendChild(numCell(duration(row.requests ? row.duration_ms / row.requests : 0)));
      return tr;
    }));
  }
  function renderDays(rows) {
    var body = document.getElementById("days");
    if (!rows || rows.length === 0) { emptyRow(body, 8); return; }
    body.replaceChildren.apply(body, rows.map(function (row) {
      var tr = el("tr");
      tr.appendChild(cell(row.day));
      tr.appendChild(numCell(num(row.requests)));
      tr.appendChild(numCell(num(row.errors)));
      tr.appendChild(numCell(num(row.prompt_tokens)));
      tr.appendChild(numCell(num(row.completion_tokens)));
      tr.appendChild(numCell(num(row.thought_tokens)));
      tr.appendChild(numCell(num(row.total_tokens)));
      tr.appendChild(numCell(duration(row.duration_ms)));
      return tr;
    }));
  }
  function renderRecent(rows) {
    var body = document.getElementById("recent");
    if (!rows || rows.length === 0) { emptyRow(body, 10); return; }
    body.replaceChildren.apply(body, rows.map(function (row) {
      var tr = el("tr");
      var when = row.time ? new Date(row.time).toLocaleString() : "";
      tr.appendChild(cell(when));
      tr.appendChild(cell(row.model || "unknown"));
      tr.appendChild(cell(row.effort || "auto"));
      tr.appendChild(cell(row.stream ? "stream" : "sync"));
      tr.appendChild(cell(row.status, row.status === "error" ? "status-error" : "status-ok"));
      tr.appendChild(numCell(duration(row.duration_ms)));
      tr.appendChild(numCell(num(row.prompt_tokens)));
      tr.appendChild(numCell(num(row.completion_tokens)));
      tr.appendChild(numCell(num(row.thought_tokens)));
      tr.appendChild(numCell(num(row.total_tokens)));
      return tr;
    }));
  }
  function showError(message) {
    var box = document.getElementById("error");
    box.textContent = message;
    box.style.display = message ? "block" : "none";
  }
  async function refresh() {
    try {
      var response = await fetch("/usage.json", { cache: "no-store" });
      if (!response.ok) throw new Error("HTTP " + response.status);
      var data = await response.json();
      setCards(document.getElementById("totals"), data.totals || {});
      setCards(document.getElementById("today"), data.today || {});
      renderModels(data.by_model);
      renderDays(data.by_day);
      renderRecent(data.recent);
      document.getElementById("path").textContent = data.path ? "File: " + data.path : "";
      showError("");
    } catch (error) {
      showError("Could not load usage: " + error.message);
    }
  }
  function setPaused(next) {
    paused = next;
    document.getElementById("toggle").textContent = paused ? "Resume" : "Pause";
    document.getElementById("state").textContent = paused ? "paused" : "live";
    document.getElementById("dot").className = paused ? "dot paused" : "dot";
    if (paused) {
      clearInterval(timer);
      timer = null;
    } else {
      refresh();
      timer = setInterval(refresh, 5000);
    }
  }
  document.getElementById("toggle").addEventListener("click", function () { setPaused(!paused); });
  refresh();
  timer = setInterval(refresh, 5000);
})();
</script>
</body>
</html>`
