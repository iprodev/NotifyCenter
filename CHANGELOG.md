# Changelog

## 1.3.0 — 2026-12-05

Faster with large amounts of data, and retention for data that used to grow forever. Databases from 1.0–1.2 are not opened: start with an empty data directory.

### Faster with much more data
- A user's inbox no longer looks at every live notification of the app: notifications for everyone come from their own index and personal ones through the user. With 500,000 notifications and 100,000 users an inbox takes under a millisecond, the same as with a few hundred; before, it grew with every personal notification.
- The push queue, the webhook check and the schedule watcher use fitting indexes too, and the query planner's statistics are refreshed every hour (`PRAGMA optimize`).
- SQLite gets a larger page cache, memory-mapped reads and in-memory temporary tables.
- A load test in CI fails when a hot query gets slow.

### Retention
- `NC_PERSONAL_DAYS` (180): notifications for specific users are deleted this long after they start, even without an end, so inboxes and their stats do not grow forever.
- `NC_DELIVERY_DAYS` (30): the per-device delivery log is kept this long; reports then show the totals from the stats.
- Old data is deleted in small batches, so clients never wait on the cleanup.

### Database
- The schema is one clean definition instead of three migrations. Databases made by 1.0–1.2 are not opened; the server says so and asks for an empty data directory.

## 1.2.0 — 2026-12-05

Push notifications, delivery reports, webhooks and sending to one user on all of their devices. Version 1.1.0 was not released on its own; its changes are part of this release. The 1.0 API is unchanged: everything here is added to it. Upgrading migrates the database by itself.

### Push notifications
- Notifications with `"push": true` are also sent as push notifications when they start, through Web Push, Firebase Cloud Messaging and Telegram, in each subscriber's language and with the same targeting.
- Web Push needs no setup: the server makes its VAPID key on first start and encrypts payloads end to end (RFC 8291). `/sdk/push-sw.js` is a ready service worker.
- FCM uses a Firebase service account per app, so apps can belong to different Firebase projects.
- A Telegram bot, connected in the settings, works over long polling and needs no public address. Users connect with one-time links; owners can connect their own chats, groups and channels to get every push of an app.
- Telegram messages go through their own queue within Telegram's limits: about 25 a second for the bot, one a second per private chat and one every three seconds per group or channel. A `429` pauses all Telegram sending for `retry_after` without using up the message's attempts, and the other channels never wait for Telegram.
- Webhooks: apps can post notifications to Discord, Slack or a JSON endpoint signed with HMAC-SHA256, optionally also notifications without push and ones for specific users, in a chosen language.
- A delivery queue with retries; subscriptions that are gone or keep failing are removed. A test button per app.

### Delivery reports
- Every push is kept in a delivery log: which device, chat or webhook, its user, whether it was delivered, failed (with the error) or is waiting, and when it was opened.
- `GET /v1/notifications/{id}/deliveries` reports totals and per channel, and lists deliveries with filters. The admin panel shows it on each pushed notification.
- Opens are counted from the service worker and the Flutter client (`POST /v1/push/opened` with a signed delivery token), and from Telegram and webhook links that go through `/v1/push/open/…`. Stats have `pushSent`, `pushFailed` and `pushOpened`, and an open counts as the user's click.
- The server's public address for those links comes from `NC_PUBLIC_URL`, the settings, or the first admin sign-in.

### One user, every device
- Devices are registered with the user's ID. `POST /v1/users/{user}/notifications` sends to one user's inbox and every device and chat they registered; `GET` and `DELETE /v1/users/{user}/devices` list and remove their devices.

### Server
- `url` on notifications, opened when the notification is clicked.
- Signed users: apps can require `userHash = HMAC-SHA256(signing secret, user ID)` from clients, so a public key alone cannot read another user's inbox.
- Scoped API keys per app with `publish` and `manage` scopes, expiry, last use and revocation.
- `POST /v1/notifications/broadcast` publishes to several apps or all apps.
- `/docs`, `/openapi.json`, `/llms.txt` and `/llms-full.txt`.

### Admin panel
- Link field, push switch and sending to several apps in the composer; push stats, link and the delivery report on the detail page.
- On each app's page: API keys, signed users with code samples, push setup (Firebase, Telegram chats, this browser, webhooks, test) and a user search that lists a user's devices and opens the composer for them.
- Public address, Telegram bot and Web Push contact in the settings.

### Client libraries
- Web: `userHash`, links, `subscribePush()`, `openTelegram()`, a push button in the inbox, open reports from the service worker and TypeScript types (`/sdk/notifycenter.d.ts`).
- Flutter 1.2.0: `userHash`, links with `onOpen`, `registerPushToken()` for FCM, `trackPushOpen()` and `telegramLink()`.
- PHP: `sendToUser()`, `devices()`, `deleteDevices()`, `deliveries()`, `broadcastApps()` and `Client::userHash()`.
- New: a Go client in `sdk/go`, and a WordPress plugin in `sdk/wordpress` that signs user IDs, serves the service worker, can announce new posts and removes the devices of deleted accounts.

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
