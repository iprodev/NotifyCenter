# NotifyCenter API

All endpoints are under `/v1` and use JSON. Times are RFC 3339 strings in UTC, such as `2026-01-31T09:00:00Z`.

A running server also serves this reference at `/docs`, an OpenAPI 3.1 description at `/openapi.json`, and plain-text guides for AI assistants at `/llms.txt` and `/llms-full.txt`.

- [Authentication](#authentication): keys, scoped API keys, signed users
- [Errors](#errors)
- [Client API](#client-api): inbox, events, read-all, live stream
- [Push for clients](#push-for-clients): Web Push, FCM, Telegram, opens
- [Notifications](#notifications): create, send to several apps, list, get, update, archive, delete, preview, delivery report
- [One user](#one-user): send to all of a user's devices, list and remove them
- [Site statistics](#site-statistics): page views, visitors, sources, devices, events, conversions, [funnels](#funnels), [retention](#retention), [CSV export](#csv-export), [segments](#segments) and [automations](#automations)
- [Apps](#apps): settings, API keys
- [Push administration](#push-administration)
- [Overview](#overview)
- [Admin session](#admin-session): sign-in, two-step sign-in, panel users with roles, activity log

## Authentication

| Caller | Credential | Scope |
|---|---|---|
| Websites, mobile apps | Public key in `X-App-Key: pk_…` or `?key=pk_…` | Client API and push subscriptions for that app |
| Your backend | `Authorization: Bearer sk_…`, the app's secret key | Notifications of that app |
| Your services | `Authorization: Bearer sk_…`, a scoped API key | `publish` (create, preview) and/or `manage` (list, get, update, archive, delete) for that app |
| Scripts | `Authorization: Bearer <NC_ADMIN_TOKEN>` | Everything |
| Admin panel | `nc_session` cookie + `X-Requested-With: NotifyCenter` on changes | By the role of who signed in: see [Admin session and panel users](#admin-session) |

The client API sends CORS headers. If an app has **allowed origins**, browsers on other origins get `403 origin_not_allowed`. Requests without an `Origin` header, which is how native apps call it, are not affected.

### Scoped API keys

Besides its secret key, an app can have any number of API keys, each with a name, the `publish` and/or `manage` scope and an optional expiry. They are made, listed and revoked in the admin panel or with the [key endpoints](#api-keys). The last use of each key is recorded. A key that lacks the scope gets `403 forbidden`; an expired or revoked key gets `401 unauthorized`.

### Signed users

The public key is public: without signatures, anyone who has it could read any user's inbox, mark their notifications as read, or register a device under their ID and receive their push messages. So apps require signed user IDs (`requireSignedUsers: true`), which is the default for new apps. Clients send, next to the user ID,

```
userHash = hex( HMAC-SHA256( key = app signing secret, message = user ID ) )
```

as the `userHash` query parameter, the `X-User-Hash` header or a `userHash` field in the body. Compute it on your server, never in the browser or app; the signing secret is in the panel under Settings → Advanced and can be rotated. A missing or wrong hash gets `401 invalid_user_hash`.

User IDs that start with `anon-` (the browser SDK's anonymous device IDs) need no hash, but then only receive notifications for everyone, never ones aimed at specific users.

Rate limits are per IP (per /64 for IPv6): 240 requests a minute for the client API (bursts up to 120), 600 a minute for the management API, and 20 device registrations or Telegram links a minute (bursts up to 10). Over the limit, the response is `429` with a `Retry-After` header. Behind a reverse proxy, set `NC_TRUST_PROXY` so the limits apply to the client's address.

Everyone behind one address shares these limits, and the 20 [live streams](#get-v1streamkeypk_user42userhash) per address: a class or an office on one Wi-Fi, or a mobile network that puts many phones behind one address. Raise them on the server with `NC_STREAMS_PER_IP`, `NC_REGISTRATIONS_PER_MINUTE` and `NC_CLIENT_REQUESTS_PER_MINUTE` (bursts are half a minute's worth, and never smaller than the defaults). For a class of 30 on one network, `NC_STREAMS_PER_IP=60` and `NC_REGISTRATIONS_PER_MINUTE=60` leave room for each student's phone and laptop. Nothing breaks at the limits: the browser SDK polls when its stream is refused and tries a refused push registration again after `Retry-After`.

## Errors

```json
{ "error": { "code": "invalid_input", "message": "Some fields are invalid.",
  "fields": [{ "field": "title", "message": "is required" }] } }
```

| Status | Codes |
|---|---|
| 400 | `bad_json` (with unknown field names), `invalid_query`, `invalid_event`, `invalid_user`, `invalid_subscription`, `invalid_token`, `invalid_type`, `invalid_idempotency_key`, `invalid_delivery` |
| 401 | `missing_key`, `invalid_key`, `unauthorized`, `wrong_password`, `invalid_user_hash` |
| 403 | `forbidden`, `origin_not_allowed`, `csrf` |
| 404 | `not_found` |
| 409 | `conflict`, `password_managed`, `managed`, `telegram_not_configured` |
| 422 | `invalid_input` with `fields` |
| 429 | `rate_limited`, `locked` |
| 503 | `telegram_not_configured` (client API) |

---

## Client API

### `GET /v1/inbox`

Live notifications for one user on one device.

| Query | |
|---|---|
| `user` | **Required.** Your user ID, or an anonymous device ID. No commas, at most 128 characters |
| `platform` | e.g. `web`, `android`, `ios` |
| `locale` | e.g. `fa`, `fa-IR`, `ckb`, `sv`. Picks the translation, falls back to the base language, then the default |
| `version` | Your app version, for version targeting |
| `tags` | Comma separated, for tag targeting |
| `dismissed` | `1` to include dismissed notifications |
| `userHash` | Needed when the app requires [signed users](#signed-users) |

```json
{
  "items": [{
    "id": "01M93BH7QNQGPYW83KVDDYDCR2",
    "display": "banner",
    "level": "warning",
    "title": "تعمیرات امشب",
    "html": "<p>از ساعت ۲۲ سرویس <strong>قطع</strong> است.</p>",
    "text": "از ساعت ۲۲ سرویس قطع است.",
    "locale": "fa",
    "dir": "rtl",
    "imageUrl": "",
    "url": "https://example.com/status",
    "actions": [{ "id": "action-1", "label": "Details", "url": "https://example.com/status" }],
    "data": {},
    "priority": 0,
    "dismissible": true,
    "inbox": false,
    "appearance": { "position": "bottom-start", "size": "small", "duration": 10 },
    "createdAt": "2026-12-05T15:00:34.164Z",
    "endsAt": null,
    "state": { "seen": false, "read": false, "clicked": false, "dismissed": false }
  }],
  "unread": 1,
  "pollAfter": 60
}
```

Items come sorted by priority, highest first, then newest first. `unread` counts items with `inbox: true` that the user has not read or dismissed. `html` is built on the server from escaped text and is safe to insert. It uses only `p`, `br`, `strong`, `em`, `del`, `code`, `a`, `ul`, `ol` and `li`.

The response has a weak `ETag`. Send it back in `If-None-Match` to get `304 Not Modified` when nothing changed.

How clients should show each display type:

| `display` | Show when | Notes |
|---|---|---|
| `inbox` | always, in the list | Mark `read` when opened; when `url` is set, record a `click` and open it |
| `toast` | `state.seen` is false | Mark `seen` when shown; listed in the inbox if `inbox` is true |
| `banner` | `state.dismissed` is false | Close button only when `dismissible` |
| `modal` | not dismissed, and not clicked when dismissible | Non-dismissible modals stay until they end |

`appearance`, when present, says how to show a toast, banner or modal: the notification's own [display settings](#display-settings) over the app's defaults. Fields that are missing are left to the client.

### `POST /v1/inbox/events`

```json
{ "user": "42", "userHash": "…", "events": [{ "id": "01M93…", "type": "read" }] }
```

`type` is `seen`, `read`, `click`, `dismiss` or `unread`. Reading, clicking and dismissing also count as seen, and clicking counts as read. Each timestamp keeps its first value. For a single event, send `{ "user", "id", "type" }`. You can send up to 100 events per request. The response is `{ "applied": n }`.

This endpoint accepts any `Content-Type`. Browsers can send `text/plain` and skip the CORS preflight.

### `POST /v1/inbox/read-all`

The body has the same context as the inbox query: `{ "user": "42", "platform": "web", "locale": "fa", "version": "", "tags": [] }`. It marks every visible inbox notification as read. The response is `{ "updated": n }`.

### `GET /v1/stream?key=pk_…&user=42&userHash=…`

A Server-Sent Events stream. It never contains notification content.

| Event | Meaning |
|---|---|
| `ready` | Connected; `data: {"pollAfter": 60}` |
| `changed` | A notification of the app was published, changed, started or ended. Fetch the inbox again |
| `state` | This user's state changed on another device. Fetch the inbox again |

A comment line is sent every 25 seconds to keep proxies from closing the connection. A server allows 20 streams per IP (`NC_STREAMS_PER_IP`) and 5,000 in all (`NC_MAX_STREAMS`); beyond that the answer is `503 stream_unavailable` with `Retry-After: 30`. A client then polls every `pollAfter` seconds, as without a stream, and tries the stream again later; the browser SDK does this by itself (after 30 seconds), so a refused stream only makes updates slower, up to `NC_POLL_INTERVAL`.

---

## Push for clients

Notifications created with `"push": true` are also sent as push notifications when they start, once, to every subscription of the app whose user and device match the target. These channels exist:

| Channel | For | Needs |
|---|---|---|
| Web Push | Browsers, including installed web apps on iOS 16.4+ | Nothing: the server makes its VAPID key on first start. Your site serves a small service worker |
| FCM | Android and iOS apps | The service account JSON of the app's Firebase project, set in the panel under Settings → Push |
| Telegram | Anyone with Telegram | A bot token in the settings. The bot uses long polling, so the server needs no public address |
| Webhooks | Discord, Slack, your own services | A webhook URL, added in the panel under Settings → Push. See [Webhooks](#webhooks) |
| Email | Users without a device or chat, or everyone | A mail server (SMTP) in the settings, and the users' addresses from your server. See [Email](#email) |

Every device is registered with the user ID it belongs to, so one user can have many browsers, phones and chats, and a notification aimed at that user reaches all of them. Subscriptions of the app's owner (your own browser, a Telegram chat, group or channel, an address) get what the app's [`delivery.ownerDevices`](#your-own-devices) says. Telegram messages go through their own queue that keeps within Telegram's limits: about 25 messages a second in total, one a second per private chat and one every three seconds per group or channel. When Telegram still answers `429`, all Telegram sending pauses for its `retry_after` and the messages wait without using up attempts, so a push to 10,000 chats takes about seven minutes and shows as `pending` in the delivery report meanwhile. The other channels do not wait for it. Temporary failures are retried with backoff, up to six attempts over about 15 minutes. Subscriptions that the push service reports as gone are deleted, and so are ones it rejects five times.

These endpoints use the public key, like the client API, and accept `userHash`.

### `GET /v1/push/config`

```json
{ "webPush": { "enabled": true, "publicKey": "BMwU0l…" },
  "fcm": { "enabled": true },
  "telegram": { "enabled": true, "bot": "shop_alerts_bot" } }
```

`webPush.publicKey` is the `applicationServerKey` for `PushManager.subscribe()`. `fcm.enabled` tells whether this app has Firebase credentials.

### `POST /v1/push/subscriptions`

Registers a browser or an app install. Sending the same endpoint or token again updates it, for example after the user signs in.

```json
{ "user": "42", "userHash": "…", "type": "webpush",
  "subscription": { "endpoint": "https://fcm.googleapis.com/fcm/send/…", "keys": { "p256dh": "…", "auth": "…" } },
  "platform": "web", "locale": "fa", "version": "", "tags": [] }
```

For FCM, send `"type": "fcm"` and `"token": "<registration token>"` instead of `subscription`; `platform` defaults to `android`. Tokens are 16–4096 letters, digits, `-`, `_`, `:` and `.`. Web Push endpoints must belong to a known push service (Google's `fcm.googleapis.com` and `jmt17.google.com`, Mozilla, Apple, Microsoft, or hosts in `NC_PUSH_ALLOWED_HOSTS`). A user keeps at most 10 devices of each type: registering an eleventh removes the one refreshed longest ago. Returns `201 { "id", "type", "fcmConfigured" }`.

### `POST /v1/push/unsubscribe`

`{ "type": "webpush", "endpoint": "…" }` or `{ "type": "fcm", "token": "…" }`. Returns `{ "removed": true }`.

### `POST /v1/push/telegram/link`

`{ "user": "42", "userHash": "…", "locale": "fa" }` returns `201 { "url": "https://t.me/<bot>?start=<code>", "bot", "expiresAt" }`. The link works once, for 15 minutes. When the user opens it and taps **Start**, the chat is connected to that user. In the chat, `/stop` disconnects it, `/list` shows the connected apps and `/id` shows the chat ID. Without a bot the answer is `503 telegram_not_configured`.

### `POST /v1/push/opened`

`{ "delivery": "<token>" }` counts the open of a push message in its [delivery report](#get-v1notificationsiddeliveries) and records a click for the user. The token comes with each push: `delivery` in Web Push payloads, `nc_delivery` in FCM data. It is signed, so this endpoint needs no key and sends CORS headers for any origin. `/sdk/push-sw.js` and the Flutter client's `trackPushOpen()` call it. Returns `204`.

### `GET /v1/push/open/{token}`

An open link: it counts the open and forwards (`302`) to the notification's link, or with `?a=N` to the link of button `N`. Telegram buttons and webhook links use it when the server knows its public address (`NC_PUBLIC_URL`, the setting in the panel, or learned from the first admin sign-in); Telegram only when that address is HTTPS. Without one, they link straight to the target and opens are not counted.

### Email

A notification sent as push can also go out as email: an HTML message with the title, text, image and buttons in the level's colour, plus a plain-text copy. Three things make it work:

1. **A mail server, per app.** Each app has its own SMTP account and sender: in the panel under the app's settings → Email (SMTP), or with `PUT /v1/apps/{id}/push/smtp`. An app without one sends through the server's default mail server, set under Settings → Default mail server, with `PATCH /v1/push/settings`, or with `NC_SMTP_HOST` and friends; without either it sends no email. The connection is tried before it is saved.
2. **Addresses, from your server.** `PUT /v1/users/{user}/email` with `{ "email": "sara@example.com", "locale": "fa" }` (scope publish). A user has one address; a new one replaces it. Sites and apps cannot set addresses, so nobody can make the server write to an address that is not theirs. Lists and answers show addresses with most of it hidden (`s…a@example.com`).
3. **Who gets email**, per app, in `delivery.email` (Settings → Push → Email): `fallback` (the default) sends it to users whose address is known and who have no browser, app install or chat that gets the notification; `always` to every user with an address; `off` to nobody. `delivery` is set as a whole, so send it together with the quiet hours and the cap.

Links in an email go through [the open link](#get-v1pushopentoken), so opens are counted like for the other channels, and [quiet hours and the daily cap](#quiet-hours-and-the-daily-cap) apply. The sender is the address of the mail server the app uses, with the app's name unless those settings give another name.

Every email to a user has an unsubscribe link and the `List-Unsubscribe` headers that mail programs use for their own button (RFC 8058). The link needs the server's public address, so without one users get no email. An address that unsubscribed is removed and remembered (as a hash, not the address): setting it again answers `{ "subscribed": false, "reason": "unsubscribed" }` and changes nothing, until you send `"resubscribe": true` because the user asked for email again.

A recipient the mail server refuses counts against that address, which is removed after five refusals in a row; a wrong password, a refused sender or refused content fails the delivery without blaming the address. Your own addresses (Settings → Push → Your devices, or `POST /v1/apps/{id}/push/email`) get what [`delivery.ownerDevices`](#your-own-devices) says, whatever `delivery.email` is.

### Quiet hours and the daily cap

An app can limit when and how often its users are pushed, with `delivery` on the app (`PATCH /v1/apps/{id}`, or Settings → Push → Limits in the panel):

```json
{ "delivery": { "quietStart": "22:00", "quietEnd": "08:00", "timeZone": "Europe/Stockholm", "maxPerDay": 3 } }
```

- **Quiet hours.** A push that falls due between `quietStart` and `quietEnd` (in `timeZone`, UTC when empty) waits and goes out when they end; the delivery report shows it as pending until then. A notification that ends before that is not pushed. Leave both times empty for no quiet hours.
- **Daily cap.** With `maxPerDay`, a user who was already pushed that many notifications in the last 24 hours is not pushed another one (the delivery report says so), and gets at most that many automatic notifications from [automations](#automations) in 24 hours. `0` is no cap.

Neither changes what the inbox shows. Notifications with `"urgent": true`, the owner's own devices and webhooks are never held or capped.

### Your own devices

Your own browsers, Telegram chats and addresses (Settings → Push → Your devices) get what `delivery.ownerDevices` says:

| Value | What they get |
|---|---|
| `everyone` | Pushes that are not for particular users or a segment: announcements, not the one an automation sends each user it reminds. **The default for new apps.** |
| `all` | Every push of the app, whoever it is for. Apps made before this setting keep this. |
| `tests` | Nothing but the tests from `POST /v1/apps/{id}/push/test` |

```json
{ "delivery": { "ownerDevices": "all" } }
```

Left out of an update of `delivery`, it stays as it was. One device or chat can choose for itself with `receives` (same values; empty follows the app) when it is added, or later with `PATCH /v1/apps/{id}/push/subscriptions/{sub}`. Tests always reach every one of them. Webhooks choose with `targeted` and `allNotifications` instead.

### What a push contains

A **Web Push** message is encrypted JSON (`aes128gcm`, RFC 8291) for the service worker:

```json
{ "nc": 1, "id": "01M93…", "app": "shop", "appName": "Shop", "title": "…", "body": "…",
  "level": "info", "display": "toast", "dir": "rtl", "lang": "fa",
  "url": "https://…", "image": "https://…", "data": {},
  "actions": [{ "id": "track", "label": "Track", "url": "https://…" }],
  "track": { "key": "pk_…", "user": "42", "hash": "…" }, "delivery": "1a.Xk…" }
```

`/sdk/push-sw.js` shows it and reports clicks with `track`. An **FCM** message has a `notification` with the title, body and image, and `data` with `nc_id`, `nc_app`, `nc_level`, `nc_display`, `nc_url`, `nc_data` (your data as JSON) and `nc_delivery`. A **Telegram** message has the title in bold, the text, and buttons for the link and the actions with web links. Text is in the subscriber's language.

---

## Notifications

### The notification object

| Field | Type | Default | |
|---|---|---|---|
| `app` | string | from the key | App ID. Required with the admin token or a session |
| `display` | `inbox` `toast` `banner` `modal` | `inbox` | |
| `level` | `info` `success` `warning` `error` | `info` | |
| `title` | string | — | **Required**, up to 200 characters |
| `body` | string | `""` | Up to 5000 characters |
| `format` | `text` `markdown` | `text` | Markdown supports `**bold**`, `*italic*`, `~~strike~~`, `` `code` ``, `[label](url)`, `- lists` and `1. lists` |
| `translations` | object | `{}` | `{ "fa": { "title", "body", "actions": ["label 1", …] } }`. Empty fields fall back to the default |
| `imageUrl` | string | `""` | http(s) only |
| `url` | string | `""` | Opened when the notification itself is clicked. Same rules as action URLs |
| `actions` | array | `[]` | Up to 3 `{ "id", "label", "url" }`. The URL may be `https://…`, `/path`, `mailto:`, `tel:` or an app deep link. `javascript:` and `data:` are rejected |
| `data` | object | `{}` | Your own JSON, up to 8 KB, passed to clients as is |
| `priority` | 0–100 | `0` | Higher shows first |
| `dismissible` | bool | `true` | |
| `inbox` | bool | `true` for inbox and toast, `false` for banner and modal | Also list the notification in the inbox |
| `appearance` | object | `{}` | [Display settings](#display-settings) of a toast, banner or modal: `position`, `size`, `duration`, `delay`. Unset fields use the app's defaults |
| `target` | object | everyone | `{ "users": [], "segment": "", "platforms": [], "locales": [], "tags": [], "tagsMatch": "any", "minVersion": "", "maxVersion": "" }`. Empty fields don't restrict. Up to 10,000 users, or one [segment](#segments) instead. A client is in `tags` when it sends **any one** of them (`["ios", "browser"]` reaches a client with only `ios`); `"tagsMatch": "all"` needs every one of them. Tags compare without case. `tagsMatch` is only returned when it is `all` |
| `startsAt` | time | now | Schedule for later |
| `endsAt` | time or null | null | Must be after `startsAt` |
| `ttl` | seconds | — | Input only: sets `endsAt = startsAt + ttl` |
| `draft` | bool | `false` | Drafts are never delivered |
| `urgent` | bool | `false` | The push ignores the app's [quiet hours and daily cap](#quiet-hours-and-the-daily-cap) |
| `variants` | array | `[]` | Makes it an [A/B test](#ab-tests): up to 3 other contents, `{ "title", "body", "url", "imageUrl", "translations" }` |
| `push` | bool | `false` | Also send it as a push notification when it starts. See [Push for clients](#push-for-clients) |

Read-only fields: `id`, `status` (`draft`, `scheduled`, `active`, `expired` or `archived`), `automation` (the [automation](#automations) that sent it, if one did), `pushedAt`, `archivedAt`, `createdAt`, `updatedAt` and `stats` (`seen`, `read`, `clicked`, `dismissed`, counted in unique users, and `pushSent`, `pushFailed`, `pushOpened`, counted per device, chat or webhook).

Unknown fields are rejected, so a typo such as `"titel"` returns `400` instead of being ignored.

### Display settings

Toasts, banners and modals can each have their own `appearance`, and an app has defaults per display type (`appearance` on the app, set in the admin panel under Settings → Display and statistics). A notification's fields win over the app's, and the app's over the page's own SDK options.

| Field | Toast | Banner | Modal |
|---|---|---|---|
| `position` | `top-start` `top-center` `top-end` `bottom-start` `bottom-center` `bottom-end` | `top` `bottom` | `center` `top` `bottom` |
| `size` | `small` `medium` `large` | same | same |
| `duration` | seconds it stays, 0 until closed (SDK default 6) | seconds before it closes by itself; 0 or unset until closed | same as banner |
| `delay` | seconds to wait after the page opens | same | same |

`start` and `end` follow the page's direction: start is the right side on Persian and Arabic pages. A banner or modal with a `duration` is shown once, like a toast: once seen, it does not come back on the next page. Closing by time is not a dismissal. Durations and delays go up to 3600 seconds. Inbox notifications have no appearance; one sent with them is dropped.

```json
{ "display": "toast", "title": "Saved", "appearance": { "position": "bottom-center", "size": "small", "duration": 3 } }
```

`PATCH` changes only the fields you send: `{ "appearance": { "size": "large" } }` keeps the position. Send `""` or `null` to clear a field.

### `POST /v1/notifications`

Creates a notification and returns `201` with it. With an `Idempotency-Key` header (up to 200 characters), a repeated request returns the existing notification with `200` and `Idempotent-Replayed: true`.

### `POST /v1/notifications/broadcast`

Admin token or session only. Publishes the same notification in several apps: the body is a notification without `app`, plus `"apps": ["shop", "blog"]` or `"allApps": true`. It is validated once, then created in each app. Returns `201 { "notifications": [...] }`, one per app. With an `Idempotency-Key` (up to 180 characters), each app uses `<key>:<app>`, so a retry creates nothing twice.

### `GET /v1/notifications`

| Query | |
|---|---|
| `app` | Filter by app (forced to the key's app for secret keys) |
| `status` | `all` (default), `active`, `scheduled`, `draft`, `expired`, `archived` |
| `q` | Search in title and body, or an exact ID |
| `limit` | 1–100, default 30 |
| `cursor` | `nextCursor` from the previous page |

Returns `{ "items": [...], "nextCursor": "…" }`, newest first. `nextCursor` is empty on the last page.

### `GET /v1/notifications/{id}`

Returns the notification with its stats.

### `PATCH /v1/notifications/{id}`

Partial update: fields you leave out keep their value. `translations`, `data` and `actions` are replaced as a whole when present. `target` fields merge one by one. Send `"endsAt": null` to remove the end. The app cannot change. Live clients are told to fetch again.

### `POST /v1/notifications/{id}/archive` · `/unarchive`

Archived notifications stop being delivered and are deleted after the retention period.

### `DELETE /v1/notifications/{id}`

Deletes the notification with its stats. Returns `204`.

### `GET /v1/notifications/{id}/deliveries`

The delivery report: every device, chat and webhook the notification was pushed to, what arrived, what failed and why, and what was opened.

```json
{ "notification": "01M93…", "push": true, "pushedAt": "2026-12-05T18:00:02Z",
  "summary": { "total": 3, "delivered": 2, "failed": 1, "pending": 0, "opened": 1 },
  "byKind": { "webpush": { "total": 2, "delivered": 1, "failed": 1, "pending": 0, "opened": 1 },
              "fcm": { "total": 1, "delivered": 1, "failed": 0, "pending": 0, "opened": 0 } },
  "items": [{ "id": 812, "kind": "webpush", "user": "42", "owner": false, "label": "", "platform": "web",
              "status": "failed", "attempts": 1, "error": "push service answered 410", "createdAt": "…",
              "deliveredAt": null, "openedAt": null }],
  "nextCursor": "" }
```

| Query | |
|---|---|
| `status` | `pending`, `delivered`, `failed` or `opened` |
| `kind` | `webpush`, `fcm`, `telegram` or `webhook` |
| `user` | One user's deliveries |
| `limit`, `cursor` | Up to 200 a page, default 50 |

The counts are kept up to date as deliveries change, so the report costs the same for a push to ten devices or to a million. The per-device rows are kept for `NC_DELIVERY_DAYS` (30 by default). After that the answer has `"pruned": true` and no items, but `summary` and `byKind` stay. For pushes made before 1.4, only a summary taken from the notification's stats remains. `detailsDays` says how long details are kept.

Opens are counted when the browser's service worker or the app reports them (`POST /v1/push/opened`), and when a Telegram or webhook link goes through `/v1/push/open/…`. An opened push also counts as a click of the user.

### A/B tests

A notification with `variants` is shown in two to four versions: its own content (A) and each variant (B, C, D). A user always gets the same one, in the inbox, in pushes and in the links of Telegram and webhook messages; users are split evenly. Fields a variant leaves empty stay as in A.

```json
{ "title": "20% off until Friday", "url": "/pricing",
  "variants": [{ "title": "Until Friday only: pay 20% less" }, { "title": "Get the yearly plan for less", "body": "This week's offer" }] }
```

- `GET /v1/notifications/{id}/variants` (scope manage): `{ "items": [{ "variant": 0, "name": "A", "title": "…", "stats": { "seen": 510, "read": 402, "clicked": 96, "dismissed": 12 }, "clickRate": 0.19, "conversions": 31, "amount": 899, "conversionRate": 0.06, "events": [{ "name": "purchase", "count": 31, "amount": 899 }] }, …], "leader": 0, "minSeen": 30 }`. The rates are per user who saw that version. `leader` is the version with the best conversion rate (or, without conversions, the best click rate), and `null` until every version was seen by `minSeen` users or when they tie.
- `POST /v1/notifications/{id}/variants/{variant}/pick` (scope manage) ends the test: that version becomes the notification for everyone (`0` keeps A) and `variants` is emptied. The numbers already counted stay.
- `POST /v1/preview?variant=1` renders the first variant.

A variant's text is in the notification's default language. Give it `translations` (`{ "fa": { "title": "…", "body": "…" } }`) for other languages; without one, users of a translated language see the notification's own translation. Changing the number of variants after the notification started moves users between versions, so set them before publishing.

### `POST /v1/preview?locale=fa`

Renders an unsaved notification body (same fields as create; `app` is optional) the way a client in that locale would receive it. The response is an inbox item.

---

## One user

Each browser, app install and Telegram chat is registered with a user ID, so you never need a channel per user: send to the user, and it reaches every device they have.

| Method | Path | Scope | |
|---|---|---|---|
| `POST` | `/v1/users/{user}/notifications` | publish | A notification for this user: their inbox and, unless the body says `"push": false`, every device and chat. The body is a [notification](#the-notification-object); `target.users` is set to this user. Accepts `Idempotency-Key` |
| `GET` | `/v1/users/{user}/devices` | manage | `{ "app", "user", "items": [<subscription>] }`: the user's browsers, app installs, chats and email address, with platform, language and last success |
| `DELETE` | `/v1/users/{user}/devices` | manage | Removes them all, the email address too, for example when the account is deleted. `{ "removed": n }` |
| `DELETE` | `/v1/users/{user}/analytics` | manage | Removes the user's page views, events, statistics profile and properties, and takes their page views, visits, bounces, events, amounts and conversions out of the daily totals, so reports look as if they never came. What stays: the daily count of unique visitors (an estimate that cannot forget one visitor), conversions per A/B content, and totals of days older than `NC_ANALYTICS_DAYS`, whose raw hits are gone and which hold no user IDs. `{ "removed": n }` |
| `GET` | `/v1/users/{user}/properties` | manage | `{ "user": "42", "props": { "name": "Sara", "plan": "pro" } }` |
| `PUT` | `/v1/users/{user}/properties` | publish | Sets [properties](#user-properties-and-placeholders): the body is `{ "name": "Sara", "plan": "pro", "trial": null }`. Others stay; `null` removes one |
| `GET` | `/v1/users/{user}/email` | manage | `{ "user": "42", "email": "s…a@example.com", "subscribed": true }`; `email` is empty when there is none |
| `PUT` | `/v1/users/{user}/email` | publish | Sets the address for [email](#email): `{ "email": "sara@example.com", "locale": "fa", "tags": [], "resubscribe": false }` → `{ "user", "email", "subscribed" }` |
| `DELETE` | `/v1/users/{user}/email` | publish | Removes the address. `{ "removed": n }` |

With the admin token, add `?app=<app ID>`.

```bash
curl -X POST https://notify.example.com/v1/users/42/notifications \
  -H "Authorization: Bearer sk_…" \
  -d '{"title": "Your order shipped", "url": "https://shop.example/orders/1042"}'
```

### User properties and placeholders

Tell NotifyCenter what you know about a user (a name, a plan, a city) and use it in two ways:

- **Placeholders.** `{{name}}` in a notification's title, text, link or button labels becomes the user's `name`; `{{name|there}}` falls back to "there" for users without one (without a fallback: nothing). It works in the inbox and in pushes, in every language and variant; values put into links are escaped. `POST /v1/preview?user=42` shows it for one user.
- **Segments.** A [segment](#segments) condition can compare a property: `{ "type": "prop", "key": "plan", "op": "is", "value": "pro" }`.

Set them from your server with `PUT /v1/users/{user}/properties`, or from the site or app with the SDK (`nc.identify({ name: 'Sara' })`, `client.identify({...})` in Flutter), which calls:

`POST /v1/identify` (public key): `{ "user": "42", "userHash": "…", "props": { "name": "Sara", "plan": "pro" } }` → `{ "user": "42", "props": { … } }`. The user ID is proven like for the inbox, so with signed users nobody can change another user's properties.

Names are lowercase letters, digits and `_` (up to 40, starting with a letter); values are text up to 200 characters, numbers or booleans. They come back as they were given: `{ "installed": true, "level": 3, "zip": "01234" }`. Placeholders show them as text (`true`, `3`). A user can have 50. They live in `analytics.db` and work whether statistics are on or off.

---

## Site statistics

NotifyCenter can count page views, visitors and events of the sites and apps that use it, like a small, private analytics service. Turn it on per app (`"analytics": { "enabled": true }` on the app, or the switch in the panel under Settings → Display and statistics). The browser SDK learns it from the inbox answer (`"analytics": true`) and starts sending page views by itself, including in single-page apps; nothing else needs installing.

**Privacy.** No cookies are set. A visitor who is not signed in is counted by a hash of the app, their address and browser with a secret that changes every day and is then deleted; it cannot be traced back and cannot be linked across days. Signed-in users (with a valid `userHash` when the app requires one) are counted by their ID, which lets you see how many of your users came back. A site that has its visitors' consent can set `trackAnonymous: true`, and anonymous device IDs are then counted like user IDs. The SDK sends nothing when the visitor has Do Not Track or Global Privacy Control on, unless the page sets `respectDNT: false`. Addresses and user agents are never stored. Bots and scripts are ignored.

### `POST /v1/collect`

Client API: the public key in `X-App-Key` or `?key=`. A plain-text body works too, so it needs no CORS preflight and can be sent while a page closes.

```json
{ "user": "42", "userHash": "…", "events": [
  { "type": "pageview", "url": "https://shop.example/pricing?utm_source=newsletter", "referrer": "https://www.google.com/" },
  { "type": "event", "name": "purchase", "props": { "plan": "pro" }, "value": 29 } ] }
```

| Field | |
|---|---|
| `type` | `pageview` or `event` |
| `url` | The page. Only its path is kept, and `utm_source`, `utm_medium`, `utm_campaign` and `ref` |
| `path` | Instead of `url`, for app screens: `/settings` |
| `referrer` | Where the visitor came from. Links within the same site are ignored |
| `name` | Event name, up to 80 letters, digits, spaces and `_ . : -` |
| `props` | Event details, a JSON object up to 2 KB: `{ "lang": "fa", "collection": "b_colours", "level": 2 }`. Keep the name for the action and put the details here: the report [breaks an event down](#events-by-property) by any of them, and segments, automations and funnels can ask for their values |
| `value` | An amount, such as revenue; summed per event |
| `anonymous` | `true` to count a signed-out visitor by their device ID; only with their consent |

Up to 50 events a request, and 1200 requests a minute per address. Returns `202 { "accepted": n }`; `accepted` is 0 when statistics are off for the app, or for bots. Visits end after 30 minutes without a page view, at midnight UTC, and when the visitor comes back from another source or campaign. The country comes from Cloudflare's `CF-IPCountry` header when the server is behind Cloudflare and trusts it as a proxy (`NC_TRUST_PROXY`).

### `GET /v1/analytics?app=shop&days=30`

Scope: manage. `days` (1–400), or `from` and `to` as `YYYY-MM-DD` (UTC days), and `limit` (rows per list, 10 by default, up to 100).

```json
{ "app": "shop", "from": "2026-11-07", "to": "2026-12-06",
  "totals": { "visitors": 8120, "pageviews": 31004, "sessions": 10233, "events": 512, "bounceRate": 0.41, "pagesPerSession": 3.03 },
  "previous": { "visitors": 7400, "pageviews": 28810, … },
  "days": [{ "day": "2026-11-07", "visitors": 260, "pageviews": 990, "sessions": 330, "events": 12 }, …],
  "lists": { "page": [{ "value": "/pricing", "hits": 4210, "sessions": 1033 }], "entry": […], "source": [{ "value": "google.com", "hits": 9100, "sessions": 3002 }],
             "medium": […], "campaign": […], "device": […], "browser": […], "os": […], "country": [{ "value": "SE", … }],
             "event": [{ "value": "purchase", "hits": 120, "sessions": 0, "amount": 3480 }] },
  "current": 14,
  "users": { "active": 930, "new": 120, "total": 5200 } }
```

`previous` is the period of the same length just before. In `lists`, `hits` counts page views (events for `event`) and `sessions` counts visits that started on that page or came that way; an empty `source` means direct. Unique visitors are estimated within about 2%, and over several days a signed-out visitor counts once per day. `current` is visitors in the last five minutes; `users` counts signed-in users seen in the period, first seen in it, and in total.

### Events by property

An event's `props` can be counted one by one. An app that sends `practice` with `{ "lang", "collection", "level", "cards" }` sees how often learners practised in each language, and in each collection of one language.

`GET /v1/analytics/events/{name}?app=shop&by=lang&days=30` (scope manage):

```json
{ "app": "shop", "event": "practice", "by": "lang", "from": "2026-11-10", "to": "2026-12-09", "keptDays": 90,
  "days": ["2026-11-10", …, "2026-12-09"],
  "total": { "value": null, "hits": 1200, "visitors": 85, "amount": 0, "daily": [31, 40, …] },
  "rows": [ { "value": "fa", "hits": 700, "visitors": 50, "amount": 0, "daily": [18, 22, …] },
            { "value": "ar", "hits": 410, "visitors": 30, "amount": 0, "daily": […] },
            { "value": null, "hits": 90, "visitors": 12, "amount": 0, "daily": […] } ],
  "more": 0 }
```

| Parameter | |
|---|---|
| `by` | The property to count by. Without it there are no `rows`, only `total` |
| `where` | Only the events with this value, as `property:value`: `&where=lang:fa&where=level:2` (up to 5) |
| `match` | `prefix` counts every event whose name starts with `name` |
| `limit` | Values to list, most common first, 1–200 (20 by default); `more` counts the rest |
| `days`, `from`, `to` | The period, like the report |

Values are shown and compared as text: `2`, `2.0` and `"2"` are one value, and `true` is `"true"`. `null` is the events without the property. `daily` follows `days`. `visitors` counts a signed-in user once and an anonymous visitor once a day. It reads the raw events, so it reaches back `keptDays` (`NC_ANALYTICS_DAYS`).

`GET /v1/analytics/events/{name}/props?app=shop` lists the properties the event was sent with, most used first: `{ "props": [{ "key": "lang", "events": 1110, "values": 4, "top": ["fa", "ar", "ckb", "en"] }, …], "sampled": 1200 }`. It reads the newest 20,000 events of the period; `values` is `-1` above 1,000.

In the panel, open an event in the statistics, pick a property, and tap a value to look inside it.

### Conversions

An event of a user who clicked a notification shortly before is credited to that notification: "this notification brought 120 purchases". The window is the app's `analytics.attributionHours` (24 by default, 1–720), set in the panel under Settings → Display and statistics. Each event counts for the notification the user clicked last. Clicks in the widget, in browser and app pushes (`/v1/push/opened`) and in Telegram and webhook links all count.

It works for signed-in users and for anonymous device IDs: the SDK sends the visitor's device ID, the server looks up their last click with it, and keeps only the notification's ID with the event.

- `GET /v1/notifications/{id}/conversions` (scope manage): `{ "enabled": true, "attributionHours": 24, "clicked": 310, "conversions": 120, "amount": 3480, "rate": 0.39, "events": [{ "name": "purchase", "count": 104, "amount": 3480 }, { "name": "signup", "count": 16, "amount": 0 }] }`. `rate` is conversions per user who clicked.
- In the report, `lists.conversion` ranks notifications by the events credited to them in the period, and `titles` names them.

### Funnels

A funnel counts how many visitors take two to six steps in order, and where they drop out. A step is a page viewed (`{ "type": "page", "path": "/pricing", "match": "prefix" }`; `prefix` also counts the pages under it) or an event done (`{ "type": "event", "event": "signup" }`). An event step can ask for [property values](#event-filters), `"props": { "plan": "pro" }`, and with `"match": "prefix"` counts every event whose name starts with `event`.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/funnels?app=shop` | `{ "items": [<funnel>] }` |
| `POST` | `/v1/funnels` | `{ "name", "steps": [...] }` saves one |
| `POST` | `/v1/funnels/preview?days=30` | The numbers of steps that are not saved |
| `GET` | `/v1/funnels/{id}?days=30` | The funnel with `"result": { "from", "to", "visitors": [964, 553, 256, 148] }` and `keptDays`. Takes `from` and `to` like the report |
| `PATCH` | `/v1/funnels/{id}` | Changes the name and the steps |
| `DELETE` | `/v1/funnels/{id}` | |

Scope: manage. `visitors[i]` took steps 1 to i+1, each after the one before. A visitor counts once; a signed-in user over the whole period, an anonymous one only within a day, because their identity changes daily. Funnels read the raw page views and events, which are kept for `NC_ANALYTICS_DAYS`.

### Retention

`GET /v1/analytics/retention?app=shop&weeks=8` (scope manage; 1 to 26 weeks): `{ "weeks": [{ "start": "2026-10-13", "users": 41, "returned": [41, 34, 36, …] }], "keptDays": 90 }`. Each entry is the users first seen in the seven days from `start`; `returned[0]` is that week (everyone), `returned[1]` how many of them were seen in the week after, and so on up to this week. Only known users count.

### CSV export

`GET /v1/export?app=shop&what=days&days=30` (scope manage) downloads a CSV file that Excel and Google Sheets open. `what` is `days` (a line per day: visitors, page views, visits, events), `notifications` (every notification of the app with what it reached), or a list of the report: `page`, `entry`, `source`, `medium`, `campaign`, `device`, `browser`, `os`, `country`, `event`, `conversion`. The period is given like for the report. With `what=event&event=practice`, the file is that one event: per day, or with `&by=lang` per value of the property, and `&where=property:value` like the [breakdown](#events-by-property). Values that a spreadsheet would read as a formula get a leading `'`.

### `POST /v1/track`

Events from your server, such as a confirmed payment: scope publish, `{ "user": "42", "name": "purchase", "props": { "plan": "pro" }, "value": 29 }` or `{ "user": "42", "events": [{ "name": "…" }, …] }` (up to 50; with the admin token add `"app"`). They count in the statistics of that user and as conversions, like events from the SDK. Returns `202 { "accepted": 1, "notification": "01M9…" }` with the notification they were credited to, or `""`.

Statistics live in their own database, `analytics.db`, next to `notifycenter.db`. Raw page views and events are kept for `NC_ANALYTICS_DAYS` (90); the daily totals behind the reports stay for two years.

### Segments

A segment is a saved group of users described by what they did on the site: "signed up in the last 30 days and has not bought", "saw the pricing page this week but did not buy", "has not come back for 14 days". It is worked out from the statistics each time it is used, so it is always current. Only known users count: signed-in users, and anonymous devices when the site counts them with consent (`trackAnonymous`); a hashed visitor of one day cannot be found again.

```json
{ "app": "shop", "name": "Saw pricing, did not buy",
  "rules": { "match": "all", "conditions": [
    { "type": "visited", "path": "/pricing", "days": 7 },
    { "type": "didNot", "event": "purchase", "days": 7 } ] } }
```

| Condition `type` | The user… | Fields |
|---|---|---|
| `active` | was seen in the last `days` days | `days` |
| `inactive` | was seen before, but not in the last `days` days | `days` |
| `new` | was first seen in the last `days` days | `days` |
| `visited` | viewed `path` in the last `days` days | `path`, `match`: `exact` (default) or `prefix` for the page and the ones under it |
| `notVisited` | did not view `path` in the last `days` days | same |
| `did` | did `event` at least `min` times (1 by default) in the last `days` days | `event`, `min`, and the [event filter](#event-filters) fields `match` and `props` |
| `didNot` | did not do `event` in the last `days` days | `event`, `match`, `props` |
| `prop` | has a [property](#user-properties-and-placeholders) that compares as asked. No `days` | `key`, `op`: `is` (default), `isNot`, `contains`, `gt`, `lt`, `exists`, `notExists`; `value`. `gt` and `lt` compare numbers, and text that is a number; never `true` or `false` |

For example, the learners who practised Persian at least three times this week: `{ "type": "did", "event": "practice", "props": { "lang": "fa" }, "min": 3, "days": 7 }`.

`match` is `all` (every condition) or `any` (at least one). Up to 10 conditions; `days` is 1 to 400, but page views and events older than `NC_ANALYTICS_DAYS` are no longer there to be found, while `active`, `inactive` and `new` use the user's first and last visit and reach back two years.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/segments?app=shop` | `{ "items": [<segment>] }`. Add `&count=1` for each one's `users` now |
| `POST` | `/v1/segments` | Create. Returns `201` with the segment |
| `GET` | `/v1/segments/{id}?users=20` | `{ "segment": { …, "users": 312 }, "users": ["42", …] }`, with up to `users` (at most 1000) of its user IDs |
| `PATCH` | `/v1/segments/{id}` | Change `name` or `rules` |
| `DELETE` | `/v1/segments/{id}` | `204`. Notifications already sent to it keep their users |
| `POST` | `/v1/segments/preview` | Rules that are not saved yet: `{ "app", "rules" }` → `{ "users": 312, "sample": ["42", …] }` |

All with scope manage. To send to a segment, put its ID in `target.segment` of a new notification (`POST /v1/notifications`) instead of `target.users`; the other target fields still narrow it down. The users are worked out at that moment and fixed for that notification, up to 200,000 of them; a segment with none, or with more, is refused with `422`. Changing the notification later keeps them. The notification then shows `segment` and `segmentUsers` (how many) in its target, and is not resent when users join the segment later: for that, use an automation.

### Event filters

Segment conditions (`did`, `didNot`), automation triggers and their `unless`, and funnel steps pick events by name, and can also ask for:

| Field | |
|---|---|
| `match` | `exact` (default) or `prefix`: every event whose name starts with the one given, like `practice` for `practice: b_colours` |
| `props` | Up to 5 property values the event must have: `{ "lang": "fa", "level": 2 }`. Values are text, numbers or `true`/`false`, compared as text, so `"2"` matches `2`. Names are up to 64 letters, digits and `_ . -` |

### Automations

An automation sends a notification to one user after something they did, or did not do:

```json
{ "app": "shop", "name": "Help choosing a plan",
  "trigger": { "type": "pageview", "path": "/pricing" },
  "delayMinutes": 60, "unless": "purchase", "cooldownDays": 7,
  "notification": { "display": "toast", "title": "Need help choosing a plan?", "url": "/contact", "ttl": 86400 } }
```

| Field | |
|---|---|
| `trigger` | `{ "type": "event", "event": "signup" }`: the user does this event (from the SDK or `POST /v1/track`); with [`match` and `props`](#event-filters) only some of them, `{ "type": "event", "event": "practice", "props": { "lang": "fa" } }`. `{ "type": "pageview", "path": "/pricing", "match": "exact" }`: the user views this page (`prefix` for the pages under it too). `{ "type": "inactive", "days": 14 }`: the user has not come back for this many days (1–365), checked every ten minutes; it is sent once per absence |
| `delayMinutes` | Wait this long first, up to 30 days. `0` sends at once |
| `unless` | An event name. If the user does it after the trigger and before the send, nothing is sent: "unless they bought". `unlessMatch` (`prefix`) and `unlessProps` narrow it down like [`match` and `props`](#event-filters). The event that started the automation never cancels it, even when it matches |
| `cooldownDays` | A user gets this automation at most once in this many days (7 by default, up to 365). `0` sends every time |
| `enabled` | `true` by default. Turning it off also drops the sends that are waiting |
| `notification` | What is sent: a [notification](#the-notification-object) without `app`, `target`, `startsAt`, `endsAt` or `draft`. `ttl` ends each one that long after it is sent. With `"push": true` it also goes to the user's devices |

| `steps` | Follow-ups, up to 5: `[{ "delayMinutes": 1440, "notification": { "title": "…" } }, …]`. Each is sent `delayMinutes` after the one before it, to the users who got that one. `unless` stops the rest for a user who does the event; `cooldownDays` and the app's daily cap count the automation once. Triggering again while a user is in the sequence does not restart it |

Read-only: `sent` (notifications it sent, counted per user), `pending` (users waiting for a send), `lastSentAt`, `createdAt`, `updatedAt`.

A welcome series is one automation: the trigger is `signup`, the notification is the welcome, and `steps` are the tip a day later and the offer three days after that, with `"unless": "purchase"`.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/automations?app=shop` | `{ "items": [<automation>] }` |
| `POST` | `/v1/automations` | Create. Returns `201` |
| `GET` | `/v1/automations/{id}` | |
| `PATCH` | `/v1/automations/{id}` | Fields you send change; `notification` fields merge one by one; `steps`, `trigger.props` and `unlessProps` are replaced as a whole. A new `unless` drops the old one's `unlessMatch` and `unlessProps`, and a trigger with a `type` replaces the whole trigger |
| `DELETE` | `/v1/automations/{id}` | `204` |

All with scope manage. Like segments, triggers only see known users. Each send is an ordinary notification for those users, with `automation` set to the automation's ID, so it has stats, a delivery report and [conversions](#conversions) like any other. Users whose sends fall due together get one notification between them.

## Apps

These endpoints work with the admin token or a session only.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/apps` | List, with `counts` of active, scheduled, draft and total notifications |
| `POST` | `/v1/apps` | `{ "id": "my-shop", "name": "My Shop", "allowedOrigins": [], "requireSignedUsers": true }`. `requireSignedUsers` defaults to `true`. Returns the app with `secretKey`, shown only this once |
| `GET` | `/v1/apps/{id}` | |
| `PATCH` | `/v1/apps/{id}` | `{ "name", "allowedOrigins": ["https://shop.example"], "requireSignedUsers": true, "appearance": { "toast": { "position": "bottom-end", "duration": 8 } }, "analytics": { "enabled": true } }`. `appearance` replaces all the defaults; `{}` clears them |
| `POST` | `/v1/apps/{id}/rotate-secret` | New secret key (returned once); the old one stops working |
| `POST` | `/v1/apps/{id}/rotate-public-key` | New public key; clients need updating |
| `POST` | `/v1/apps/{id}/rotate-signing-secret` | New signing secret; hashes made with the old one stop working |
| `DELETE` | `/v1/apps/{id}` | Deletes the app, its notifications, stats, keys and push subscriptions |

App IDs are 1–40 lowercase letters, digits and dashes. An app also has `signingSecret` (`us_…`), `requireSignedUsers`, `analytics` ([site statistics](#site-statistics): `enabled`, `attributionHours`), `appearance` (default [display settings](#display-settings) by display type: `toast`, `banner`, `modal`), and `fcm` (`configured`, `projectId`, `clientEmail`; the private key is never returned).

### API keys

| Method | Path | |
|---|---|---|
| `GET` | `/v1/apps/{id}/keys` | `{ "items": [{ "id", "name", "hint", "scopes", "createdAt", "expiresAt", "lastUsedAt", "revokedAt" }] }` |
| `POST` | `/v1/apps/{id}/keys` | `{ "name": "Order service", "scopes": ["publish"], "expiresInDays": 90 }` (0 = never). Returns `201 { "key", "token" }`; the token is shown only this once |
| `DELETE` | `/v1/apps/{id}/keys/{key}` | Revokes the key and returns it |

## Push administration

Admin token or session only.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/push/settings` | `{ "webPush": { "publicKey", "contact", "managed" }, "publicUrl": { "value", "managed" }, "telegram": { "configured", "managed", "running", "bot", "error" }, "email": { "configured", "managed", "host", "port", "security", "username", "hasPassword", "from", "fromName" } }` |
| `PATCH` | `/v1/push/settings` | `{ "telegramBotToken": "123:ABC…", "webPushContact": "mailto:you@example.com", "publicUrl": "https://notify.example.com" }`. The token is checked with Telegram first; `""` disconnects the bot. `409 managed` when set with `NC_TELEGRAM_BOT_TOKEN`, `NC_WEBPUSH_CONTACT` or `NC_PUBLIC_URL`. `"email": { "host", "port", "security", "username", "password", "from", "fromName" }` sets the mail server for [email](#email): `security` is `tls`, `starttls`, `none` or empty (TLS on port 465, STARTTLS elsewhere when offered); the port defaults to 587, or 465 with `tls`; a password left out keeps the saved one; an empty `host` removes the server. It is tried first, and refused with `422` when the server does not accept it; `409 managed` when set with `NC_SMTP_HOST` |
| `POST` | `/v1/push/settings/email/test` | `{ "to": "you@example.com" }` sends a test email through the server's default mail server. `{ "result": "delivered" }`, or the `error` |
| `PUT` | `/v1/apps/{id}/push/smtp` | `{ "host", "port", "security", "username", "password", "from", "fromName" }` gives the app a mail server of its own, with the same fields and rules as `email` above. It is tried first; leave `password` out to keep the saved one. Answers with the app, whose `smtp` shows the settings without the password |
| `DELETE` | `/v1/apps/{id}/push/smtp` | Removes it: the app's emails go through the server's default again |
| `POST` | `/v1/apps/{id}/push/smtp/test` | `{ "to": "you@example.com" }` sends a test email the way the app's emails go out. `409 email_not_configured` when neither the app nor the server has a mail server |
| `GET` | `/v1/apps/{id}/push` | `{ "fcm", "smtp", "email": { "configured", "source": "app" or "server", "from", "fromName" }, "counts": { "webpush", "fcm", "telegram", "webhook", "email", "owner", "users", "pending" }, "subscriptions": [...] }` (latest 200) |
| `PUT` | `/v1/apps/{id}/push/fcm` | `{ "credentials": <service account JSON, as an object or a string> }`. Checked by fetching an access token |
| `DELETE` | `/v1/apps/{id}/push/fcm` | Removes the Firebase credentials |
| `POST` | `/v1/apps/{id}/push/owner` | `{ "subscription": <PushSubscription>, "label", "receives" }` registers your own browser for the app's pushes ([what it gets](#your-own-devices)) |
| `POST` | `/v1/apps/{id}/push/webhooks` | Adds a [webhook](#webhooks) |
| `POST` | `/v1/apps/{id}/push/telegram` | `{ "chatId": "-100…" or "@channel", "label", "receives" }` connects a chat, group or channel that gets the app's pushes ([what it gets](#your-own-devices)). The bot must be in it; a confirmation message is sent first |
| `POST` | `/v1/apps/{id}/push/email` | `{ "email": "you@example.com", "label", "locale", "receives" }` adds an address of yours that gets the app's pushes as email ([what it gets](#your-own-devices)). A first message is sent; the address is only added when the mail server takes it |
| `PATCH` | `/v1/apps/{id}/push/subscriptions/{sub}` | `{ "receives": "all" \| "everyone" \| "tests" \| "" }` chooses what one of your own devices or chats gets; `""` follows the app. `409` for users' devices and webhooks |
| `DELETE` | `/v1/apps/{id}/push/subscriptions/{sub}` | Removes a subscription |
| `POST` | `/v1/apps/{id}/push/test` | Sends a test right away to the owner subscriptions, or to `{ "subscription": "<id>" }`. Returns `{ "results": [{ "id", "kind", "label", "result", "error" }] }` |

### Webhooks

`POST /v1/apps/{id}/push/webhooks` with `{ "url", "format", "label", "locale", "allNotifications", "targeted" }` posts the app's notifications to another service. A test message is sent first, and the webhook is only added when it is accepted.

| `format` | Sends |
|---|---|
| `discord` | A Discord embed with the title, text, link, image and buttons as links, in the level's colour |
| `slack` | Slack blocks with the title, text, image and link buttons |
| `json` | `{ "event": "notification", "id", "app", "appName", "display", "level", "title", "text", "html", "locale", "dir", "url", "imageUrl", "buttons", "data", "targetUsers", "startsAt", "delivery" }`. A `ping` event is sent when it is added |

`format` is detected from Discord and Slack URLs when left out. By default a webhook gets the notifications sent as push that are for everyone; `allNotifications` adds the ones without push (from when the webhook was added), and `targeted` adds the ones for specific users. `locale` picks the translation.

JSON requests carry `X-NotifyCenter-Event`, `X-NotifyCenter-Delivery`, `X-NotifyCenter-Timestamp` and `X-NotifyCenter-Signature: sha256=<hex>`, the HMAC-SHA256 of `<timestamp>.<body>` with the secret returned once when the webhook is added (`whsec_…`). Check it, and reject old timestamps. A `2xx` answer counts as delivered; `410` (and `404` for Discord and Slack) removes the webhook; `429`, `408` and `5xx` are retried. Webhooks appear in the app's subscriptions with `kind: "webhook"`; remove one like any subscription.

## Overview

`GET /v1/overview?app=&days=14` returns notification counts by status, the number of users who saw something new in the period (added up per app over all apps), and per-day `seen`, `read`, `clicked` and `dismissed` counts (UTC days, up to 90). The numbers come from counters kept as things happen, so the dashboard is as fast with a million notifications as with ten, and the daily counts stay after old notifications are deleted.

## Admin session

| Method | Path | |
|---|---|---|
| `POST` | `/v1/auth/login` | `{ "username", "password", "code" }` with `X-Requested-With: NotifyCenter`. Sets the `nc_session` cookie. `username` is a member's; leave it out (or send `admin`) for the owner. `code` is asked for with `401 two_factor_required` when the account has the two-step sign-in on; a wrong one is `401 wrong_code`. 5 failures lock the IP out for 15 minutes |
| `POST` | `/v1/auth/logout` | |
| `GET` | `/v1/auth/session` | `{ "authenticated", "version", "passwordManaged", "user": { "id", "username", "name", "role", "twoFactor" } }` |
| `POST` | `/v1/auth/password` | `{ "current", "new" }` changes your own password and signs out your other sessions |
| `POST` | `/v1/auth/2fa/setup` | Starts the two-step sign-in for your account: `{ "secret", "uri", "qr" }` (the key, the `otpauth://` link and its QR code as SVG). Nothing changes until a code is confirmed |
| `POST` | `/v1/auth/2fa/enable` | `{ "code" }` from the authenticator app turns it on. `{ "twoFactor": true, "recoveryCodes": [8 codes] }`, shown once; each signs in once in place of a code |
| `POST` | `/v1/auth/2fa/disable` | `{ "password" }` turns it off |

### Panel users

The **owner** is the account every server has: it signs in with the admin password. The owner and admins can add **members**, who sign in with a user name and a password of their own:

| Role | Can |
|---|---|
| `admin` | Everything the owner can: apps, keys, push and server settings, members, the activity log |
| `editor` | Send and manage notifications (also to several apps), segments and automations; see statistics and delivery reports |
| `viewer` | Look at all of that, change nothing (`403 read_only` on changes; previews work) |

Editors and viewers get `403 forbidden` on settings, and never see an app's signing secret.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/members` | `{ "items": [{ "id", "username", "name", "role", "twoFactor", "disabled", "createdAt", "updatedAt", "lastLoginAt" }], "owner": { … } }` |
| `POST` | `/v1/members` | `{ "username", "name", "role", "password" }`. User names are 2 to 32 lowercase letters, digits, dots, dashes or underscores; passwords at least 8 characters |
| `PATCH` | `/v1/members/{id}` | `{ "name", "role", "password", "disabled" }`, any of them. A new password, or turning the account off, signs the member out. Nobody changes their own role or turns themselves off |
| `DELETE` | `/v1/members/{id}` | Removes the member and signs them out |
| `POST` | `/v1/members/{id}/2fa/reset` | Turns the member's two-step sign-in off, for one who lost their phone and recovery codes |

These need the admin token, the owner or an admin. An owner who lost both the phone and the recovery codes runs `notifycenter 2fa-off` on the server (`notifycenter 2fa-off <user name>` does the same for a member).

### Activity log

`GET /v1/audit?actor=&app=&limit=50&cursor=` (admin token, owner or admin) lists what was changed, newest first: `{ "items": [{ "id", "at", "actor", "name", "action", "app", "target", "detail", "ip" }], "nextCursor", "keptDays" }`. `actor` is `owner`, `token` (the admin token) or a member's ID; `action` is a name like `notification.create`, `app.update`, `member.create` or `auth.login`; `detail` is a few words such as the notification's title.

Sign-ins and every change made by a panel user or with the admin token are logged. What app keys do (your backend publishing notifications) is not, and neither are reads, previews and tests. Entries are kept for `NC_AUDIT_DAYS` (365).

### Backups

A backup is one `.tar.gz` file with both databases, made while the server keeps working. These need the admin token, the owner or an admin.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/backup` | `{ "settings", "status", "items", "dir" }`: the schedule and the storage, how the last backup went, and the backups on the server, newest first |
| `PATCH` | `/v1/backup` | `{ "enabled", "everyHours", "keep", "s3" }`, any of them |
| `POST` | `/v1/backup/run` | Makes a backup now and answers like `GET /v1/backup`; `500 backup_failed` with the reason when it could not |
| `GET` | `/v1/backup/files/{name}` | Downloads a backup. It holds every key and password hash; downloads are written to the activity log |
| `DELETE` | `/v1/backup/files/{name}` | Deletes it from the server; a copy in the storage stays |

`everyHours` is 1 to 720 (24 at first) and `keep`, the number of backups that stay, 1 to 365 (7). With `enabled` the server makes one whenever the last good backup is older than `everyHours`, and tries again half an hour after a failure.

`s3` is S3-compatible storage that gets a copy of each backup: `{ "endpoint", "region", "bucket", "prefix", "accessKey", "secretKey" }`. `endpoint` is the service's address (empty for Amazon S3), `region` defaults to `us-east-1` and `prefix` is a folder in the bucket. Before it is saved the server writes and removes a small test file there, and answers `422` with what the storage said when that fails. Leave `secretKey` out to keep the saved one; it never comes back, only `"hasSecret": true`. An empty `bucket` turns the storage off. The storage keeps the newest `keep` backups too; other files in the bucket are left alone.

`status` is `{ "at", "ok", "error", "file", "size", "remote" }`; `remote` is `"ok"` when the copy reached the storage, the problem when it did not (the backup on the server is still good then), and empty without storage.

On the server, `notifycenter backup [folder]` writes a backup and `notifycenter restore <file>` puts one back while the server is stopped. Backups are in `NC_BACKUP_DIR`, by default `backups` in the data directory.

## Documentation

`GET /docs` (this reference as a page), `GET /openapi.json`, `GET /llms.txt` (a short guide for AI assistants) and `GET /llms-full.txt` (the guide with this whole reference). They need no key.

## Data retention

Every hour the server deletes notifications that ended or were archived more than `NC_RETENTION_DAYS` ago (90), notifications for specific users that started more than `NC_PERSONAL_DAYS` ago (180) even if they have no end, delivery-log rows older than `NC_DELIVERY_DAYS` (30), and raw page views and events older than `NC_ANALYTICS_DAYS` (90). Notifications for everyone without an end stay until you archive them. Deleting a notification deletes its per-user states and deliveries too.

## Health

`GET /healthz` returns `{ "ok": true, "version": "…", "streams": 3 }`, or `503` when the database does not answer.
