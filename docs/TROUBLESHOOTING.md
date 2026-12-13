# Troubleshooting

Start with the three read-only checks:

```bash
curl -s http://127.0.0.1:4981/health
curl -s http://127.0.0.1:4981/v1beta/models
curl -s http://127.0.0.1:4981/usage.json
```

`/health` proves the process is up. `/v1beta/models` proves the Gemini Web
session was accepted and the account catalog was read. `/usage.json` shows
whether recent attempts succeeded or which error they returned.

Never paste a cookie, token, prompt, reply, or account identifier into a public
issue. Redact them first.

## Cookie and session problems

### `401`, `403`, or "cookie is invalid or expired"

1. Sign in again at <https://gemini.google.com>.
2. Open DevTools → **Network**, reload, and select a `batchexecute?rpcids=otAQ7b`
   request.
3. Copy the **complete** `Cookie` request header and the account slot from the
   same tab (`/u/2/app` → `GEMINI_AUTH_USER=2`).
4. Update `.env`, or push the header through the cookie API when
   `GEMINI_COOKIE_API_KEY` is configured.
5. Restart the gateway once and check `/health` and `/v1beta/models`.

A `403` can also mean the model is not entitled for this account. Read the error
body before replacing the cookie.

### The session works briefly, then signs out

Use one gateway process per Gemini Web session. Two processes rotating the same
`__Secure-1PSIDTS` will invalidate each other within roughly two rotation
cycles. Stop the extra process, sign in again, and copy a fresh cookie.

A browser signed into the same Google account also rotates this cookie. Keep that
browser session closed while the gateway runs, or give the gateway its own
account; otherwise the browser can invalidate the gateway's saved session.

### The saved session differs from `.env`

The gateway keeps the live rotated session in `.cookies/pushed-session.json`
when a session is pushed or Google issues a new `__Secure-1PSIDTS`. If `.env`
has not changed since that session was saved, the gateway resumes it. To force a
new session, update `GEMINI_COOKIES` and restart. Do not edit the pushed-session
file by hand.

### Browser shows `/u/N`, cookie copied from slot `0`

Set `GEMINI_AUTH_USER=N` and copy the cookie from the `/u/N` tab. Mixing slots
produces a valid-looking session that reads the wrong account's catalog.

## Model list and entitlement

### `/v1beta/models` is empty

- The session was not accepted, or model discovery failed.
- Check the gateway log for `failed to discover Gemini models`.
- A model discovery RPC rejection such as "rejected the session (code ...)"
  means the cookie is stale or the account needs attention in the browser.
- Re-copy the cookie, then restart.

### A model I saw in Gemini Web is missing

The catalog is account-aware. Rows marked as upgrade-only in the account's model
policy are intentionally hidden. This is expected for **Deeper analysis**
without Neon entitlement, and for other tier-gated picker rows.

Use an ID returned by `/v1beta/models`; do not assume an old ID still exists.

### `403` for Deeper analysis / Neon

The account can see the picker entry but Google refuses every request because
the tier does not include Neon. The gateway hides the model and answers a direct
request with `403`; it does not retry canned replies, does not leak failure text,
and does not blame conversation length. Use **Auto** or **Everyday help**.
Only Google can grant Neon entitlement.

### `400` for a thinking level

The requested level is not in that model's `thinkingLevels`. Read the model from
`/v1beta/models` and use one of the listed levels, or omit the level to use the
first allowed one. `null` means the policy was not readable; `[]` means the
account reports no selectable level for the model.

### The installer generated fewer picker entries than expected

That is intended. The installer creates variants only for the levels reported
by the live gateway. A no-level model gets a single plain entry. Re-run
`g2a install` after the gateway is healthy so the picker matches the current
account.

## Quota and usage

### Quota says `cached` or `stale: true`

The last refresh of `https://gemini.google.com/usage` failed or the page did not
include `getUsageInfo`. The gateway returns the last good snapshot and labels it
stale. If no snapshot exists, it shows clearly labelled gateway request counts
instead of inventing a percentage.

Check the session first, then try again later. Google changes this page without
notice.

### Quota is missing after switching networks

The page may be blocked or require a fresh sign-in after an IP change. Re-copy
the cookie, verify `/v1beta/models`, then reload `/usage`.

### Usage numbers differ from Google's usage page

Local usage counts gateway attempts and tokens; Google's page counts
account-wide Gemini Web usage. They measure different things. The quota flyout
shows Google's numbers; `/usage` shows local metadata.

## TLS, proxy, and network

### `x509: certificate signed by unknown authority`

A TLS-inspecting proxy is intercepting Google traffic. Trust the proxy CA in the
operating system, configure the proxy correctly for Go, or run without the proxy
while testing. Do not disable TLS verification in production.

### `google.com/sorry` or repeated blocks

Google is challenging the IP or session. Stop retrying, wait, change network if
appropriate, sign in again, and copy a fresh cookie. Aggressive retries make the
block last longer.

## Antigravity gateway

### Antigravity cannot reach the gateway

- Confirm `g2a serve` is running and `GET http://127.0.0.1:4981/health` returns
  200.
- Register the gateway to start at sign-in with `g2a autostart enable`; inspect
  it with `g2a autostart status`.
- If you changed the port, reinstall so `gateway.url` matches.
- Confirm the config points at the loopback URL and `wireProtocol: "genai"`.

### `install` refuses to write

Antigravity or the CLI is still running. Quit both, or pass `--force` only when
you understand the risk. `--dry-run` prints the merged config without writing.

### The usage flyout does not appear

On Windows the installer adds `--remote-debugging-port=0` to the Antigravity
shortcuts. Start Antigravity from the shortcut, not from an old pinned process.
The gateway reads the port from
`%APPDATA%\Antigravity\DevToolsActivePort`. `AGY_ANTIGRAVITY_DEBUG_PORT`
overrides detection; `AGY_UI_MENU_DEBUG=1` logs attach/detach events;
`AGY_UI_MENU=0` disables injection.

If you start Antigravity another way, add `--remote-debugging-port=0` yourself.
The injector uses loopback-only CDP and does not patch the App binary,
`app.asar`, or the language server.

### Uninstall does not restore the native picker

Quit Antigravity and the CLI, run `g2a uninstall`, then restart the App. Use
`--keep-usage-menu` only if you intentionally want to keep the shortcut change.
Plugin state and sidecar files are preserved unless removed separately.

## Logs and diagnostics

- Gateway logs go to the terminal running `g2a serve` (or your service
  manager). Debug request logging is opt-in; request bodies are not logged by
  default.
- Usage metadata: `~/.gemini/g2a/usage.jsonl`, or `AGY_USAGE_PATH`.
- The model catalog is re-read at startup, after cookie rotation, and after a
  successful session refresh. A restart is the simplest way to force a clean
  read after changing cookies.
- `AGY_UI_MENU_DEBUG=1` enables UI attach diagnostics.

When reporting a bug, include the release/commit, OS, endpoint, model ID, HTTP
status, and a redacted error. Do not include cookies, prompts, replies, or
account identifiers.
