<p align="center">
  <img src="assets/gemini.png" width="400" alt="Gemini Logo">
</p>

<p align="center">
  <a href="https://github.com/lapplandkyouji/gemini2antigravity/releases"><img src="https://img.shields.io/github/v/release/lapplandkyouji/gemini2antigravity?style=flat-square&logo=github&color=3670ad" alt="Release"></a>
  <a href="https://golang.org/"><img src="https://img.shields.io/badge/Go-1.21+-00ADD8?style=flat-square&logo=go" alt="Go Version"></a>
  <a href="https://www.docker.com/"><img src="https://img.shields.io/badge/Docker-Ready-2496ED?style=flat-square&logo=docker" alt="Docker"></a>
  <a href="https://github.com/lapplandkyouji/gemini2antigravity/pkgs/container/gemini2antigravity"><img src="https://img.shields.io/badge/GHCR-Ready-2496ED?style=flat-square&logo=github" alt="GHCR"></a>
  <a href="https://github.com/lapplandkyouji/gemini2antigravity/blob/main/LICENSE"><img src="https://img.shields.io/github/license/lapplandkyouji/gemini2antigravity?style=flat-square&color=orange" alt="License"></a>
  <img src="https://img.shields.io/badge/Maintained%3F-yes-green.svg?style=flat-square" alt="Maintained">
</p>

<p align="center">
  <a href="https://github.com/lapplandkyouji/gemini2antigravity/stargazers"><img src="https://img.shields.io/github/stars/lapplandkyouji/gemini2antigravity?style=flat-square&color=gold&label=stars" alt="Stars"></a>
  <a href="https://github.com/lapplandkyouji/gemini2antigravity/issues"><img src="https://img.shields.io/github/issues/lapplandkyouji/gemini2antigravity?style=flat-square&color=red&label=issues" alt="Issues"></a>
  <img src="https://img.shields.io/badge/PRs-welcome-brightgreen.svg?style=flat-square" alt="PRs Welcome">
</p>

<h1 align="center">Gemini2Antigravity 🚀</h1>

<p align="center">
  <b>Bring Gemini Web into Antigravity — with the models and reasoning levels your account can actually use.</b><br/>
  A local Go gateway with live catalog discovery, CDP injection, OpenAI/Claude/Gemini-compatible APIs, and the real Google quota.
</p>

<p align="center">
  <a href="README.vi.md">Tiếng Việt</a> | English
</p>

<p align="center">
  <b>Owned and maintained by <a href="https://github.com/lapplandkyouji">@lapplandkyouji</a></b><br/>
  Based on <a href="https://github.com/ntthanh2603/gemini-web-to-api">gemini-web-to-api</a> by <a href="https://github.com/ntthanh2603">@ntthanh2603</a>
</p>

> [!NOTE]
> This project is intended for **research and educational purposes only**. Please use responsibly and refrain from any commercial use.

> [!WARNING]
> This project is not affiliated with Google. It uses reverse-engineered web cookies and may not comply with [Google's Terms of Service](https://policies.google.com/terms). Use at your own risk — the author assumes no responsibility for any account actions or data loss.

---

## 🎯 Why Gemini2Antigravity?

Antigravity is a solid client, but its model picker is fixed — and a model shown in Gemini Web is not always a model your Google account can actually use.

**Gemini2Antigravity** is a local bridge that:

- ✅ Uses your existing Gemini Web session — no API key, no Google Cloud project
- ✅ Reads the live model registry and reasoning levels from that account
- ✅ Publishes only the models and levels the account can really use
- ✅ Hides entitlement dead ends such as **Deeper analysis (Neon)** and answers direct calls with a clear `403`
- ✅ Injects the catalog into Antigravity over CDP — the Antigravity binary is never patched
- ✅ Serves the same catalog through OpenAI, Claude, and Gemini-compatible endpoints
- ✅ Shows Google's real five-hour and weekly quota, never an invented percentage

**Built for**:

- Running Antigravity with the Gemini Web models your subscription actually grants
- One local gateway for Antigravity, the OpenAI SDK, the Claude SDK, and Gemini SDK clients
- Diagnosing model and entitlement problems with explicit errors instead of silent fallback
- Researching local web-session bridges without modifying closed-source binaries

---

## ⚡ Quick Start

### 🐳 Option A — Docker Run (no setup required)

> No cloning needed — pull and run directly from the registry.

**Step 1 — Get your cookies**

> [!WARNING]
> Keep these values secure and **never share or commit them** — they provide direct access to your Google account.

1. Go to [gemini.google.com](https://gemini.google.com) and sign in
2. Press `F12` → **Network**, reload Gemini, and select a
   `batchexecute?rpcids=otAQ7b` request
3. Copy its complete `Cookie` request header. If the request URL contains an
   account slot such as `/u/2/`, also use `GEMINI_AUTH_USER="2"` below.

**Step 2 — Run**

```bash
docker run -d -p 4981:4981 \
  -e GEMINI_COOKIES="your_complete_cookie_header" \
  -e GEMINI_AUTH_USER="2" \
  -e GEMINI_REFRESH_INTERVAL=1440 \
  -e GEMINI_MAX_RETRIES=3 \
  -e GEMINI_TEMPORARY=false \
  -e APP_ENV=production \
  -e RATE_LIMIT_ENABLED=true \
  -e RATE_LIMIT_WINDOW_MS=60000 \
  -e RATE_LIMIT_MAX_REQUESTS=10 \
  -e GEMINI_MAX_CONCURRENT=1 \
  -e GEMINI_MIN_GAP_MS=1500 \
  -e GEMINI_MAX_GAP_MS=4000 \
  -v ./cookies:/home/appuser/.cookies \
  --tmpfs /tmp:rw,size=512m \
  --tmpfs /home/appuser/.cache:rw,size=256m \
  --name gemini2antigravity \
  --restart unless-stopped \
  ghcr.io/lapplandkyouji/gemini2antigravity:latest
```

**Done!** Jump to [Test it](#-test-it). 🎉

---

### 🛠️ Option B — Build from source

> Use this if you want to build for a specific architecture (amd64, arm64, etc.) or modify the source code.

**Step 1 — Clone the repository**

```bash
git clone https://github.com/lapplandkyouji/gemini2antigravity.git
cd gemini2antigravity
```

**Step 2 — Get your cookies and configure `.env`**

> [!WARNING]
> Keep these values secure and **never commit your `.env` file** — it contains credentials that provide access to your Google account.

1. Go to [gemini.google.com](https://gemini.google.com) and sign in
2. Press `F12` → **Network**, reload Gemini, and select a
   `batchexecute?rpcids=otAQ7b` request
3. Copy its complete `Cookie` request header into `GEMINI_COOKIES`.
4. Match `GEMINI_AUTH_USER` to the request URL. For example, use `2` when the
   URL contains `/u/2/`; leave it empty when there is no `/u/<number>/`.
   Always take the cookie and account slot from the same browser tab.
5. Create your `.env` from the example:

   ```bash
   cp .env.example .env
   ```

6. Paste the values into `.env`:

   ```env
   GEMINI_COOKIES=your_complete_cookie_header
   GEMINI_AUTH_USER=2
   GEMINI_REFRESH_INTERVAL=1440
   GEMINI_MAX_RETRIES=3
   GEMINI_TEMPORARY=false
   APP_ENV=production
   RATE_LIMIT_ENABLED=true
   RATE_LIMIT_WINDOW_MS=60000
   RATE_LIMIT_MAX_REQUESTS=10
   GEMINI_MAX_CONCURRENT=1
   GEMINI_MIN_GAP_MS=1500
   GEMINI_MAX_GAP_MS=4000
   ```

**Step 3 — Run**

Pick whichever method suits your setup:

| Method             | Command                        | Requirements                                                                                |
| ------------------ | ------------------------------ | ------------------------------------------------------------------------------------------- |
| 🐳 Docker Compose  | `docker compose up -d --build` | Docker                                                                                      |
| 🐹 Go direct       | `go run cmd/server/main.go`    | [Go 1.21+](https://golang.org/dl/)                                                          |
| ⚡ Task (dev mode) | `task dev`                     | [Task](https://taskfile.dev) + [Air](https://github.com/air-verse/air) (`task install-air`) |

> `task dev` runs the server with **hot reload**: Air rebuilds and restarts it whenever a `.go`, `.json` or `.env` file changes (config in `.air.toml`).

**Done!** Jump to [Test it](#-test-it). 🎉

---

### ✅ Test it

```bash
curl -X POST http://localhost:4981/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{"model": "gemini-auto", "messages": [{"role": "user", "content": "Hello!"}]}'
```

Your Gemini2Antigravity gateway is running at `http://localhost:4981` 🎉

---

## 🧩 Antigravity App + CLI (gateway mode)

`g2a` points the Antigravity App and CLI at this local gateway, replaces the
native model picker with Web-backed models, and restores native sign-in and
models when you uninstall. It edits only the shared config, backs it up first,
and keeps the gateway on loopback by default. Windows is the primary target;
the same commands work on macOS and Linux.

### Build and run

```powershell
go build -o bin\g2a.exe ./cmd/g2a

# Terminal 1: the gateway (real Gemini Web cookies required)
$env:GEMINI_COOKIES = '__Secure-1PSID=...; __Secure-1PSIDTS=...'
.\bin\g2a.exe serve

# Terminal 2: pick an ID from GET /v1beta/models, then restart Antigravity
# (omit --default-model to let the installer choose for this account)
.\bin\g2a.exe install --default-model gemini-auto-web --thinking-level high
```

Antigravity does not start the gateway itself. To keep it running after sign-in,
register the current binary once (opt-in; remove it with `g2a autostart disable`):

```powershell
.\bin\g2a.exe autostart enable
.\bin\g2a.exe autostart status
```

On Windows this writes a per-user Startup shortcut (started minimized); macOS
uses a LaunchAgent and Linux uses an XDG autostart entry. `install --autostart`
enables it in the same step. Re-run `autostart enable` after moving the binary.

The installer writes `~/.gemini/config/config.json` with:

- `gateway`: `enabled`, loopback `url`, and `wireProtocol: "genai"`.
- `models.list`: the live catalog, with Web model IDs ending in `-web`. Models
  the account cannot select (for example **Deeper analysis** without Neon) are
  omitted. For every model that reports thinking levels, the installer adds one
  effort variant per level (Low, Medium, High); a model with no selectable level
  gets one plain picker entry.
- `userSettings.verboseConversationSteps: true`, which makes Antigravity show
  the planner thought summaries as a collapsible **Thought for Ns** block.
  (The same switch is under **Appearance → Chat → Conversation steps**.)
  Thought blocks appear only when the Gemini Web account/model actually returns
  a thought summary. Accounts whose picker lists only **Auto** may answer
  without one; the gateway never invents reasoning that Gemini did not send.

### Thinking effort

Antigravity has no separate effort control and always sends its own
`thinkingBudget: 4096`. To make effort selectable inside the App, the installer
adds picker variants for the thinking levels the signed-in account actually
reports. A model that offers all three looks like:

```text
Auto (Web) · Low     gemini-auto-effort-low-web
Auto (Web) · Medium  gemini-auto-effort-medium-web
Auto (Web) · High    gemini-auto-effort-high-web
```

A model that reports only some levels gets only those variants, and a model with
no selectable level (for example an account whose **Auto** has none) gets a
single plain entry without an effort suffix. `GET /v1beta/models` exposes the
same set in the `thinkingLevels` field of each model.

Pick the level in the normal model picker; the gateway parses the suffix and
overrides the request budget, so the choice applies per conversation. The base
ID (`gemini-auto-web`) uses the model's first reported level (usually Low)
unless the request sets one. An explicit level the account cannot select returns
HTTP 400 listing the allowed levels; the gateway never silently substitutes a
different level. `install --thinking-level low|medium|high` only chooses which
variant is the initial default; it does not add levels the account does not
have.

### Usage viewer

The gateway records metadata-only usage for every upstream attempt, including
tool-bridge retries. No prompts, replies, cookies or account identifiers are
stored.

```powershell
.\bin\g2a.exe usage              # totals, by model, by day, recent attempts
.\bin\g2a.exe usage --json       # raw summary for scripts
.\bin\g2a.exe usage --open       # open the dashboard in a browser
```

The dashboard is also at `http://127.0.0.1:4981/usage`, with JSON at
`/usage.json`. It shows all-time and today's requests, errors, prompt,
completion, thought and total tokens, plus per-model and per-day tables. When
the Gemini Web page is readable it also shows Google's account-wide usage
limits. The JSONL file is `~/.gemini/g2a/usage.jsonl`; set `AGY_USAGE_PATH` to
move it.
`g2a usage` reads the gateway when it is running and falls back to the local
file when it is not.

#### Usage inside Antigravity

`g2a install` also installs a small UI plugin called **Gemini2Antigravity Usage**.
Open it from any conversation: side panel (Overview) -> **Plugins** ->
**Gateway Usage**. The panel renders in Antigravity's side pane, refreshes every
5 seconds, and falls back to the local JSONL file when the gateway is stopped.
It is a Node sidecar built on Antigravity's sidecar SDK; it does not patch or
modify the App binary. Use `--no-usage-panel` to skip it. `uninstall` removes
the panel and its sidecar state, unless you pass `--keep-usage-panel`.

#### Usage in the model picker

On Windows, `g2a install` also adds `--remote-debugging-port=0` to the
Antigravity shortcuts (Start Menu, Desktop and taskbar pins). `g2a serve` reads
the chosen port from `%APPDATA%\Antigravity\DevToolsActivePort` and injects a
**View Usage** row into the model picker. The flyout follows the native quota
layout and shows Google's own numbers for the signed-in Gemini Web account:
**Current usage** and **Weekly limit**, each with **% used**, a usage ring and
**Resets in ...**.

The source is `https://gemini.google.com/u/<slot>/usage`, the same page Gemini
Web shows under **Usage limits**. The gateway fetches it with the cookies from
`.env`, reads the two published pools (`GXU_FIVE_HOURLY` and `GXU_WEEKLY`) and
caches the result for one minute. These are account-wide Gemini Web limits, not
per-model Antigravity quotas. If Google's page cannot be read, the flyout keeps
the last good snapshot and labels it **cached**; if there is no snapshot yet, it
falls back to clearly labelled gateway request counts instead of inventing a
percentage. It never stores prompts, replies, cookies or account identifiers.

The full token and per-model breakdown remain at
`http://127.0.0.1:4981/usage`.

This is runtime DOM injection over Chromium's loopback-only DevTools endpoint:
the App binary, `app.asar` and the language server are not modified.

Use `--no-usage-menu` to skip the shortcut change, `--keep-usage-menu` on
`uninstall` to leave it in place, or `AGY_UI_MENU=0` when running `g2a serve`
to disable injection. If you start Antigravity by another method, add
`--remote-debugging-port=0` to that command yourself. `AGY_ANTIGRAVITY_DEBUG_PORT`
overrides the detected port, and `AGY_UI_MENU_DEBUG=1` logs attach/detach events.

### Multiple Google accounts

The Gemini cookie is shared by the browser session, but the account is selected
by the slot in the URL. If the intended account is not the first one, set
`GEMINI_AUTH_USER` to that number (`/u/3/app` → `3`) and copy the cookie from the
same tab. A slot whose model registry lists only **Auto** has no separate
reasoning model; check another slot if you expected more. The live catalog is
authoritative, so use the IDs that `GET /v1beta/models` returns for the chosen
slot. Models whose policy marks them as an upgrade (for example **Deeper
analysis** without Neon) are hidden from the list; asking for one directly still
returns HTTP `403` with a clear message instead of falling back to another
model.

Quit the App and CLI before installing. `install` refuses to write while they
are running unless you pass `--force`; `--dry-run` prints the merged config
without touching anything.

### Model IDs

Antigravity reserves native-looking IDs such as `gemini-3-flash` for its own
catalog, and a gateway using one can fail during checkpoint-model resolution.
The gateway therefore publishes every live model with a `-web` suffix, for
example `gemini-3-flash-web`, `gemini-auto-web` or
`gemini-deeper-analysis-web`, and advertises the registry's display names.
The plain names remain request aliases, so direct `/v1beta` and `/openai` calls
and CLI `--model` flags are unaffected. `install --default-model` accepts either
form and maps it to the Web-suffixed ID. Effort variants keep the `-web` suffix
at the very end so the hub still treats them as custom models.

### Restore native Antigravity

```powershell
# Quit Antigravity and the CLI first
.\bin\g2a.exe uninstall
```

`uninstall` removes only `gateway` and `models`; plugins, sidecars and
userSettings are preserved. It also puts back the previous Conversation steps
preference if it is still the verbose value the installer set, then forgets the
restore record. On Windows it restores the original Antigravity shortcut
arguments too, unless you pass `--keep-usage-menu`. Restart the App to return to
Google sign-in and the native model list.

> Free-tier accounts still obey Gemini Web quotas. Keep the installer's
> conservative defaults: one request at a time, a 128k context and a 65k output
> cap, and a low-cost model unless you need deeper analysis. Lower
> `GEMINI_MAX_CONCURRENT` and raise the pacing gaps if Gemini starts blocking
> requests.
>
> Gemini Web sometimes returns a canned failure reply instead of an answer.
> The gateway retries it like the web UI's **Redo**, including while streaming,
> without sending the failure text to the client. If a conversation keeps
> failing after the retries, it is usually too long for the upstream model:
> start a new chat or compact the history and try again.
>
> **Deeper analysis (Neon)** follows the account's own model policy. The
> gateway lists it when Google reports it as selectable for the signed-in
> account and hides it when the policy marks it as an upgrade the account has
> not unlocked. The Usage page's Neon tier flags are not used: some Pro
> accounts can use Deeper while those flags stay false. A direct request for a
> hidden model still returns HTTP `403` with
> `Deeper analysis (Neon) is not available for this Gemini account`; it does not
> retry the canned reply, fall back to another model or blame the conversation
> length. Choose **Auto** or **Everyday help** on those accounts.

### Troubleshooting

For cookie/session problems, hidden models and `403` entitlement errors, quota
staleness, TLS/proxy failures, and Antigravity attach/install issues, see
[docs/TROUBLESHOOTING.md](docs/TROUBLESHOOTING.md). Vietnamese notes are in
[README.vi.md](README.vi.md#xử-lý-sự-cố).

---

## ✨ Features

- 🌉 **Universal AI Bridge**: One server, three protocols (OpenAI, Claude, Gemini)
- 🧩 **Antigravity App + CLI**: gateway-mode installer with Web-suffixed model IDs, account-reported Low/Medium/High effort variants in the model picker, automatic config backup, verbose thought summaries when the Gemini Web model returns them, and a clean uninstall that restores native models
- 📊 **Local Usage Viewer**: a **View Usage** flyout in the model picker, an in-App side panel, `/usage` dashboard and `g2a usage` show request, error, prompt, completion, thought and total-token counts per model and per day without storing prompts or account data
- 🔌 **Drop-in Replacement**: Works with existing OpenAI / Claude / Gemini SDKs
- 🔄 **Smart Session Management**: Auto-rotates cookies to keep sessions alive
- ⚡ **High Performance**: Built with Go and Fiber for speed
- 🐳 **Production Ready**: Docker Compose support, Scalar UI, health checks
- 📝 **Well Documented**: Interactive API docs at `/docs`
- 🖼️ **Image Generation**: OpenAI-compatible text-to-image with authenticated `b64_json` output
- 🧩 **Image Inputs**: Remote URLs, `data:` URLs and multiple reference images in chat requests
- 🎬 **Video Generation**: Text-to-video (16:9 or 9:16 MP4) via Gemini Web's Videos tool, usable from the OpenAI (`client.videos`) and Google GenAI (`generate_videos`) SDKs
- 🧾 **Canvas**: Gemini Canvas code files and documents via any chat API — just use a `-canvas` model (e.g. `gemini-auto-canvas`)
- 🎵 **Music Generation**: Gemini Web's music tool through `client.audio.speech` (OpenAI) and `-music` models (Gemini)
- 🔢 **Token usage estimates**: Chat endpoints report plausible `usage` counts, streaming included, even though Gemini Web usually sends none — see [Token usage reporting](#token-usage-reporting)
- 🧹 **Clean Output**: Web-UI citation artifacts (`[cite: N]`, `[cite: N, M]`, `[cite_start]` and `?code_reference` / `?code_stdout` code-fence suffixes) are stripped from response text on every endpoint
- 🛠️ **Tool Calling**: OpenAI `tools`, Claude `tools` and Gemini `functionDeclarations` work through a prompt bridge, so agent apps can run their own tools (shell, files, git) — see [Tool calling](#tool-calling-agent-apps-shell-git-files)
- 🧱 **JSON Responses**: OpenAI `response_format` (`json_object` / `json_schema`) is asked for in the prompt, fenced or prose-wrapped replies are cleaned, and one repair attempt is made before falling back to the raw text

See [Image generation and image inputs](docs/image-generation.md) for tested examples, limitations and security guidance.
See [Video generation](docs/video-generation.md) for the video APIs and the [OpenAI](examples/openai_video_client.py) / [Gemini](examples/gemini_video_client.py) SDK examples.
See [Canvas](docs/canvas.md) and the [OpenAI](examples/openai_canvas_client.py) / [Gemini](examples/gemini_canvas_client.py) / [Claude](examples/claude_canvas_client.py) SDK examples for canvas mode.
See [Music generation](docs/music.md) and the [OpenAI](examples/openai_music_client.py) / [Gemini](examples/gemini_music_client.py) SDK examples.

### Token usage reporting

Gemini Web's wire format usually carries no token counts, so the chat endpoints
report **estimates**: `usage` on OpenAI and Claude, `usageMetadata` on Gemini.
They come from a rune-based, per-script heuristic and are meant for context
tracking and relative load monitoring — they are **not billing-grade**. Output
counts include reasoning text. When a response carries `usageMetadata`, its
prompt, candidate and `thoughtsTokenCount` values are used instead, and any
count it leaves out falls back to the estimate. The local `/usage` dashboard and
`g2a usage` record the same per-attempt metadata for the gateway itself.

- **OpenAI**: streams end with a usage chunk when the request sets `stream_options: {"include_usage": true}`.
- **Claude**: streams carry usage in `message_start` and `message_delta`; `/messages/count_tokens` uses the same estimate as `usage.input_tokens`.
- **Gemini**: the last `streamGenerateContent` chunk carries `usageMetadata`.

Image, video and music generation report no token counts.

---

## 🛠️ Configuration

### Environment Variables

| Variable                  | Required | Default | Description                                                      |
| ------------------------- | -------- | ------- | ---------------------------------------------------------------- |
| `GEMINI_COOKIES`          | ✅ Yes   | —       | Complete Cookie request header copied from the Gemini Web tab    |
| `GEMINI_AUTH_USER`        | ❌ No    | —       | Google account slot from the Gemini URL, e.g. `2` for `/u/2/app` |
| `GEMINI_REFRESH_INTERVAL` | ❌ No    | `1440`  | Cookie rotation interval in minutes (minimum `10`), see below    |
| `GEMINI_MAX_RETRIES`      | ❌ No    | `3`     | Max retry attempts when an API call fails                        |
| `GEMINI_TEMPORARY`        | ❌ No    | `false` | Use temporary chats so API requests do not appear in Gemini Web history. When disabled, each API request is saved as a conversation. |
| `GEMINI_VIDEO_TIMEOUT_MINUTES` | ❌ No | `10` | Minutes a video job may take (maximum `60`); only one video job runs at a time |
| `GEMINI_COOKIE_API_KEY`   | ❌ No    | —       | Bearer token that enables `POST /admin/cookies`, see below       |
| `GEMINI_FIRST_RESPONSE_TIMEOUT_SECONDS` | ❌ No | `180` | Retry (like the web UI's Redo) when no answer arrives within this many seconds; `0` disables |
| `GEMINI_STREAM_IDLE_TIMEOUT_SECONDS` | ❌ No | `60` | Retry when the stream goes quiet this long after the answer started; `0` disables |
| `GEMINI_ERROR_REPLIES`    | ❌ No    | —       | Extra `\|`-separated canned failure replies to retry instead of returning |
| `GEMINI_MAX_CONCURRENT`   | ❌ No    | `0`     | Inference requests in flight at once (`1` recommended); `0` disables the cap |
| `GEMINI_CONCURRENCY_WAIT_SECONDS` | ❌ No | `120` | How long a request waits for a free slot before it is rejected |
| `GEMINI_MIN_GAP_MS`       | ❌ No    | `0`     | Lower bound of the random pause before each upstream call          |
| `GEMINI_MAX_GAP_MS`       | ❌ No    | `0`     | Upper bound of the random pause before each upstream call; `0` disables the pacing |
| `GEMINI_DEBUG_STREAM`     | ❌ No    | —       | Set to `1` to log every StreamGenerate chunk (for capturing new Gemini Web failure shapes) |
| `AGY_USAGE_PATH`          | ❌ No    | `~/.gemini/g2a/usage.jsonl` | Where `g2a` appends metadata-only usage entries |
| `AGY_UI_MENU`             | No    | `1`     | Set to `0` to disable the model picker **View Usage** injection |
| `AGY_UI_MENU_DEBUG`       | No    | -       | Set to `1` to log DevTools attach/detach events                  |
| `AGY_ANTIGRAVITY_DEBUG_PORT` | No | auto    | Override the port read from `%APPDATA%\Antigravity\DevToolsActivePort` |
| `PORT`                    | ❌ No    | `4981`  | Server port                                                      |
| `RATE_LIMIT_ENABLED`      | ❌ No    | `false` | Enable or disable rate limiting                                  |
| `RATE_LIMIT_WINDOW_MS`    | ❌ No    | `60000` | Rate limit time window in milliseconds                           |
| `RATE_LIMIT_MAX_REQUESTS` | ❌ No    | `10`    | Maximum number of requests allowed per time window               |

### Avoiding Gemini blocks (`GEMINI_REFRESH_INTERVAL`)

The server periodically rotates the `__Secure-1PSIDTS` cookie and refreshes the
Gemini session token to keep it alive. Doing this too often looks automated, and
Google may answer with `429`, "unusual traffic" pages or force you to sign in again.

- The default is **1440 minutes (24h)**. Values below **10** are raised to 10; `0` or
  negative values fall back to the default.
- If you still get blocked, keep the default (or go higher) and also keep
  `RATE_LIMIT_ENABLED=true` with a modest `RATE_LIMIT_MAX_REQUESTS`.
- If the session starts expiring between rotations (logs show
  `marking client unhealthy`), lower it again or copy a fresh cookie header.

### Avoiding Gemini blocks (`GEMINI_MAX_CONCURRENT`, `GEMINI_MIN_GAP_MS`, `GEMINI_MAX_GAP_MS`)

The rate limiter counts requests per minute. It says nothing about *when* those
requests land, and Gemini Web reacts to the timing: a fixed cadence is a strong
bot signal even when the volume is low. Two knobs handle this. Both are off by
default; the examples above turn them on with the recommended values.

- **`GEMINI_MAX_CONCURRENT` (recommended `1`)** caps how many inference requests may
  be in flight at once. Gemini Web rejects parallel requests from one session
  with `BardErrorInfo code [8 1095]`, so a burst that the per-minute limiter
  allows can still fail upstream. Extra requests wait for a slot up to
  `GEMINI_CONCURRENCY_WAIT_SECONDS` and are then rejected with `429` and the
  error code `concurrency_limit`.
- **`GEMINI_MIN_GAP_MS` / `GEMINI_MAX_GAP_MS` (recommended `1500` / `4000`)** put a
  random pause in front of every upstream call. The gap is drawn from that range
  and measured from the **end** of the previous request, so a slow answer does
  not shorten the quiet period. Set both to `0` to disable the pacing.

Only inference requests (the `POST` endpoints that ask Gemini for an answer) are
capped and paced; model lists, job status polls and file downloads are not. A
streamed answer keeps its slot until the stream ends. The concurrency limit runs
before the pacer, so with `GEMINI_MAX_CONCURRENT=1` only one request is ever
inside the pacer and the spacing needs no queue of its own.

### Updating cookies from a browser extension (`GEMINI_COOKIE_API_KEY`)

Set `GEMINI_COOKIE_API_KEY` to a long random value to let a browser extension
push a fresh session instead of restarting the container. When the variable is
unset the routes are not registered at all (they answer `404`), so existing
deployments are unaffected.

```bash
curl -X POST http://localhost:4981/admin/cookies \
  -H "Authorization: Bearer $GEMINI_COOKIE_API_KEY" \
  -H "Content-Type: application/json" \
  -d '{"cookies": "SID=...; __Secure-1PSID=...; __Secure-1PSIDTS=..."}'
```

- `cookies` must be the complete Cookie request header, exactly like
  `GEMINI_COOKIES`, and must contain both `__Secure-1PSID` and
  `__Secure-1PSIDTS`.
- The pushed session is verified against Google before it replaces the live one;
  a bad header returns `4xx` and leaves the current session untouched. The
  token is compared in constant time.
- Pushing the `__Secure-1PSIDTS` of a healthy live session returns `200` with
  `{"status":"noop"}` and does **not** contact Google, so extensions can push on
  every cookie change. If the session is unhealthy, the push is verified again,
  so re-pushing can recover it.
- The pushed header replaces `GEMINI_COOKIES` for later session refreshes and is
  saved to `.cookies/pushed-session.json`, so it survives a restart. Editing
  `GEMINI_COOKIES` afterwards makes the server use the edited value instead.
- `GET /admin/cookies` (same bearer token) reports a short SHA-256 fingerprint
  of `__Secure-1PSID`, the cache age, the last update time and the update
  source. It never returns cookie values.

### Configuration Priority

1. **Environment Variables** (highest priority)
2. **`.env` file**
3. **Defaults** (lowest priority)

---

## 🧪 Usage Examples

### Model selection

The provider discovers selectable models and their internal IDs from the signed-in account's Gemini Web model registry during session initialization and refresh. List the current choices with:

```bash
curl http://localhost:4981/openai/v1/models
```

Use a returned model ID in your requests. IDs are derived from Gemini's current
display labels, such as `gemini-3.6-flash` and `gemini-3.1-pro`; they are not a
fixed allowlist. Every selectable registry entry is returned, so newly added
Gemini models become available without a code update. Rows the account policy
marks as upgrade-only are omitted; a direct request for one still returns HTTP
403 instead of silently using another model. Category names returned
by Gemini remain aliases, and `gemini-advanced` is retained as a compatibility
alias for the discovered Pro category. An unavailable or unknown name returns
an error instead of silently selecting another model.

Many accounts now get Gemini Web's **Auto** picker. These accounts list only
`gemini-auto`: there is no separate Pro, Flash or Thinking model to select,
because Gemini chooses the model for each request and uses Pro only when the
account is allowed it. Use `gemini-auto` for every endpoint (and
`gemini-auto-canvas` / `gemini-auto-music` for Canvas and music). On the OpenAI
API, `reasoning_effort` accepts the levels in that model's `thinkingLevels`
field, usually `low`, `medium` and `high`. An empty list means the account
reports no selectable thinking level for the model. `gemini-pro` and
`gemini-advanced` return HTTP 400 on these accounts, and
the error message says to use `gemini-auto`. The examples in this README use
`gemini-auto`. If your account lists Pro, you can use `gemini-pro` instead.

Model names are not seeded locally. When Google adds, removes, or renames a model, use the names returned by this endpoint instead of relying on old Gemini API version names.

The `model` field in a completion response contains the resolved versioned
model ID (for example, a `gemini-advanced` request currently returns
`gemini-3.1-pro`). Generated self-introductions are ordinary model output and
can still be inaccurate.

Gemini Web may silently serve a lower-tier model after the selected model's
quota is exhausted. The proxy detects an unambiguous different model ID in the
protocol response and reports that model in `model`. The original caller value
is preserved in `requested_model`. This keeps the response truthful without
blocking a model that Gemini still advertises as selectable; after its quota
resets, `model` returns to the requested version.

### Thinking level (OpenAI-compatible chat)

Set `reasoning_effort` to `low`, `medium`, or `high` in
`POST /openai/v1/chat/completions`, including streaming requests:

```json
{
  "model": "gemini-3.6-flash",
  "reasoning_effort": "medium",
  "messages": [{"role": "user", "content": "Explain your answer."}]
}
```

Omitting this field uses the model's first reported level (usually `low`). The
other OpenAI values are clamped to the nearest Gemini level (`none` and
`minimal` → `low`, `xhigh` → `high`); a level the signed-in account cannot
select for that model returns HTTP 400 listing the allowed levels. The mapping
is based on Gemini 3.6 Flash browser captures; availability of thinking levels
on other models depends on Gemini Web and is published in `thinkingLevels`.

When Gemini thinks, the reasoning it reports is Google's thought **summary** —
the same status lines the Gemini web UI shows in its Thinking block (for
example, "Analyzing travel's impact on finances"). They are surfaced as
OpenAI's `reasoning_content`, Claude's `thinking` block, and Gemini's
`thought: true` part. Consecutive repeated lines are collapsed, and the lines
are newline-separated. This is not the model's full chain of thought: Gemini
Web does not send a verbatim trace over the wire, so no proxy can expose one.
An older inline `<ctrl94>`/`<ctrl95>` trace format is still parsed as a
fallback if it reappears.

### JSON responses (`response_format`, OpenAI-compatible chat)

`POST /openai/v1/chat/completions` accepts OpenAI's `response_format`, for both
streaming and non-streaming requests:

```json
{
  "model": "gemini-3.6-flash",
  "messages": [{"role": "user", "content": "Invent a person."}],
  "response_format": {
    "type": "json_schema",
    "json_schema": {
      "name": "person",
      "schema": {
        "type": "object",
        "properties": {"name": {"type": "string"}, "age": {"type": "integer"}},
        "required": ["name", "age"]
      }
    }
  }
}
```

Gemini Web has no JSON mode, so this is best-effort:

- The prompt asks for JSON only, with no code fences and no text around it.
- A `json` markdown code fence and any prose around the JSON are stripped before
  the reply is checked: `json_object` needs valid JSON that parses to an object,
  `json_schema` also needs the requested top-level type and every required key
  (deeper schema checks are not enforced). A reply that is broken as a whole is
  never answered with one of the objects nested inside it.
- A reply that does not match is sent back to Gemini **once** for a repair. That
  is a second request on your Google account, so it never loops, with or without
  tools: if the repair is still invalid, the raw reply is returned and a warning
  is logged.
- `{"type": "text"}` (the default) and unknown types are ignored. With tools, a
  reply without a tool call carries its JSON in the bridge's `content`; when the
  model calls a tool, the tool call is returned unchanged and JSON mode is
  skipped, so a tool call is never re-asked for JSON.

### Tool calling (agent apps: shell, git, files)

Gemini never runs commands itself, through this bridge or anywhere else. An
agent app that wants it to "run `git`" declares its own tools in the request;
the bridge passes them to Gemini and returns the model's choice as a standard
tool call; the **app** then runs the command on its own machine and sends the
result back in the next request.

| Protocol | Send tools as | Tool calls come back as |
| --- | --- | --- |
| OpenAI (`/openai/v1/chat/completions`) | `tools` (type `function`) | `message.tool_calls`, `finish_reason: "tool_calls"` |
| Claude (`/claude/v1/messages`) | `tools` | `tool_use` content blocks, `stop_reason: "tool_use"` |
| Gemini (`/gemini/v1beta/...:generateContent`) | `tools[].functionDeclarations` | `functionCall` parts |

```json
{
  "model": "gemini-3.6-flash",
  "messages": [{"role": "user", "content": "Show me the last commit."}],
  "tools": [{
    "type": "function",
    "function": {
      "name": "run_shell",
      "description": "Run a shell command on the user's computer and return its output",
      "parameters": {
        "type": "object",
        "properties": {"command": {"type": "string"}},
        "required": ["command"]
      }
    }
  }]
}
```

How it works and what to expect (OpenAI-compatible chat):

- Gemini Web has no native function calling, so the tool list is written into
  the prompt and Gemini is asked to answer with one JSON object: either tool
  calls or a plain reply.
- `tool_choice` accepts `auto` (the default), `none`, `required` and a named
  function.
- A tool call is checked before it is returned: the name must be one of your
  tools and every `required` argument must be set. An unusable reply is sent
  back to Gemini with a note on what was wrong, up to 3 attempts in all, and
  then the request fails with HTTP `502` (`api_error`). A broken tool call never
  reaches the client as plain text.
- With `stream: true`, tool calls arrive after Gemini has finished its answer,
  each in one chunk, rather than token by token.

**"I do not have shell / terminal access"**: if the model answers like this, it
received no tools. Make sure the app sends a non-empty `tools` array to this
provider: turn on tool / function calling (often called "agent mode") for the
custom provider, and set it up as an OpenAI-compatible provider with the base
URL `http://<host>:4981/openai/v1`. Some apps only send tools to their built-in
providers; a proxy cannot change that.

### OpenAI SDK (Python)

```python
from openai import OpenAI

client = OpenAI(
    base_url="http://localhost:4981/openai/v1",
    api_key="not-needed"
)

response = client.chat.completions.create(
    model="gemini-auto",
    messages=[{"role": "user", "content": "Hello!"}]
)
print(response.choices[0].message.content)
```

### Claude SDK (Python)

```python
from langchain_anthropic import ChatAnthropic

llm = ChatAnthropic(
    base_url="http://localhost:4981/claude",
    model="gemini-auto",
    api_key="not-needed"
)

response = llm.invoke("Explain quantum computing")
print(response.content)
```

### Gemini Native SDK (Python)

```python
from google import genai

client = genai.Client(
    api_key="not-needed",
    http_options={
        "base_url": "http://localhost:4981/gemini",
        "api_version": "v1beta",
    },
)

response = client.models.generate_content(
    model="gemini-auto",
    contents="Write a poem about coding",
)
print(response.text)
```

Install the maintained SDK with `pip install google-genai`. Both regular
generation and `generate_content_stream` are supported; the latter uses the
SDK's `alt=sse` transport.

### cURL

```bash
curl -X POST http://localhost:4981/openai/v1/chat/completions \
  -H "Content-Type: application/json" \
  -d '{
    "model": "gemini-auto",
    "messages": [{"role": "user", "content": "What is AI?"}],
    "stream": false
  }'
```

More examples are available in the [`examples/`](examples/) directory.

---

## 📘 API Documentation

Once running, visit **`http://localhost:4981/docs`** for interactive API documentation powered by [Scalar](https://scalar.com).

![Scalar UI](assets/swagger.png)

---

## 🤝 Contributing

Contributions are welcome! Please feel free to submit a Pull Request.

1. Fork the repository
2. Create your feature branch (`git checkout -b feature/amazing-feature`)
3. Commit your changes (`git commit -m 'Add some amazing feature'`)
4. Push to the branch (`git push origin feature/amazing-feature`)
5. Open a Pull Request

---

## 👤 Owner & maintainer

- **lapplandkyouji** ([@lapplandkyouji](https://github.com/lapplandkyouji)) — owner and maintainer

## 📜 Credits

- Based on **gemini-web-to-api** by **Nguyễn Tuấn Thành** ([@ntthanh2603](https://github.com/ntthanh2603)).

---

## 📄 License

This project is licensed under the MIT License — see the [LICENSE](LICENSE) file for details.

---

## ⭐ Star History

If you find this project useful, please consider giving it a star! ⭐

---

## 🔗 Links

- **GitHub**: [lapplandkyouji/gemini2antigravity](https://github.com/lapplandkyouji/gemini2antigravity)
- **Upstream**: [ntthanh2603/gemini-web-to-api](https://github.com/ntthanh2603/gemini-web-to-api)
- **Gemini Web**: [gemini.google.com](https://gemini.google.com)
- **Issues**: [Report a bug](https://github.com/lapplandkyouji/gemini2antigravity/issues)

---

**Owned and maintained by [@lapplandkyouji](https://github.com/lapplandkyouji). Originally based on [gemini-web-to-api](https://github.com/ntthanh2603/gemini-web-to-api) by [@ntthanh2603](https://github.com/ntthanh2603).**
