# Changelog

## 1.2.0 — 2026-12-05

### Delivery reports
- Every push is kept in a delivery log: which device, chat or webhook, its user, whether it was delivered, failed (with the error) or is waiting, and when it was opened.
- `GET /v1/notifications/{id}/deliveries` reports totals and per channel, and lists deliveries with filters. The admin panel shows it on each pushed notification.
- Opens are counted from the service worker and the Flutter client (`POST /v1/push/opened` with the signed delivery token), and from Telegram and webhook links that go through `/v1/push/open/…`. Stats have `pushOpened`, and an open counts as the user's click.
- The server's public address for those links comes from `NC_PUBLIC_URL`, the settings, or the first admin sign-in.

### Webhooks
- Apps can post notifications to Discord, Slack or a JSON endpoint signed with HMAC-SHA256. Each webhook can also take notifications without push and ones for specific users, in a chosen language. Webhooks share the push queue, retries and reports.

### Telegram limits
- Telegram messages go through their own queue within Telegram's limits: about 25 a second for the bot, one a second per private chat and one every three seconds per group or channel. A `429` pauses all Telegram sending for `retry_after` and does not use up the message's attempts. Bot replies and test messages share the same limits, and the other channels never wait for Telegram.

### One user
- `POST /v1/users/{user}/notifications` sends to one user's inbox and every device and chat they registered. `GET` and `DELETE /v1/users/{user}/devices` list and remove their devices.
- The admin panel finds a user's devices and opens the composer for them.

### Client libraries
- PHP: `sendToUser()`, `devices()`, `deleteDevices()`, `deliveries()`. Go: `SendToUser`, `Devices`, `DeleteDevices`, `Deliveries`. Flutter 1.2.0: `trackPushOpen()`. WordPress: `notifycenter_send_to_user()`, and deleted accounts lose their devices. The service worker reports opens.

## 1.1.0 — 2026-12-05

### Push notifications
- Notifications with `"push": true` are also sent as push notifications when they start, through Web Push, Firebase Cloud Messaging and Telegram, in each subscriber's language and with the same targeting.
- Web Push needs no setup: the server makes its VAPID key on first start and encrypts payloads end to end (RFC 8291). `/sdk/push-sw.js` is a ready service worker.
- FCM uses a Firebase service account per app, so apps can belong to different Firebase projects.
- A Telegram bot, connected in the settings, works over long polling and needs no public address. Users connect with one-time links; owners can connect their own chats, groups and channels to get every push of an app.
- A delivery queue with retries; subscriptions that are gone or keep failing are removed. Push counts per notification and a test button per app.

### Server
- `url` on notifications, opened when the notification is clicked.
- Signed users: apps can require `userHash = HMAC-SHA256(signing secret, user ID)` from clients, so a public key alone cannot read another user's inbox.
- Scoped API keys per app with `publish` and `manage` scopes, expiry, last use and revocation.
- `POST /v1/notifications/broadcast` publishes to several apps or all apps.
- `/docs`, `/openapi.json`, `/llms.txt` and `/llms-full.txt`.

### Admin panel
- Link field, push switch and multi-app sending in the composer; push stats and link on the detail page.
- API keys, signed users with code samples, and push setup (Firebase, Telegram chats, this browser, test) on each app's page.
- Telegram bot and Web Push contact in the settings.

### Client libraries
- Web: `userHash`, links, `subscribePush()`, `openTelegram()`, a push button in the inbox and TypeScript types (`/sdk/notifycenter.d.ts`).
- Flutter 1.1.0: `userHash`, links with `onOpen`, `registerPushToken()` for FCM and `telegramLink()`.
- PHP: `broadcastApps()` and `Client::userHash()`.
- New Go client in `sdk/go` and a WordPress plugin in `sdk/wordpress`.

### Deployment
- `.github/workflows/deploy.yml` installs or upgrades the server over SSH from the Actions tab, or on every release.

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
