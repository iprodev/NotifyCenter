# Changelog

## 1.0.0 — 2026-12-05

First stable release. The `/v1` HTTP API, the web SDK options and the Flutter and PHP client interfaces are now stable: later 1.x releases only add to them.

### Server
- Apps with a public key for clients and a secret key for publishing; keys can be rotated, and browsers can be limited to allowed websites.
- Inbox, toast, banner and modal notifications with levels, buttons, images, priority, custom data and drafts.
- Targeting by user IDs, platform, language, tags and app version range.
- Translations per language with automatic right-to-left detection; bodies in plain text or a safe Markdown subset.
- Scheduling with start and end times or a TTL; ended and archived notifications are removed after a retention period.
- Per-user seen, read, clicked and dismissed state, with stats and a 14-day activity chart.
- Live updates over Server-Sent Events, and ETag polling as a fallback.
- Idempotent publishing, rate limits, sign-in lockout, hashed keys and sessions, and a strict Content Security Policy for the panel.
- A mobile-first admin panel in English and Persian with a live preview, integration snippets and a test page for each app.
- A single binary with SQLite. Docker images for amd64, arm64 and armv7, and a one-line systemd installer.

### Client libraries
- Web: `/sdk/notifycenter.js`, with a bell, an inbox, popups and UI labels in eight languages.
- Flutter: `sdk/flutter`, with a client and widgets.
- PHP: `sdk/php`, a single-file publishing client.

### Since 0.1.0
- Added the Flutter and PHP client libraries.
- Fixed SSE parsing in the Flutter client for `Uint8List` streams.

## 0.1.0 — 2026-12-05

First preview release.
