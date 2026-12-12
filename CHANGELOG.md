# Changelog

All notable changes to this project are documented here.

The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and releases use [Semantic Versioning](https://semver.org/).

## [Unreleased]

### Added

- Account-aware model catalog: models whose Gemini Web policy marks them as an
  upgrade-only row (for example **Deeper analysis** without Neon) are hidden
  from `/v1beta/models`, the OpenAI/Claude lists, and the Antigravity picker.
- Account-aware thinking levels: `GET /v1beta/models` publishes
  `thinkingLevels`, and the installer creates Low/Medium/High variants only for
  the levels the signed-in account reports. A model with no levels gets one
  plain picker entry.
- Direct requests for a hidden model still return HTTP `403` with a clear
  entitlement message instead of silently choosing another model.
- Explicit requests for an unavailable thinking level return HTTP `400` listing
  the allowed levels; an omitted level uses the first allowed level.
- Vietnamese documentation (`README.vi.md`).
- Windows CI alongside Ubuntu for build, vet, and tests.
- `SECURITY.md`, issue forms, pull-request template, and a troubleshooting
  guide.

### Changed

- The installer prefers **Auto** when choosing a default model and clamps the
  default effort to the levels Auto actually offers.
- README now documents that a listed model is not a guarantee of entitlement
  and that locked rows are omitted from the catalog.

### Fixed

- Model discovery no longer treats an account policy upgrade row as selectable.
- Thinking-level filtering preserves the difference between “the account
  reports no levels” and “the policy did not report levels”, so an older RPC
  cannot accidentally remove every effort variant.

## Previous releases

See [GitHub Releases](https://github.com/ntthanh2603/gemini-web-to-api/releases)
for notes on tagged versions (`v1.3.13` and earlier).
