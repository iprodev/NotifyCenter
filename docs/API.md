# NotifyCenter API

All endpoints are under `/v1` and use JSON. Times are RFC 3339 strings in UTC, such as `2026-01-31T09:00:00Z`.

A running server also serves this reference at `/docs`, an OpenAPI 3.1 description at `/openapi.json`, and plain-text guides for AI assistants at `/llms.txt` and `/llms-full.txt`.

- [Authentication](#authentication): keys, scoped API keys, signed users
- [Errors](#errors)
- [Client API](#client-api): inbox, events, read-all, live stream
- [Push for clients](#push-for-clients): Web Push, FCM, Telegram
- [Notifications](#notifications): create, send to several apps, list, get, update, archive, delete, preview
- [Apps](#apps): settings, API keys
- [Push administration](#push-administration)
- [Overview](#overview)
- [Admin session](#admin-session)

## Authentication

| Caller | Credential | Scope |
|---|---|---|
| Websites, mobile apps | Public key in `X-App-Key: pk_…` or `?key=pk_…` | Client API and push subscriptions for that app |
| Your backend | `Authorization: Bearer sk_…`, the app's secret key | Notifications of that app |
| Your services | `Authorization: Bearer sk_…`, a scoped API key | `publish` (create, preview) and/or `manage` (list, get, update, archive, delete) for that app |
| Scripts | `Authorization: Bearer <NC_ADMIN_TOKEN>` | Everything |
| Admin panel | `nc_session` cookie + `X-Requested-With: NotifyCenter` on changes | Everything |

The client API sends CORS headers. If an app has **allowed origins**, browsers on other origins get `403 origin_not_allowed`. Requests without an `Origin` header, which is how native apps call it, are not affected.

### Scoped API keys

Besides its secret key, an app can have any number of API keys, each with a name, the `publish` and/or `manage` scope and an optional expiry. They are made, listed and revoked in the admin panel or with the [key endpoints](#api-keys). The last use of each key is recorded. A key that lacks the scope gets `403 forbidden`; an expired or revoked key gets `401 unauthorized`.

### Signed users

The public key is public: anyone who has it can ask for any user's inbox. To prevent that, turn on **Require signed user IDs** for the app (`requireSignedUsers: true`). Clients then send, next to the user ID,

```
userHash = hex( HMAC-SHA256( key = app signing secret, message = user ID ) )
```

as the `userHash` query parameter, the `X-User-Hash` header or a `userHash` field in the body. Compute it on your server, never in the browser or app; the signing secret is on the app's page and can be rotated. A missing or wrong hash gets `401 invalid_user_hash`.

User IDs that start with `anon-` (the browser SDK's anonymous device IDs) need no hash, but then only receive notifications for everyone, never ones aimed at specific users.

Rate limits are per IP: 240 requests a minute for the client API (bursts up to 120) and 600 a minute for the management API. Over the limit, the response is `429` with a `Retry-After` header.

## Errors

```json
{ "error": { "code": "invalid_input", "message": "Some fields are invalid.",
  "fields": [{ "field": "title", "message": "is required" }] } }
```

| Status | Codes |
|---|---|
| 400 | `bad_json` (with unknown field names), `invalid_query`, `invalid_event`, `invalid_user`, `invalid_subscription`, `invalid_token`, `invalid_type`, `invalid_idempotency_key` |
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

A comment line is sent every 25 seconds to keep proxies from closing the connection. A server allows 20 streams per IP.

---

## Push for clients

Notifications created with `"push": true` are also sent as push notifications when they start, once, to every subscription of the app whose user and device match the target. Three channels exist:

| Channel | For | Needs |
|---|---|---|
| Web Push | Browsers, including installed web apps on iOS 16.4+ | Nothing: the server makes its VAPID key on first start. Your site serves a small service worker |
| FCM | Android and iOS apps | The service account JSON of the app's Firebase project, set on the app's page |
| Telegram | Anyone with Telegram | A bot token in the settings. The bot uses long polling, so the server needs no public address |

Subscriptions of the app's owner (your own browser, a Telegram chat, group or channel) get every push of the app, whatever its target. Temporary failures are retried with backoff, up to six attempts over about 15 minutes. Subscriptions that the push service reports as gone are deleted, and so are ones it rejects five times.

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

For FCM, send `"type": "fcm"` and `"token": "<registration token>"` instead of `subscription`; `platform` defaults to `android`. Web Push endpoints must belong to a known push service (Google, Mozilla, Apple, Microsoft, or hosts in `NC_PUSH_ALLOWED_HOSTS`). Returns `201 { "id", "type", "fcmConfigured" }`.

### `POST /v1/push/unsubscribe`

`{ "type": "webpush", "endpoint": "…" }` or `{ "type": "fcm", "token": "…" }`. Returns `{ "removed": true }`.

### `POST /v1/push/telegram/link`

`{ "user": "42", "userHash": "…", "locale": "fa" }` returns `201 { "url": "https://t.me/<bot>?start=<code>", "bot", "expiresAt" }`. The link works once, for 15 minutes. When the user opens it and taps **Start**, the chat is connected to that user. In the chat, `/stop` disconnects it, `/list` shows the connected apps and `/id` shows the chat ID. Without a bot the answer is `503 telegram_not_configured`.

### What a push contains

A **Web Push** message is encrypted JSON (`aes128gcm`, RFC 8291) for the service worker:

```json
{ "nc": 1, "id": "01M93…", "app": "shop", "appName": "Shop", "title": "…", "body": "…",
  "level": "info", "display": "toast", "dir": "rtl", "lang": "fa",
  "url": "https://…", "image": "https://…", "data": {},
  "actions": [{ "id": "track", "label": "Track", "url": "https://…" }],
  "track": { "key": "pk_…", "user": "42", "hash": "…" } }
```

`/sdk/push-sw.js` shows it and reports clicks with `track`. An **FCM** message has a `notification` with the title, body and image, and `data` with `nc_id`, `nc_app`, `nc_level`, `nc_display`, `nc_url` and `nc_data` (your data as JSON). A **Telegram** message has the title in bold, the text, and buttons for the link and the actions with web links. Text is in the subscriber's language.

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
| `target` | object | everyone | `{ "users": [], "platforms": [], "locales": [], "tags": [], "minVersion": "", "maxVersion": "" }`. Empty fields don't restrict. Up to 10,000 users |
| `startsAt` | time | now | Schedule for later |
| `endsAt` | time or null | null | Must be after `startsAt` |
| `ttl` | seconds | — | Input only: sets `endsAt = startsAt + ttl` |
| `draft` | bool | `false` | Drafts are never delivered |
| `push` | bool | `false` | Also send it as a push notification when it starts. See [Push for clients](#push-for-clients) |

Read-only fields: `id`, `status` (`draft`, `scheduled`, `active`, `expired` or `archived`), `pushedAt`, `archivedAt`, `createdAt`, `updatedAt` and `stats` (`seen`, `read`, `clicked`, `dismissed`, counted in unique users, and `pushSent`, `pushFailed`, counted per device or chat).

Unknown fields are rejected, so a typo such as `"titel"` returns `400` instead of being ignored.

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

### `POST /v1/preview?locale=fa`

Renders an unsaved notification body (same fields as create; `app` is optional) the way a client in that locale would receive it. The response is an inbox item.

---

## Apps

These endpoints work with the admin token or a session only.

| Method | Path | |
|---|---|---|
| `GET` | `/v1/apps` | List, with `counts` of active, scheduled, draft and total notifications |
| `POST` | `/v1/apps` | `{ "id": "my-shop", "name": "My Shop", "allowedOrigins": [] }`. Returns the app with `secretKey`, shown only this once |
| `GET` | `/v1/apps/{id}` | |
| `PATCH` | `/v1/apps/{id}` | `{ "name", "allowedOrigins": ["https://shop.example"], "requireSignedUsers": true }` |
| `POST` | `/v1/apps/{id}/rotate-secret` | New secret key (returned once); the old one stops working |
| `POST` | `/v1/apps/{id}/rotate-public-key` | New public key; clients need updating |
| `POST` | `/v1/apps/{id}/rotate-signing-secret` | New signing secret; hashes made with the old one stop working |
| `DELETE` | `/v1/apps/{id}` | Deletes the app, its notifications, stats, keys and push subscriptions |

App IDs are 1–40 lowercase letters, digits and dashes. An app also has `signingSecret` (`us_…`), `requireSignedUsers`, and `fcm` (`configured`, `projectId`, `clientEmail`; the private key is never returned).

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
| `GET` | `/v1/push/settings` | `{ "webPush": { "publicKey", "contact", "managed" }, "telegram": { "configured", "managed", "running", "bot", "error" } }` |
| `PATCH` | `/v1/push/settings` | `{ "telegramBotToken": "123:ABC…", "webPushContact": "mailto:you@example.com" }`. The token is checked with Telegram first; `""` disconnects the bot. `409 managed` when set with `NC_TELEGRAM_BOT_TOKEN` or `NC_WEBPUSH_CONTACT` |
| `GET` | `/v1/apps/{id}/push` | `{ "fcm", "counts": { "webpush", "fcm", "telegram", "owner", "users", "pending" }, "subscriptions": [...] }` (latest 200) |
| `PUT` | `/v1/apps/{id}/push/fcm` | `{ "credentials": <service account JSON, as an object or a string> }`. Checked by fetching an access token |
| `DELETE` | `/v1/apps/{id}/push/fcm` | Removes the Firebase credentials |
| `POST` | `/v1/apps/{id}/push/owner` | `{ "subscription": <PushSubscription>, "label" }` registers your own browser for every push of the app |
| `POST` | `/v1/apps/{id}/push/telegram` | `{ "chatId": "-100…" or "@channel", "label" }` connects a chat, group or channel that gets every push of the app. The bot must be in it; a confirmation message is sent first |
| `DELETE` | `/v1/apps/{id}/push/subscriptions/{sub}` | Removes a subscription |
| `POST` | `/v1/apps/{id}/push/test` | Sends a test right away to the owner subscriptions, or to `{ "subscription": "<id>" }`. Returns `{ "results": [{ "id", "kind", "label", "result", "error" }] }` |

## Overview

`GET /v1/overview?app=&days=14` returns notification counts by status, the number of distinct users who saw something, and per-day `seen`, `read`, `clicked` and `dismissed` counts.

## Admin session

| Method | Path | |
|---|---|---|
| `POST` | `/v1/auth/login` | `{ "password" }` with `X-Requested-With: NotifyCenter`. Sets the `nc_session` cookie. 5 failures lock the IP out for 15 minutes |
| `POST` | `/v1/auth/logout` | |
| `GET` | `/v1/auth/session` | `{ "authenticated", "version", "passwordManaged" }` |
| `POST` | `/v1/auth/password` | `{ "current", "new" }`. Signs out every other session |

## Documentation

`GET /docs` (this reference as a page), `GET /openapi.json`, `GET /llms.txt` (a short guide for AI assistants) and `GET /llms-full.txt` (the guide with this whole reference). They need no key.

## Health

`GET /healthz` returns `{ "ok": true, "version": "…", "streams": 3 }`, or `503` when the database does not answer.
