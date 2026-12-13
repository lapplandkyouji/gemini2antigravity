# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and releases use [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Account-aware model catalog: models whose Gemini Web policy marks them as an
  upgrade-only row (for example **Deeper analysis** without Neon) are hidden
  from `/v1beta/models`, the OpenAI/Claude lists, and the Antigravity picker.
  Deeper visibility follows the account's own model policy; the Usage page's
  Neon tier flags are not used because some Pro accounts can use Deeper while
  those flags stay false.
- Account-aware thinking levels: `GET /v1beta/models` publishes
  `thinkingLevels`, and the installer creates Low/Medium/High variants only for
  the levels the signed-in account reports. A model with no levels gets one
  plain picker entry.
- Direct requests for a hidden model still return HTTP `403` with a clear
  entitlement message instead of silently choosing another model.
- Explicit requests for an unavailable thinking level return HTTP `400` listing
  the allowed levels; an omitted level uses the first allowed level.
- Opt-in sign-in autostart: `g2a autostart enable|disable|status` registers the
  current binary to run `g2a serve` (Windows Startup shortcut, macOS LaunchAgent,
  Linux XDG entry). `install --autostart` enables it in the same step, and
  `uninstall` removes it unless `--keep-autostart` is passed.
- Vietnamese documentation (`README.vi.md`).
- Windows CI alongside Ubuntu for build, vet, and tests.
- `SECURITY.md`, issue forms, pull-request template, and a troubleshooting
  guide.

### Changed

- Full rebrand to **Gemini2Antigravity**: the Go module path, CLI (`g2a`),
  plugin/data paths (`~/.gemini/g2a`), docs, and Docker examples use the new
  name. The project is maintained by
  [@lapplandkyouji](https://github.com/lapplandkyouji) and is based on
  [gemini-web-to-api](https://github.com/ntthanh2603/gemini-web-to-api) by
  [@ntthanh2603](https://github.com/ntthanh2603); the MIT license keeps both
  copyright notices.
- The installer prefers **Auto** when choosing a default model and clamps the
  default effort to the levels Auto actually offers.
- README now documents that a listed model is not a guarantee of entitlement
  and that locked rows are omitted from the catalog.

### Fixed

- Model discovery no longer treats an account policy upgrade row as selectable.
- Pre-flight validation in the OpenAI, Claude, and Gemini controllers now maps
  `ModelUnavailableError` to HTTP `403 permission_error` instead of `400` or
  `404`, including model-detail endpoints and streaming requests.
- Thinking-level filtering preserves the difference between “the account
  reports no levels” and “the policy did not report levels”, so an older RPC
  cannot accidentally remove every effort variant.
- The catalog endpoint and the first generation wait for the initial Gemini
  session load instead of returning an empty list or `client not initialized`
  while startup is still running.
- A file that Antigravity sends again is reused from a short-lived per-account
  upload cache instead of costing a new resumable upload on every turn.
- Deeper analysis is no longer hidden when the Usage page omits the Neon tier
  flags; a Pro account that can really use it now keeps the row and its
  Low/Medium/High levels.

## Previous releases

See [GitHub Releases](https://github.com/lapplandkyouji/gemini2antigravity/releases)
for notes on tagged versions (`v1.3.13` and earlier).
