# Changelog

## 1.10.0 — 2026-12-09

Events can be counted and targeted by their properties, your own devices no longer get one push per reminded user, and limits per address can be raised for a class on one Wi-Fi. Upgrading migrates both databases by itself. **Go SDK users**: update the SDK together with the server, because user properties now keep numbers and booleans.

### Events by property
- **Breakdowns.** `GET /v1/analytics/events/{name}?by=lang` counts an event per value of one of its properties: hits, visitors, amount, and each day. `where=collection:b_colours` (repeatable) looks inside a value, and `GET /v1/analytics/events/{name}/props` lists the properties an event was sent with. In the panel, an event in the statistics opens into its properties and values, by value or by day.
- **Filters by property and by name prefix** in segment conditions (`did`, `didNot`), automation triggers and `unless` (`unlessMatch`, `unlessProps`), and funnel steps: `{ "type": "did", "event": "practice", "props": { "lang": "fa" }, "min": 3, "days": 7 }`. Values compare as text, so `"2"` matches `2`. The panel edits them in each of the three.
- **CSV**: `what=event&event=practice&by=lang`, or per day without `by`.
- **SDKs**: `EventBreakdown`/`EventProps` (Go), `eventBreakdown`/`eventProps` (Node, PHP), `event_breakdown`/`event_props` (Python), with `where` in their CSV exports.
- **User properties keep their type**: numbers and booleans come back as numbers and booleans (`{"installed": true}`, not `"true"`), from `identify()` and `GET`/`PUT /v1/users/{user}/properties`. `gt` and `lt` in segments compare numbers only, never `true`/`false` or text that is not a number. Properties stored before stay text until they are set again. **Go SDK**: `Properties` and `SetProperties` now return `map[string]any`; earlier versions of it cannot read a property that is a number or a boolean, so update it with the server.
- An automation's `unless` no longer counts the event that started it, which matters when both are the same event with different properties.
- Updating a segment's rules or a funnel's steps replaces them as a whole; before, properties of an old condition could stay in a new one at the same place.

### Limits for a class on one Wi-Fi
- **Settable limits per address**: `NC_STREAMS_PER_IP` (20), `NC_REGISTRATIONS_PER_MINUTE` (20) and `NC_CLIENT_REQUESTS_PER_MINUTE` (240), also as flags. The docs say what happens at them: a refused stream is `503` and the client polls instead.
- The browser SDK tries a push registration refused with `429` again after `Retry-After`, up to three times, so a class turning push on together gets through.

### Tags
- **`target.tagsMatch`**: `any` (the default, as before) reaches a client with one of `target.tags`, `all` only one with every one of them. The panel has it under the tags of a notification, and the targeting docs now say how tags match.

### Your own devices
- **What your own devices get**, per app in `delivery.ownerDevices` (Settings → Push → Your devices): `everyone`, only pushes that are not for particular users or a segment; `all`, every push as before; or `tests`. **New apps start with `everyone`**, so an automation that reminds each user no longer sends you one push per user; apps made before keep `all`. One browser, chat or address can choose for itself with `receives`, when it is added or with `PATCH /v1/apps/{id}/push/subscriptions/{sub}`. Tests reach all of them, and webhooks keep their own `targeted` choice.

### Languages
- **Widget labels in French, Spanish, Russian, Ukrainian and Chinese** (simplified), in the browser SDK and the Flutter package, besides English, Persian, Sorani, Kurmanji, Arabic, Swedish, German and Turkish.

### Deleting a user's statistics
- `DELETE /v1/users/{user}/analytics` now also takes the user's page views, visits, bounces, events, amounts and conversions out of the daily totals, so reports look as if they never came. The daily estimate of unique visitors, conversions per A/B content and days older than `NC_ANALYTICS_DAYS` stay; the docs say so.

## 1.9.0 — 2026-12-07

Each app gets its own mail server and sender. Upgrading migrates the database by itself, and a mail server that was set for the whole server keeps working as the default.

### Email
- **A mail server per app.** Each app has its own SMTP account, sender address and sender name, under the app's settings → Email (SMTP), so the emails of every app come from its own domain. The page also sends a test the way the app's emails go out.
- The mail server that was set for the whole server is now the **default**: apps without one of their own keep sending through it, so nothing changes after upgrading. It moved to Settings → Default mail server.
- API: `PUT` and `DELETE /v1/apps/{id}/push/smtp`, `POST /v1/apps/{id}/push/smtp/test`, `smtp` on an app (never the password), and `email` in `GET /v1/apps/{id}/push` with whose mail server the app uses. Setting and removing one are in the activity log.

## 1.8.0 — 2026-12-07

A team with roles and two-step sign-in, an activity log, funnels and retention, automatic backups, clients for Node.js, Python and React, and the panel in Kurdish. Upgrading migrates the database by itself; nothing changes for existing API calls.

### Team, two-step sign-in and an activity log
- **Panel users with roles.** Next to the owner you can add people who sign in with a user name of their own: **admins** do everything, **editors** send and manage notifications, segments and automations, **viewers** only look. Settings → Team.
- **Two-step sign-in** for any account, with an authenticator app (a QR code to scan) and eight one-time recovery codes. Admins can reset a member's; `notifycenter 2fa-off` on the server is the way back in for an owner who lost the phone.
- **Activity log**: who signed in and who changed what, with the app, a few words such as the notification's title, the time and the address. Settings → Activity. Kept for `NC_AUDIT_DAYS` (365).
- The sign-in page has a user name field (empty for the owner). Nothing changes for a server with only its owner.
- API: `username` and `code` on `POST /v1/auth/login`, `user` in the session, `/v1/auth/2fa/*`, `/v1/members`, `/v1/audit`.

### Funnels, retention and CSV export
- **Funnels**: two to six steps (a page viewed, an event done), how many visitors take each in order, and how many drop out where. Saved per app; the numbers follow the steps as you edit them.
- **Retention**: weekly cohorts of known users. Of those who came first in a week, how many came back in each week after.
- **CSV export** of the daily numbers, every list of the report (pages, sources, countries, events and so on) and the notifications with what they reached.
- Panel: the Statistics tab has Overview, Funnels and Retention, and a download button. API: `/v1/funnels`, `GET /v1/analytics/retention`, `GET /v1/export`.

### Backups
- **Automatic backups.** The server copies both databases into one file while it keeps working, on a schedule from every hour to every week, and keeps the newest ones (7 unless you choose otherwise). Settings → Backups also makes one right away and lists them to download or delete.
- **A copy in S3-compatible storage** (Amazon S3, Cloudflare R2, Backblaze B2, MinIO…): tried with a test file when you save it, then every backup goes there too.
- **`notifycenter backup`** writes one from a shell and **`notifycenter restore <file>`** puts one back: it keeps the databases that were there under another name, changes nothing when the file is damaged, and refuses while a server has the data open.
- Only the owner and admins reach backups; making, deleting and downloading one are in the activity log. API: `/v1/backup`, `/v1/backup/run`, `/v1/backup/files/{name}`. `NC_BACKUP_DIR` moves the folder.

### SDKs
- **Node.js** ([sdk/node](sdk/node)): a client for the management API in one file without dependencies, with TypeScript types. Runs on Node.js 18+, Deno, Bun and Cloudflare Workers.
- **Python** ([sdk/python](sdk/python)): the same in one file on the standard library, for Python 3.9+.
- **React** ([sdk/react](sdk/react)): `NotifyCenterProvider`, `useNotifications`, `usePush`, `useNotifyCenter` and `NotificationBell` around the browser widget, for React 18+.
- **Go and PHP 1.8.0**: users' properties and email addresses, A/B tests (`variants`, picking a winner), `urgent`, segments, automations, funnels, retention, CSV export, removing a user's statistics, and a way to call anything else in the API (`Do` in Go, `call()` in PHP).
- All four server clients time out, retry what is safe to retry, and refuse redirects instead of sending the key along.

### Kurdish
- The admin panel is in **Kurdish (Sorani)** too: every page, right to left, with the panel's own font. A browser set to Kurdish starts in it; otherwise choose it on the sign-in page or under Settings → Language and theme.
- Numbers use Arabic-Indic digits, and dates the month names of the Kurdistan Region (کانوونی دووەم … کانوونی یەکەم) with the Gregorian calendar. Browsers have no formatting data for Sorani, so the panel does this itself; country names in the statistics stay in English for the same reason.
- The dashboard's read and click percentages use the language's digits in Persian as well.

### Fixes
- `DELETE /v1/users/{user}/analytics` also removes the events that came in during the last second and were not written yet; before, they were written afterwards.

## 1.7.0 — 2026-12-07

A/B tests, quiet hours and a daily cap, personalization, automations with follow-ups, and email as a new channel. Upgrading migrates the database by itself; nothing changes for existing API calls.

### A/B tests
- A notification can have up to three **variants** (B, C, D) next to its own content (A): another title, text, link or image. Users are split evenly and each always gets the same version, in the inbox and in pushes.
- The notification's page shows how each version did: users who saw it, click rate and conversions, and which one leads once every version was seen by 30 users. **Use for everyone** ends the test with one version.
- In the editor, variants are under **More settings → A/B test**, and the preview switches between A, B, C and D.
- API: `variants` on a notification, `GET /v1/notifications/{id}/variants`, `POST /v1/notifications/{id}/variants/{variant}/pick`, and `?variant=` on the preview.

### Quiet hours and a daily cap
- **Quiet hours** per app, in its time zone: pushes that fall due at night wait and go out in the morning.
- **A daily cap** per user: at most N pushed notifications, and at most N automatic notifications, in 24 hours.
- A notification marked **urgent** ignores both. The inbox is never affected.
- Panel: Settings → Push → Limits, and an Urgent switch next to "Send push" in the editor. API: `delivery` on the app and `urgent` on a notification.

### Personalization
- **User properties**: tell the server a user's name, plan or anything else, from your backend (`PUT /v1/users/{user}/properties`) or from the site or app (`nc.identify({...})`, `client.identify({...})` in Flutter).
- **Placeholders**: `{{name|there}}` in a notification's title, text, link or buttons is filled per user, in the inbox and in pushes.
- **Segments by property**: a new condition, such as "plan is pro" or "age is more than 30". The user lookup under Settings → Push shows a user's properties.

### Automations with follow-ups
- An automation can send a **series**: up to five follow-ups, each some time after the notification before it, to the users who got that one. The "unless" event stops the rest, so a welcome series ends when the user buys.
- Panel: the automation editor is now as complete as the notification editor. The first notification and every follow-up have their own languages, buttons and image, display type and settings, push and urgency, lifetime and a live preview. API: `steps` on an automation.

### Email
- A new channel: notifications sent as push can also go out as **email**, through your own mail server (SMTP). HTML with the title, text, image and buttons, and a plain-text copy; right-to-left for Persian, Kurdish and Arabic.
- Per app you choose who gets it: only users **no device or chat reaches** (the default), every user with an address, or nobody. Quiet hours and the daily cap apply.
- Addresses come from your backend (`PUT /v1/users/{user}/email`), never from the site or app. Every email has an **unsubscribe link** and the headers mail programs use for their own button; an address that unsubscribed is not added again by accident.
- Links count opens, and the delivery report has an Email row. Your own addresses can get every push of an app.
- Panel: Settings → Email (SMTP) with a test button, and an Email row under Settings → Push. Server: `NC_SMTP_HOST` and friends. API: `email` in the push settings, `delivery.email` on the app, `/v1/users/{user}/email`, `POST /v1/apps/{id}/push/email`.

### Panel
- **Segments and automations moved to the Dashboard**, next to the recent notifications, each with its first few entries and a button for a new one. They are tools for sending, not reports, so they no longer sit under Statistics. Old links still work.

### Fixed
- **Push could not be turned on in Chrome and Firefox**: these browsers send an `expirationTime` with a push subscription, and the server refused it with `unknown field "expirationTime"`. It is accepted now, in the panel ("Get pushes here") and for the users of your sites. Safari was not affected.

## 1.6.0 — 2026-12-06

A simpler admin panel. Nothing changes in the API, the database or the SDKs.

### A simpler admin panel
- **One app at a time.** The app is picked once, in the top bar on phones and in the sidebar on wide screens, and remembered. The dashboard, notifications, analytics, segments, automations and the notification form all show that app, so their own app pickers are gone. The Apps tab is gone too: the switcher lists the apps and has **New app**. Four tabs instead of five.
- **Settings in short pages.** The app's long page (11 cards) became four rows under **Settings**, each with its status: **Connect** (public key and install code), **Push**, **Display and statistics**, and **Advanced** (app name and allowed sites, server keys, signed users, danger zone). Server settings sit below them: language and theme, address and Web Push, Telegram bot, password, about.
- **Push channels as rows.** Browsers, Android and iOS, Telegram and webhooks each show whether they are on, and open in place. Your own devices, finding a user and the subscriber list follow.
- **A shorter notification form.** Title, text, link and audience come first. Display type, level, schedule, push, buttons, image, appearance, filters and data are under **More settings**, with a one-line summary; it opens by itself when one of them has an error. On phones, **Preview** opens in a sheet. Changing the app from the chip at the top keeps what you typed.
- Old links to `#/apps` and `#/apps/{id}` open the settings of that app.

## 1.5.1 — 2026-12-06

- Web Push subscriptions from `jmt17.google.com` are accepted without setting `NC_PUSH_ALLOWED_HOSTS`. Chrome Beta, Dev and Canary and other Chromium builds such as Brave and Vivaldi subscribe there instead of `fcm.googleapis.com`, and turning on notifications in them failed.

## 1.5.0 — 2026-12-06

Site statistics, conversions per notification, segments and automations. Databases from 1.4 are upgraded on start; statistics go in a new file, `analytics.db`, next to the main database.

### Site statistics
- NotifyCenter can now count visits like a small, private analytics service. Turn it on for an app on its page; the NotifyCenter script already on the site starts sending page views, including in single-page apps. Nothing else to install.
- The new **Analytics** page shows visitors, page views, visits, bounce rate, pages per visit and who is online now, compared with the period before; a daily chart; top and entry pages; sources, UTM campaigns and mediums; device types, browsers and systems; countries (from Cloudflare); events with their values; and signed-in users who were active, new or ever seen.
- No cookies. Signed-out visitors are counted by a hash that changes every day, with a secret that is then deleted. Signed-in users (with a valid `userHash` where required) are counted by their ID. Sites with consent can count anonymous devices with `trackAnonymous: true`. Do Not Track and Global Privacy Control are respected. Bots are ignored; addresses and user agents are never stored.
- `nc.event(name, props, value)` and `nc.pageview(url)` in the browser SDK; `POST /v1/collect` for anything else; `GET /v1/analytics` for reports; `DELETE /v1/users/{user}/analytics` to erase a user.
- **Conversions.** An event of a user who clicked a notification within the app's attribution window (24 hours by default) is credited to that notification. The notification page shows the events it brought in, their value and the share of clicks; the analytics page ranks notifications by conversions. Works for signed-in users and anonymous device IDs (only the notification's ID is kept). `POST /v1/track` takes events from your server; `GET /v1/notifications/{id}/conversions` reads them.
- SDKs: Flutter `trackScreen` and `trackEvent` (sent only when the app has statistics on); Go `Track` and `Conversions`; PHP `track` and `conversions`.
- Statistics live in their own database, `analytics.db`, and are written in batches every second, so page-view traffic never slows notifications. Raw hits are kept for `NC_ANALYTICS_DAYS` (90); daily totals for two years. A month of 30,000 page views a day (945,000 hits) is written at about 50,000 a second, and its report takes about 130 ms.

### Segments and automations
- **Segments** are saved groups of users described by what they did: active or inactive for some days, new, visited or did not visit a page, did or did not do an event (at least N times). Combine up to 10 conditions with "all" or "any". The panel's **Segments** tab (under Analytics) shows how many users match while you edit. They are worked out from the statistics each time, so they are always current.
- Send a notification to a segment: choose **Segment** as the audience in the editor, or set `target.segment` in the API. Its users are worked out at that moment (up to 200,000) and kept for that notification.
- **Automations** send a notification to one user after something they did or did not do: an event (`signup`), a page view (`/pricing`), or not coming back for N days. Each can wait first (minutes to 30 days), be cancelled by an event in the meantime ("unless they bought"), reach a user at most once every N days, and end some time after it is sent. Sends that fall due together go out as one notification, which has its stats, delivery report and conversions like any other and links back to its automation.
- Both work with known users only: signed-in users, and anonymous devices counted with consent.
- API: `/v1/segments` (with `/preview`) and `/v1/automations`, scope manage. The Go SDK has `Target.Segment` and `Notification.Automation`.

### SDKs
- The browser SDK, the Go SDK, the Flutter package and the PHP SDK are 1.5.0. The WordPress plugin stays at 1.2.0; it loads the browser SDK from the server, so its sites get statistics without an update.

## 1.4.0 — 2026-12-06

Display settings for toasts, banners and modals, and a dashboard and delivery reports that stay fast with any amount of data. Databases from 1.3 are upgraded on start.

### Display settings
- Toasts, banners and modals have display settings: position, size, how long they stay and a delay before they appear. Set them per notification in the editor's new **Appearance** card or with `appearance` in the API, and per app on its page under **Display settings**. A notification's settings win over the app's, and the app's over the page's own SDK options.
- Toasts can sit in any corner or centred at the top or bottom, banners at the top or bottom, and modals in the middle or as a top or bottom sheet, each in three sizes. A banner or modal with a duration closes by itself and is shown once, like a toast.
- The browser SDK, the Flutter package and the Go SDK (all 1.4.0) understand them; the preview in the editor shows the size and alignment. The PHP SDK and the WordPress plugin stay at 1.2.0.

### Faster dashboard and delivery reports
- The dashboard and the app list read counters that triggers keep up to date, instead of scanning every notification and every user's state. With 100,000 notifications the dashboard takes under a millisecond (it took 136 ms, and 480 ms with 500,000).
- Daily interaction counts stay after old notifications are deleted, so the chart no longer loses days to the cleanup.
- A delivery report reads a few counter rows however large the push was (it counted the whole log before). The counts per channel also stay after the per-device log is cleaned up.
- The database is upgraded on start; the counters are filled from the existing data.

## 1.3.1 — 2026-12-05

Security fixes from a review of the whole code base, and two bugs.

### Security
- **Client IPs behind a proxy can no longer be faked.** `NC_TRUST_PROXY` now names the proxies whose headers are believed: `true` for a proxy on the same machine or a private network (nginx, Caddy, cloudflared, Docker), `cloudflare` for Cloudflare's servers, or IPs and CIDRs. `X-Forwarded-For` is read from the right, and `X-Forwarded-Proto` only counts when it comes from such a proxy. Before, any client could send its own `X-Forwarded-For` or `CF-Connecting-IP` and slip past rate limits and the sign-in lockout. `NC_PROXY_HEADER` picks `X-Real-IP` or `CF-Connecting-IP` instead when needed.
- Rate limits and the sign-in lockout count IPv6 clients per /64, not per address.
- **New apps require signed user IDs.** Without them, anyone with the public key could read any user's inbox and register devices under their ID. Apps can still turn it off; the panel then shows a warning.
- A user keeps at most 10 devices of each kind; a new one replaces the oldest. Device registrations and Telegram links are limited to 20 a minute per address, and FCM tokens must look like FCM tokens.
- The database (with every app secret, Firebase key and the bot token) is created readable by its owner only, and an existing one is fixed at start. The systemd service runs with `UMask=0077`.
- The `--admin-token` flag is gone, because flags show in the process list. Use `NC_ADMIN_TOKEN`, or the new `NC_ADMIN_TOKEN_FILE` for Docker secrets.
- The public address for open links is learned only from a sign-in over public HTTPS, never from `localhost` or a private address.
- Links like `//other.site` and `/\other.site` are no longer accepted as relative links.
- Outgoing requests cannot reach link-local addresses such as the cloud metadata service.
- `llms.txt` built from the request's Host is not cached by shared caches. The SDK demo page has its own Content Security Policy and cannot be framed.

### Fixes
- Retention no longer deletes a personal notification whose end is still ahead.
- The Telegram bot remembers where it stopped reading. After a restart it no longer handles the last messages again (a used `/start` link answered "expired").
- `NC_PUBLIC_URL` with a trailing slash works.
- An app's page in the admin panel no longer scrolls sideways on phones.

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
