# NotifyCenter

Self-hosted in-app notifications for all your apps: one small Go binary with an admin panel, a REST API, live updates and a drop-in web widget.

You write a notification once in the admin panel, or send it from your backend, and it shows up inside your websites and apps as a **bell inbox**, a **toast**, a **banner** or a **modal**. You can target it at specific users, platforms, languages, tags or app versions.

[![CI](https://github.com/iprodev/NotifyCenter/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/NotifyCenter/actions/workflows/ci.yml)

| Admin panel | Composer on a phone (فارسی) | Widget on your site |
|---|---|---|
| ![Dashboard](docs/screenshots/admin-dashboard.png) | ![Composer](docs/screenshots/admin-mobile-fa.png) | ![Widget](docs/screenshots/widget-inbox.png) ![Modal](docs/screenshots/widget-modal.png) |

[راهنمای فارسی](docs/README.fa.md) · [API reference](docs/API.md)

## Features

- **Four display types.** Inbox items sit under the bell. Toasts pop up once. Banners stay at the top until closed. Modals ask for attention and can be made impossible to close, for example to force an update.
- **Targeting.** Send to everyone or to a list of user IDs, and narrow by platform (`web`, `android`, `ios`, …), language, tags and an app version range.
- **Translations and RTL.** Add a translation per language, and each client gets its own language. Text direction is detected per notification, so Persian, Sorani Kurdish and Arabic display correctly next to English or Swedish.
- **Scheduling.** Start now or later, end never or at a set time (or `ttl` in seconds), and save drafts. Ended and archived notifications are cleaned up after a retention period.
- **Live delivery.** Clients get updates over Server-Sent Events. They poll with ETags when no stream is open, so unchanged inboxes cost a `304`.
- **Per-user state and stats.** Seen, read, clicked and dismissed are tracked for each user, and the panel shows totals and a 14-day chart.
- **Safe content.** Bodies are plain text or a small, escaped Markdown subset, rendered on the server. Links are filtered and dangerous URL schemes are rejected.
- **Mobile-first admin panel** in English and Persian, with light and dark themes. It installs to your home screen and has no CDN dependencies.
- **Simple to run.** A single binary with SQLite (pure Go, no CGO). There are Docker images for amd64, arm64 and armv7, a one-line installer and graceful shutdown.

## How it works

```
 your backend ──(secret key sk_…)──►  NotifyCenter  ◄──(public key pk_…)── websites & apps
 admin panel  ──(password)─────────►  SQLite + SSE  ──(live "changed")───► widget / SDK
```

Create an **app** for each project. Every app has two keys:

| Key | Where it goes | What it can do |
|-----|---------------|----------------|
| Public key `pk_…` | Websites, mobile apps | Read the inbox for a user, report seen/read/click/dismiss |
| Secret key `sk_…` | Your servers only | Create, list, edit and delete that app's notifications |

The admin panel signs in with a password. It can also use an optional `NC_ADMIN_TOKEN` for scripts.

## Run it

### Docker

```bash
docker run -d --name notifycenter -p 8080:8080 \
  -e NC_ADMIN_PASSWORD='a-long-password' \
  -v notifycenter-data:/data \
  ghcr.io/iprodev/notifycenter:latest
```

Open `http://SERVER_IP:8080/admin/`. A [`docker-compose.yml`](docker-compose.yml) is included too.

### Linux server (systemd), one line

```bash
curl -fsSL https://raw.githubusercontent.com/iprodev/NotifyCenter/main/scripts/install.sh | sudo bash
```

This line installs the latest release as a hardened systemd service and prints the admin URL and a generated password. Running it again upgrades in place. It works from a phone SSH app such as Termius or JuiceSSH.

### Binary

Download the archive for your system from [Releases](https://github.com/iprodev/NotifyCenter/releases) and run:

```bash
./notifycenter            # serves on :8080, data in ./data
```

On first start without `NC_ADMIN_PASSWORD`, a random admin password is printed once in the log. You can change it in **Settings** or with `notifycenter passwd`.

### No domain? No problem

- Use `http://SERVER_IP:8080` directly. The session cookie is only marked `Secure` when the request came over HTTPS, so signing in over plain HTTP works.
- For HTTPS without a domain, run a Cloudflare quick tunnel next to it: `cloudflared tunnel --url http://localhost:8080`. It gives you an `https://….trycloudflare.com` address. Set `NC_TRUST_PROXY=true` so client IPs and HTTPS are detected.
- With a domain later, put Caddy or nginx in front, or set `NC_TLS_CERT` and `NC_TLS_KEY`.

## Show notifications on a website

```html
<script src="https://YOUR-SERVER/sdk/notifycenter.js"></script>
<script>
  const nc = NotifyCenter.init({
    key: 'pk_…',            // the app's public key
    user: currentUser.id,   // optional; an anonymous device ID is used otherwise
    locale: 'fa',           // optional; defaults to <html lang> or the browser
    bell: '#bell',          // put the bell inside #bell; true = floating button
  });
</script>
```

The widget runs in a Shadow DOM, so your CSS and its CSS never clash. It follows the system dark mode and mirrors itself for right-to-left languages. Each app's admin page has a **test page** link that opens a ready-made demo page connected to that app, so you can try notifications without a site.

| Option | Default | |
|---|---|---|
| `key` | — | App public key (required) |
| `server` | where the script was loaded from | NotifyCenter URL |
| `user` | anonymous device ID | Your user's ID, for per-user state and targeting |
| `locale` | `<html lang>` / browser | Content language, e.g. `fa`, `ckb`, `sv` |
| `uiLocale` | `locale` | Language of the widget's own labels (en, fa, ckb, kmr, ar, sv, de, tr) |
| `platform` | `web` | For platform targeting |
| `version` | — | Your app version, for version targeting |
| `tags` | `[]` | For tag targeting, e.g. `['pro']` |
| `ui` | `true` | `false` for data only: no bell, no popups |
| `bell` | `true` | `true` floating, a selector or element to mount into, or `false` |
| `bellPosition` / `toastPosition` | `bottom-end` / `top-end` | `top-start`, `top-end`, `bottom-start`, `bottom-end` |
| `bannerContainer` | overlay at the top | Selector or element to render banners inside |
| `theme` | `auto` | `auto`, `light` or `dark` |
| `accent`, `font`, `zIndex` | | Look and stacking |
| `banners`, `toasts`, `modals` | `true` | Turn individual popup types off |
| `toastDuration` | `6000` | Milliseconds; `0` keeps toasts open. A notification can override it with `data.duration` |
| `realtime` | `true` | Use the live stream when available |
| `strings` | | Override UI labels, e.g. `{ title: 'Updates' }` |
| `onAction(action, item)` | | Called on button clicks; return `false` to stop navigation |

The object it returns has `items` and `unread`, plus `open()`, `close()`, `toggle()`, `refresh()`, `markRead(id)`, `markUnread(id)`, `dismiss(id)`, `markAllRead()`, `setUser(id)`, `setLocale(l)`, `setTags(t)`, `setVersion(v)`, `on(event, fn)` and `destroy()`. The events are `change`, `notification` (a new one arrived), `action`, `open`, `close` and `error`.

## Send notifications from your backend

```bash
curl -X POST https://YOUR-SERVER/v1/notifications \
  -H "Authorization: Bearer $NOTIFYCENTER_SECRET" \
  -H "Idempotency-Key: order-1042" \
  -d '{
    "display": "toast",
    "level": "success",
    "title": "Order received",
    "body": "Order **#1042** is on its way.",
    "format": "markdown",
    "translations": { "fa": { "title": "سفارش دریافت شد", "body": "سفارش **۱۰۴۲** در راه است." } },
    "actions": [{ "label": "Track", "url": "/orders/1042" }],
    "target": { "users": ["42"] },
    "ttl": 86400
  }'
```

PHP:

```php
$ch = curl_init('https://YOUR-SERVER/v1/notifications');
curl_setopt_array($ch, [
    CURLOPT_POST => true,
    CURLOPT_RETURNTRANSFER => true,
    CURLOPT_HTTPHEADER => ['Authorization: Bearer ' . getenv('NOTIFYCENTER_SECRET'), 'Content-Type: application/json'],
    CURLOPT_POSTFIELDS => json_encode(['title' => 'New order', 'target' => ['users' => [(string) $userId]]]),
]);
$notification = json_decode(curl_exec($ch), true);
```

The `Idempotency-Key` header makes retries safe: the same key returns the same notification instead of creating a second one.

## Mobile apps (Flutter, Kotlin, Swift)

Native apps use the same client API as the widget:

```dart
final uri = Uri.parse('https://YOUR-SERVER/v1/inbox?user=$userId&platform=android&locale=fa&version=$appVersion');
final res = await http.get(uri, headers: {'X-App-Key': 'pk_…', if (etag != null) 'If-None-Match': etag});
if (res.statusCode == 200) { etag = res.headers['etag']; inbox = jsonDecode(res.body); }

// Report what the user did
await http.post(Uri.parse('https://YOUR-SERVER/v1/inbox/events?key=pk_…'),
    body: jsonEncode({'user': userId, 'events': [{'id': id, 'type': 'read'}]}));
```

Each item has `display`, `level`, `title`, `html`, `text` (plain), `dir`, `actions`, `imageUrl`, `data` and the user's `state`. For live updates, open `GET /v1/stream?key=…&user=…` (Server-Sent Events) and fetch again on `changed` or `state`. Without a stream, poll every `pollAfter` seconds with `If-None-Match`. See [docs/API.md](docs/API.md).

## Configuration

Every setting is a flag (`notifycenter serve -h`) or an environment variable:

| Variable | Default | |
|---|---|---|
| `NC_ADDR` | `:8080` | Listen address |
| `NC_DATA_DIR` | `./data` | Where `notifycenter.db` lives |
| `NC_ADMIN_PASSWORD` | random, printed once | Admin password. When set, it is applied at every start and can't be changed in the panel |
| `NC_ADMIN_TOKEN` | — | Optional bearer token with full API access (16+ characters) |
| `NC_TRUST_PROXY` | `false` | Trust `X-Forwarded-For`, `CF-Connecting-IP` and `X-Forwarded-Proto` |
| `NC_RETENTION_DAYS` | `90` | Delete notifications this long after they end or are archived; `0` keeps them |
| `NC_POLL_INTERVAL` | `60s` | How often clients without a live stream poll |
| `NC_SESSION_TTL` | `168h` | Admin session lifetime |
| `NC_MAX_STREAMS` | `5000` | Maximum open live streams (20 per IP) |
| `NC_TLS_CERT`, `NC_TLS_KEY` | — | Serve HTTPS directly |
| `NC_LOG_LEVEL`, `NC_LOG_FORMAT` | `info`, `text` | `debug`…`error`; `text` or `json` |

Back up by copying `notifycenter.db` (stop the service first, or use `sqlite3 notifycenter.db ".backup copy.db"`).

## Security

- Secret keys and session tokens are stored only as SHA-256 hashes. The admin password uses PBKDF2-SHA256 with 600,000 iterations.
- Sign-in locks an IP out for 15 minutes after 5 failures, and every API has per-IP rate limits.
- The admin session cookie is `HttpOnly` and `SameSite=Strict`. Changes made with it also need an `X-Requested-With` header, which blocks cross-site requests. The panel is served with a strict Content Security Policy and cannot be framed.
- An app's **allowed websites** setting limits which origins can use its public key in browsers.
- The live stream only says *that* something changed, never *what*. Content is fetched with the app key.

## Development

```bash
go test ./...                 # unit and HTTP tests
go run ./cmd/notifycenter     # http://localhost:8080/admin/
```

The admin panel (`web/admin`) and the SDK (`web/sdk`) are plain JavaScript with no build step. They are embedded into the binary. Releases are built by GitHub Actions: open **Actions → Release → Run workflow** and enter a version. This publishes binaries for Linux, macOS, Windows and FreeBSD, and a multi-arch image to `ghcr.io/iprodev/notifycenter`.

## License

[MIT](LICENSE) © Hemin Chawroka Yekshava. The admin panel bundles the [Vazirmatn](https://github.com/rastikerdar/vazirmatn) font under the SIL Open Font License.
