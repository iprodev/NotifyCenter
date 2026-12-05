# NotifyCenter API

All endpoints are under `/v1` and use JSON. Times are RFC 3339 strings in UTC, such as `2026-01-31T09:00:00Z`.

- [Authentication](#authentication)
- [Errors](#errors)
- [Client API](#client-api): inbox, events, read-all, live stream
- [Notifications](#notifications): create, list, get, update, archive, delete, preview
- [Apps](#apps)
- [Overview](#overview)
- [Admin session](#admin-session)

## Authentication

| Caller | Credential | Scope |
|---|---|---|
| Websites, mobile apps | Public key in `X-App-Key: pk_…` or `?key=pk_…` | Client API for that app |
| Your backend | `Authorization: Bearer sk_…` | Notifications of that app |
| Scripts | `Authorization: Bearer <NC_ADMIN_TOKEN>` | Everything |
| Admin panel | `nc_session` cookie + `X-Requested-With: NotifyCenter` on changes | Everything |

The client API sends CORS headers. If an app has **allowed origins**, browsers on other origins get `403 origin_not_allowed`. Requests without an `Origin` header, which is how native apps call it, are not affected.

Rate limits are per IP: 240 requests a minute for the client API (bursts up to 120) and 600 a minute for the management API. Over the limit, the response is `429` with a `Retry-After` header.

## Errors

```json
{ "error": { "code": "invalid_input", "message": "Some fields are invalid.",
  "fields": [{ "field": "title", "message": "is required" }] } }
```

| Status | Codes |
|---|---|
| 400 | `bad_json` (with unknown field names), `invalid_query`, `invalid_event`, `invalid_user` |
| 401 | `missing_key`, `invalid_key`, `unauthorized`, `wrong_password` |
| 403 | `forbidden`, `origin_not_allowed`, `csrf` |
| 404 | `not_found` |
| 409 | `conflict`, `password_managed` |
| 422 | `invalid_input` with `fields` |
| 429 | `rate_limited`, `locked` |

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
| `inbox` | always, in the list | Mark `read` when opened |
| `toast` | `state.seen` is false | Mark `seen` when shown; listed in the inbox if `inbox` is true |
| `banner` | `state.dismissed` is false | Close button only when `dismissible` |
| `modal` | not dismissed, and not clicked when dismissible | Non-dismissible modals stay until they end |

### `POST /v1/inbox/events`

```json
{ "user": "42", "events": [{ "id": "01M93…", "type": "read" }] }
```

`type` is `seen`, `read`, `click`, `dismiss` or `unread`. Reading, clicking and dismissing also count as seen, and clicking counts as read. Each timestamp keeps its first value. For a single event, send `{ "user", "id", "type" }`. You can send up to 100 events per request. The response is `{ "applied": n }`.

This endpoint accepts any `Content-Type`. Browsers can send `text/plain` and skip the CORS preflight.

### `POST /v1/inbox/read-all`

The body has the same context as the inbox query: `{ "user": "42", "platform": "web", "locale": "fa", "version": "", "tags": [] }`. It marks every visible inbox notification as read. The response is `{ "updated": n }`.

### `GET /v1/stream?key=pk_…&user=42`

A Server-Sent Events stream. It never contains notification content.

| Event | Meaning |
|---|---|
| `ready` | Connected; `data: {"pollAfter": 60}` |
| `changed` | A notification of the app was published, changed, started or ended. Fetch the inbox again |
| `state` | This user's state changed on another device. Fetch the inbox again |

A comment line is sent every 25 seconds to keep proxies from closing the connection. A server allows 20 streams per IP.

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

Read-only fields: `id`, `status` (`draft`, `scheduled`, `active`, `expired` or `archived`), `archivedAt`, `createdAt`, `updatedAt` and `stats` (`seen`, `read`, `clicked`, `dismissed`, counted in unique users).

Unknown fields are rejected, so a typo such as `"titel"` returns `400` instead of being ignored.

### `POST /v1/notifications`

Creates a notification and returns `201` with it. With an `Idempotency-Key` header (up to 200 characters), a repeated request returns the existing notification with `200` and `Idempotent-Replayed: true`.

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
| `PATCH` | `/v1/apps/{id}` | `{ "name", "allowedOrigins": ["https://shop.example"] }` |
| `POST` | `/v1/apps/{id}/rotate-secret` | New secret key (returned once); the old one stops working |
| `POST` | `/v1/apps/{id}/rotate-public-key` | New public key; clients need updating |
| `DELETE` | `/v1/apps/{id}` | Deletes the app, its notifications and stats |

App IDs are 1–40 lowercase letters, digits and dashes.

## Overview

`GET /v1/overview?app=&days=14` returns notification counts by status, the number of distinct users who saw something, and per-day `seen`, `read`, `clicked` and `dismissed` counts.

## Admin session

| Method | Path | |
|---|---|---|
| `POST` | `/v1/auth/login` | `{ "password" }` with `X-Requested-With: NotifyCenter`. Sets the `nc_session` cookie. 5 failures lock the IP out for 15 minutes |
| `POST` | `/v1/auth/logout` | |
| `GET` | `/v1/auth/session` | `{ "authenticated", "version", "passwordManaged" }` |
| `POST` | `/v1/auth/password` | `{ "current", "new" }`. Signs out every other session |

## Health

`GET /healthz` returns `{ "ok": true, "version": "…", "streams": 3 }`, or `503` when the database does not answer.
