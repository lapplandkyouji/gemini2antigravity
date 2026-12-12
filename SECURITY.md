# Security Policy

## Supported versions

Security fixes are applied to the latest release on `main`. Older tags are not
maintained. Always run the newest release from
[GitHub Releases](https://github.com/lapplandkyouji/gemini2antigravity/releases).

## Reporting a vulnerability

Please **do not open a public issue** for a security problem.

Use GitHub's private vulnerability reporting:

1. Open the repository's **Security** tab.
2. Choose **Advisories** → **Report a vulnerability**.
3. Include affected version/commit, operating system, reproduction steps, and
   the impact you observed.

If private reporting is unavailable, open a minimal issue asking the maintainer
for a private channel. Do not include secrets, cookies, prompts, or account
identifiers in that issue.

This is a volunteer, reverse-engineered project. Reports are handled on a best
effort basis; there is no bug bounty.

## Scope

In scope:

- Cookie, token, prompt, reply, or account identifier exposure in logs, usage
  files, error responses, or the repository.
- Authentication bypass of `AGY_BRIDGE_API_KEY`.
- Gateway exposed beyond loopback by default or through a documented setup.
- Path traversal, command injection, or unsafe file handling in the installer,
  usage viewer, or local API.
- UI injection or CDP handling that could modify files or run code outside the
  documented local feature.

Out of scope:

- Google blocking, rate-limiting, or signing out an account.
- A model or reasoning level being unavailable because the Google account lacks
  the entitlement (for example Neon/Deeper analysis on a non-Neon account).
- Upstream Gemini Web changes that break discovery or generation.
- Running the gateway on an untrusted network without the optional API key.
- Reports that require a compromised local machine or a modified binary.

## Security expectations for users

- Keep `.env`, `.cookies/`, `.debug/`, and backup files private.
- Keep the default loopback binding. If you expose the server, set
  `AGY_BRIDGE_API_KEY` and put it behind TLS.
- Never paste a full cookie header into an issue, chat, or screenshot.
- Use one gateway process per Gemini Web session. Parallel processes can
  invalidate each other's rotated cookies.
- This project is not affiliated with Google and may not comply with Google's
  Terms of Service. Use it at your own risk.
