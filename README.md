# NotifyCenter

Self-hosted in-app and push notifications for all your apps: one small Go binary with an admin panel, a REST API, live updates and a drop-in web widget.

You write a notification once in the admin panel, or send it from your backend, and it shows up inside your websites and apps as a **bell inbox**, a **toast**, a **banner** or a **modal**, and if you like as a **push notification** in browsers, on Android and iOS through Firebase, and in **Telegram**. You can target it at specific users, platforms, languages, tags or app versions.

[![CI](https://github.com/iprodev/NotifyCenter/actions/workflows/ci.yml/badge.svg)](https://github.com/iprodev/NotifyCenter/actions/workflows/ci.yml)

| Admin panel | Composer on a phone (فارسی) | Widget on your site |
|---|---|---|
| ![Dashboard](docs/screenshots/admin-dashboard.png) | ![Composer](docs/screenshots/admin-mobile-fa.png) | ![Widget](docs/screenshots/widget-inbox.png) ![Modal](docs/screenshots/widget-modal.png) |

[راهنمای فارسی](docs/README.fa.md) · [API reference](docs/API.md) · SDKs: [browser](web/sdk) · [React](sdk/react) · [Flutter](sdk/flutter) · [Node.js](sdk/node) · [Python](sdk/python) · [PHP](sdk/php) · [Go](sdk/go) · [WordPress](sdk/wordpress/notifycenter)

## Features

- **Four display types.** Inbox items sit under the bell. Toasts pop up once. Banners stay at the top until closed. Modals ask for attention and can be made impossible to close, for example to force an update.
- **Display settings.** Position, size, how long it stays and a delay before it appears, for each toast, banner and modal, with defaults per app. Toasts go in any corner or centred, banners at the top or bottom, modals in the middle or as a top or bottom sheet.
- **Targeting.** Send to everyone or to a list of user IDs, and narrow by platform (`web`, `android`, `ios`, …), language, tags and an app version range.
- **Translations and RTL.** Add a translation per language, and each client gets its own language. Text direction is detected per notification, so Persian, Sorani Kurdish and Arabic display correctly next to English or Swedish.
- **Scheduling.** Start now or later, end never or at a set time (or `ttl` in seconds), and save drafts. Ended and archived notifications are cleaned up after a retention period.
- **Live delivery.** Clients get updates over Server-Sent Events. They poll with ETags when no stream is open, so unchanged inboxes cost a `304`.
- **Push notifications.** Add `"push": true` and the notification also goes out through Web Push (no setup: the server makes its own VAPID keys), Firebase Cloud Messaging (each app brings its own Firebase project) and a Telegram bot, which uses long polling and so needs no public address and keeps within Telegram's rate limits on its own. Users connect Telegram with a one-time link; you can connect your own chats and groups to get every push of an app.
- **One user, every device.** Browsers, app installs and Telegram chats are registered with the user's ID. `POST /v1/users/42/notifications` reaches user 42's inbox and all of their devices at once, with no channel per user to manage.
- **Delivery reports.** For each notification: how many devices and chats it was pushed to, per channel, how many got it, how many failed and why, and how many opened it.
- **Webhooks.** Post notifications to Discord, Slack, or your own service as signed JSON.
- **Email.** Give each app its mail server (SMTP) and sender, or one default for all, and pushed notifications also go out as email, to the users no device or chat reaches, or to everyone. Your backend gives the addresses; every email has an unsubscribe link, and opens are counted like for push.
- **Site statistics.** Turn them on for an app and the same script counts page views, visitors, visits, bounce rate, top and entry pages, sources and UTM campaigns, devices, browsers, systems, countries and your own events with values and properties, broken down by any property (practice by language, then by collection), without cookies. Signed-in users are counted by ID; everyone else by a hash that changes daily. It lives in its own database and stays fast with millions of page views.
- **Funnels, retention and export.** See how many visitors go from the home page to pricing to signup to purchase and where they drop out, how many new users come back week after week, and download any of it as CSV for a spreadsheet.
- **Conversions.** Events of users who clicked a notification are credited to it, so a notification's page shows what it brought in: "120 purchases, 3,480 in revenue, 39% of clicks". Send events from the page (`nc.event`), the Flutter app (`trackEvent`) or your server (`POST /v1/track`, `Track` in Go, `track` in PHP).
- **Personalization.** Tell the server a user's name or plan and write `Hi {{name|there}}` in a notification; segments can filter by the same properties ("plan is pro").
- **A/B tests.** Give a notification two to four versions; users are split evenly, and its page shows which version gets more clicks and conversions. One tap makes the winner the notification for everyone.
- **Segments and automations.** Save groups of users by what they did ("saw the pricing page this week but did not buy", "has not come back for 14 days") and send a notification to them. Or let an automation send it by itself: an hour after someone views the pricing page unless they buy, right after a signup, or when a user has been away for two weeks.
- **Links.** A notification can carry a `url` that opens when it is clicked, in the widget, in the browser push and as a Telegram button.
- **Several apps at once.** Publish the same notification to a list of apps or to all of them.
- **A team, safely.** Add people with a role: admins do everything, editors send and manage notifications, viewers only look. Anyone can turn on two-step sign-in with an authenticator app, and an activity log shows who changed what.
- **Backups.** The server copies its databases on a schedule while it keeps working, keeps the newest ones and can send each to S3-compatible storage (Amazon S3, Cloudflare R2, Backblaze B2, MinIO…). One command puts a backup back.
- **Per-user state and stats.** Seen, read, clicked and dismissed are tracked for each user, and the panel shows totals and a 14-day chart. The dashboard and delivery reports read counters kept as things happen, so they stay instant with millions of rows.
- **Safe content.** Bodies are plain text or a small, escaped Markdown subset, rendered on the server. Links are filtered and dangerous URL schemes are rejected.
- **Mobile-first admin panel** in English, Persian and Kurdish (Sorani), with light and dark themes. Pick an app once at the top; four tabs (Dashboard, Notifications, Analytics, Settings) show that app, and a new notification needs only a title, text and audience, with the rest folded away. It installs to your home screen, can receive the pushes itself, and has no CDN dependencies.
- **Documentation on the server.** `/docs` shows the API reference, `/openapi.json` describes it for tools, and `/llms.txt` is a short guide for AI assistants.
- **Simple to run.** A single binary with SQLite (pure Go, no CGO). There are Docker images for amd64, arm64 and armv7, a one-line installer and graceful shutdown.

## How it works

```
 your backend ──(secret key sk_…)──►  NotifyCenter  ◄──(public key pk_…)── websites & apps
 admin panel  ──(password)─────────►  SQLite + SSE  ──(live "changed")───► widget / SDK
```

Create an **app** for each project. Every app has two keys:

| Key | Where it goes | What it can do |
|-----|---------------|----------------|
| Public key `pk_…` | Websites, mobile apps | Read the inbox for a user, report seen/read/click/dismiss, subscribe to push |
| Secret key `sk_…` | Your servers only | Create, list, edit and delete that app's notifications |
| API keys `sk_…` | Your services | Like the secret key, but limited to publishing or managing, with an optional expiry, revocable one by one |

The admin panel signs in with a password. It can also use an optional `NC_ADMIN_TOKEN` for scripts.

**Signed users.** The public key is public, so on its own it would let anyone read any user's inbox. New apps therefore *require signed user IDs*: next to the user ID, clients send `userHash = HMAC-SHA256(signing secret, user ID)`, which your server computes. **Settings → Advanced** in the panel has code for PHP, Node.js, Go and Python. IDs that start with `anon-` need no hash and only see notifications meant for everyone. You can turn the requirement off for a quick test; the panel then shows a warning.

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

**Deploy from GitHub.** Add the secrets `DEPLOY_HOST`, `DEPLOY_USER` and `DEPLOY_SSH_KEY` to your fork or copy of this repository, then open **Actions → Deploy → Run workflow** (the GitHub app has this too). It runs the installer on your server over SSH and checks that the server answers. Set the variable `DEPLOY_ON_RELEASE` to `true` to deploy every release automatically. The top of [`.github/workflows/deploy.yml`](.github/workflows/deploy.yml) lists every setting.

### Binary

Download the archive for your system from [Releases](https://github.com/iprodev/NotifyCenter/releases) and run:

```bash
./notifycenter            # serves on :8080, data in ./data
```

On first start without `NC_ADMIN_PASSWORD`, a random admin password is printed once in the log. You can change it in **Settings** or with `notifycenter passwd`. If you turn on two-step sign-in and lose both your phone and the recovery codes, `notifycenter 2fa-off` on the server turns it off again.

### No domain? No problem

- Use `http://SERVER_IP:8080` directly. The session cookie is only marked `Secure` when the request came over HTTPS, so signing in over plain HTTP works.
- For HTTPS without a domain, run a Cloudflare quick tunnel next to it: `cloudflared tunnel --url http://localhost:8080`. It gives you an `https://….trycloudflare.com` address. Set `NC_TRUST_PROXY=true` so client IPs and HTTPS are detected (cloudflared runs on the same machine, so it counts as a local proxy).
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
    serviceWorker: '/nc-sw.js', // optional: offers push notifications
  });
</script>
```

For push, add a file named `nc-sw.js` at the root of your site with these two lines, because browsers only accept service workers from the site's own origin:

```js
self.NC_SERVER = 'https://YOUR-SERVER';
importScripts(self.NC_SERVER + '/sdk/push-sw.js');
```

The inbox panel then shows a **Turn on notifications** button. You can also call `nc.subscribePush()` from your own button.

The widget runs in a Shadow DOM, so your CSS and its CSS never clash. It follows the system dark mode and mirrors itself for right-to-left languages. Each app's admin page has a **test page** link that opens a ready-made demo page connected to that app, so you can try notifications without a site.

| Option | Default | |
|---|---|---|
| `key` | — | App public key (required) |
| `server` | where the script was loaded from | NotifyCenter URL |
| `user` | anonymous device ID | Your user's ID, for per-user state and targeting |
| `userHash` | — | Needed when the app requires signed users |
| `serviceWorker` | — | Path of your service worker; turns on Web Push |
| `telegram` | `false` | Show a **Get them on Telegram** button when the server has a bot |
| `locale` | `<html lang>` / browser | Content language, e.g. `fa`, `ckb`, `sv` |
| `uiLocale` | `locale` | Language of the widget's own labels (en, fa, ckb, kmr, ar, sv, de, tr, fr, es, ru, uk, zh); others use English |
| `platform` | `web` | For platform targeting |
| `version` | — | Your app version, for version targeting |
| `tags` | `[]` | For tag targeting, e.g. `['pro']` |
| `ui` | `true` | `false` for data only: no bell, no popups |
| `bell` | `true` | `true` floating, a selector or element to mount into, or `false` |
| `bellPosition` / `toastPosition` | `bottom-end` / `top-end` | `top-start`, `top-end`, `bottom-start`, `bottom-end`; toasts also `top-center`, `bottom-center` |
| `bannerContainer` | overlay at the top | Selector or element to render banners inside |
| `theme` | `auto` | `auto`, `light` or `dark` |
| `accent`, `font`, `zIndex` | | Look and stacking |
| `banners`, `toasts`, `modals` | `true` | Turn individual popup types off |
| `toastDuration` | `6000` | Milliseconds; `0` keeps toasts open |
| `analytics` | the app's setting | `false` never sends site statistics |
| `trackAnonymous` | `false` | Count signed-out visitors by device ID; set only with their consent |
| `respectDNT` | `true` | Send nothing when the visitor has Do Not Track or Global Privacy Control on |
| `hashRoutes` | `false` | Count `#/routes` as pages |
| `realtime` | `true` | Use the live stream when available |
| `strings` | | Override UI labels, e.g. `{ title: 'Updates' }` |
| `onAction(action, item)` | | Called on button clicks; return `false` to stop navigation |
| `onOpen(item)` | | Called when a notification with a `url` is clicked; return `false` to stop navigation |

A notification's own display settings (`appearance`: position, size, duration and delay, set in the panel or the API) win over `toastPosition` and `toastDuration`, and the app's defaults fill the gaps. See [Display settings](docs/API.md#display-settings).

With statistics on, `nc.event('purchase', { plan: 'pro' }, 29)` records an event with a value, and `nc.pageview('/screen')` a page view by hand. Page views are recorded on their own, including in single-page apps.

The object it returns has `items` and `unread`, plus `open()`, `close()`, `toggle()`, `refresh()`, `markRead(id)`, `markUnread(id)`, `dismiss(id)`, `markAllRead()`, `setUser(id, hash)`, `setLocale(l)`, `setTags(t)`, `setVersion(v)`, `subscribePush()`, `unsubscribePush()`, `pushState()`, `openTelegram()`, `on(event, fn)` and `destroy()`. The events are `change`, `notification` (a new one arrived), `action`, `click`, `push`, `open`, `close` and `error`. TypeScript types are at `/sdk/notifycenter.d.ts`.

In a React app, the [React wrapper](sdk/react) starts the widget with your app and gives it to components: `<NotifyCenterProvider options={{ key, server, user }}>`, a `<NotificationBell />` where the bell goes, and `useNotifications()` for a list of your own.

On WordPress, the [plugin](sdk/wordpress/notifycenter) does all of this from a settings page, signs user IDs, serves the service worker and can announce new posts.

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
    "url": "https://shop.example/orders/1042",
    "push": true,
    "actions": [{ "label": "Track", "url": "/orders/1042/track" }],
    "target": { "users": ["42"] },
    "ttl": 86400
  }'
```

The `Idempotency-Key` header makes retries safe: the same key returns the same notification instead of creating a second one.

To reach one user on every device they have, post to `/v1/users/{user}/notifications`; push is on unless you send `"push": false`. `GET /v1/notifications/{id}/deliveries` then tells you, per channel, what was delivered, what failed and why, and what was opened. With the admin token, `POST /v1/notifications/broadcast` with `"apps": ["shop", "blog"]` or `"allApps": true` publishes to several apps.

Client libraries, each one file without dependencies: [Node.js](sdk/node) (with TypeScript types; also Deno, Bun and Cloudflare Workers), [Python](sdk/python), [PHP](sdk/php) and [Go](sdk/go). Besides publishing they cover users' properties and addresses, events, A/B tests, segments, automations, funnels and exports.

```js
const nc = new NotifyCenter('https://YOUR-SERVER', process.env.NOTIFYCENTER_SECRET);
await nc.sendToUser(userId, { title: 'New order', body: `Order #${orderId} was placed`, url: orderUrl }, { idempotencyKey: `order-${orderId}` });
```

```python
nc = NotifyCenter("https://YOUR-SERVER", os.environ["NOTIFYCENTER_SECRET"])
nc.send_to_user(user_id, {"title": "New order", "body": f"Order #{order_id} was placed", "url": order_url})
```

```php
$nc = new NotifyCenter\Client('https://YOUR-SERVER', getenv('NOTIFYCENTER_SECRET'));
$nc->sendToUser($userId, 'New order', "Order #$orderId was placed", ['url' => $orderUrl]);
$nc->deliveries($notificationId)['summary']; // total, delivered, failed, pending, opened
```

```go
nc := notifycenter.New("https://YOUR-SERVER", os.Getenv("NOTIFYCENTER_SECRET"))
nc.SendToUser(ctx, userID, notifycenter.Notification{Title: "New order", Body: "Order #1042 was placed"}, notifycenter.IdempotencyKey("order-1042"))
```

## Mobile apps (Flutter, Kotlin, Swift)

The [Flutter package](sdk/flutter) has a client, a bell, an inbox and popups, and registers Firebase tokens for push with `registerPushToken(token)`. Other native apps use the same client API as the widget:

```dart
final uri = Uri.parse('https://YOUR-SERVER/v1/inbox?user=$userId&platform=android&locale=fa&version=$appVersion');
final res = await http.get(uri, headers: {'X-App-Key': 'pk_…', if (etag != null) 'If-None-Match': etag});
if (res.statusCode == 200) { etag = res.headers['etag']; inbox = jsonDecode(res.body); }

// Report what the user did
await http.post(Uri.parse('https://YOUR-SERVER/v1/inbox/events?key=pk_…'),
    body: jsonEncode({'user': userId, 'events': [{'id': id, 'type': 'read'}]}));
```

Each item has `display`, `level`, `title`, `html`, `text` (plain), `dir`, `url`, `actions`, `imageUrl`, `data` and the user's `state`. For push, send the device's FCM token to `POST /v1/push/subscriptions?key=pk_…` with `{"user": "42", "type": "fcm", "token": "…"}` and put the app's Firebase service account JSON in the admin panel under Settings → Push → Android and iOS. For live updates, open `GET /v1/stream?key=…&user=…` (Server-Sent Events) and fetch again on `changed` or `state`. Without a stream, poll every `pollAfter` seconds with `If-None-Match`. See [docs/API.md](docs/API.md).

## Configuration

Every setting is a flag (`notifycenter serve -h`) or an environment variable:

| Variable | Default | |
|---|---|---|
| `NC_ADDR` | `:8080` | Listen address |
| `NC_DATA_DIR` | `./data` | Where `notifycenter.db` lives |
| `NC_ADMIN_PASSWORD` | random, printed once | Admin password. When set, it is applied at every start and can't be changed in the panel |
| `NC_ADMIN_TOKEN` | — | Optional bearer token with full API access (16+ characters). Only an environment variable, so it never shows in the process list |
| `NC_ADMIN_TOKEN_FILE` | — | Read the admin token from a file instead, such as a Docker secret |
| `NC_TRUST_PROXY` | `false` | Which proxies may report the client's IP and HTTPS: `true` for a proxy on this machine or a private network (nginx, Caddy, cloudflared, Docker), `cloudflare` for Cloudflare's servers connecting directly, or IPs and CIDRs, comma separated. Requests from anyone else are taken at face value |
| `NC_PROXY_HEADER` | `X-Forwarded-For` | Where the trusted proxy puts the client IP: `X-Forwarded-For` (read from the right), `X-Real-IP` or `CF-Connecting-IP` |
| `NC_RETENTION_DAYS` | `90` | Delete notifications this long after they end or are archived; `0` keeps them |
| `NC_PERSONAL_DAYS` | `180` | Delete notifications for specific users this long after they start, so inboxes do not grow forever. One whose end is still ahead is kept; `0` keeps them all |
| `NC_DELIVERY_DAYS` | `30` | Keep the per-device delivery log this long; the totals stay in the stats; `0` keeps it |
| `NC_ANALYTICS_DAYS` | `90` | Keep raw page views and events this long; daily totals stay for two years; `0` keeps them |
| `NC_AUDIT_DAYS` | `365` | Keep the panel's activity log this long; `0` keeps it |
| `NC_BACKUP_DIR` | `backups` in the data directory | Where backups are written. The schedule and the storage are set in the panel |
| `NC_POLL_INTERVAL` | `60s` | How often clients without a live stream poll |
| `NC_SESSION_TTL` | `168h` | Admin session lifetime |
| `NC_MAX_STREAMS` | `5000` | Maximum open live streams |
| `NC_STREAMS_PER_IP` | `20` | Live streams per client address; clients beyond it poll. Raise it for a class or office on one Wi-Fi |
| `NC_REGISTRATIONS_PER_MINUTE` | `20` | Push registrations and Telegram links per client address and minute (bursts of half that, at least 10) |
| `NC_CLIENT_REQUESTS_PER_MINUTE` | `240` | Other client API requests per client address and minute (bursts of half that, at least 120) |
| `NC_TLS_CERT`, `NC_TLS_KEY` | — | Serve HTTPS directly |
| `NC_TELEGRAM_BOT_TOKEN` | — | Telegram bot for push. Can also be set in the panel |
| `NC_SMTP_HOST`, `NC_SMTP_PORT`, `NC_SMTP_SECURITY` | —, `587`, — | Default mail server for notifications by email, for apps without one of their own (set per app in the panel). Security is `tls`, `starttls` or `none`; empty uses TLS on port 465 and STARTTLS elsewhere. Can also be set in the panel |
| `NC_SMTP_USERNAME`, `NC_SMTP_PASSWORD` (or `NC_SMTP_PASSWORD_FILE`) | — | Its sign-in |
| `NC_SMTP_FROM`, `NC_SMTP_FROM_NAME` | — | The address emails are sent from (required with `NC_SMTP_HOST`), and the sender name; the app's name when empty |
| `NC_WEBPUSH_CONTACT` | the project page | `mailto:` or `https://` contact that Web Push services see |
| `NC_PUSH_ALLOWED_HOSTS` | — | Extra Web Push service hosts to accept, comma separated |
| `NC_PUBLIC_URL` | learned from the first admin sign-in over public HTTPS | The server's public address, for links in Telegram, webhooks and emails that count opens, and for the unsubscribe link in emails. Can also be set in the panel |
| `NC_LOG_LEVEL`, `NC_LOG_FORMAT` | `info`, `text` | `debug`…`error`; `text` or `json` |

### Backups

In **Settings → Backups** you can make a backup now, turn on a schedule (every hour up to every week), choose how many backups stay, and download or delete them. A backup is one `notifycenter-YYYYMMDD-HHMMSS.tar.gz` file with both databases: notifications, users, settings, keys and statistics. The server keeps working while one is made. Because it holds every key and password hash, only the owner and admins can reach backups, and each download is written to the activity log.

To survive the loss of the server, add **S3-compatible storage** on the same page (Amazon S3, Cloudflare R2, Backblaze B2, MinIO and the like): the service's address, a bucket and a key that may write to it. The server tries it with a small file before saving, then sends every backup there and keeps the same number of copies as on the server.

From a shell, `notifycenter backup [folder]` writes one right away, also while the server runs.

To put a backup back, stop the server, run `notifycenter restore <file>` and start it again. The databases that were there are kept beside the restored ones with `.before-restore-…` added to their names, and a file that is damaged or not a backup changes nothing. It refuses while a server still has the data open.

```bash
# systemd (the one-line installer)
sudo systemctl stop notifycenter
sudo -u notifycenter notifycenter restore -data /var/lib/notifycenter /var/lib/notifycenter/backups/notifycenter-20261207-030000.tar.gz
sudo systemctl start notifycenter

# Docker
docker stop notifycenter
docker run --rm -v notifycenter-data:/data ghcr.io/iprodev/notifycenter:latest restore /data/backups/notifycenter-20261207-030000.tar.gz
docker start notifycenter
```

A backup made by a newer NotifyCenter needs that version or a later one to open.

## Security

- Secret keys, API keys and session tokens are stored only as SHA-256 hashes. The admin password uses PBKDF2-SHA256 with 600,000 iterations.
- Sign-in locks an IP out for 15 minutes after 5 failures, and every API has per-IP rate limits. IPv6 clients are counted per /64. Proxy headers are only believed from the proxies in `NC_TRUST_PROXY`, and `X-Forwarded-For` is read from the right, so a client cannot pick its own address.
- The admin session cookie is `HttpOnly` and `SameSite=Strict`. Changes made with it also need an `X-Requested-With` header, which blocks cross-site requests. The panel is served with a strict Content Security Policy and cannot be framed.
- Panel members have roles (admin, editor, viewer), and any account can add **two-step sign-in** (TOTP, with one-time recovery codes; a code works once). What panel users and the admin token change is written to an **activity log** with who, what and from which address.
- An app's **allowed websites** setting limits which origins can use its public key in browsers.
- The live stream only says *that* something changed, never *what*. Content is fetched with the app key.
- With signed users (the default for new apps), a public key alone cannot read another user's inbox or subscribe them to push.
- A user keeps at most 10 devices of each kind; a new one replaces the one refreshed longest ago. One address can register 20 devices a minute.
- The database holds every secret (Firebase keys, the bot token, signing secrets), so it is created readable by its owner only (`0600`, in a `0700` directory). The systemd service runs with `UMask=0077`.
- Outgoing requests (Web Push, Firebase, Telegram, webhooks) cannot reach link-local addresses such as the cloud metadata service at `169.254.169.254`.
- Web Push payloads are end-to-end encrypted (RFC 8291), and subscriptions are only accepted for known push services. Firebase private keys are never returned by the API.

## Development

```bash
go test ./...                 # unit and HTTP tests
go run ./cmd/notifycenter     # http://localhost:8080/admin/
```

`docs/openapi.json` is generated by `python3 docs/openapi.py docs/openapi.json`; a test checks that every route is in it.

The admin panel (`web/admin`) and the SDK (`web/sdk`) are plain JavaScript with no build step. They are embedded into the binary. Releases are built by GitHub Actions: open **Actions → Release → Run workflow** and enter a version. This publishes binaries for Linux, macOS, Windows and FreeBSD, and a multi-arch image to `ghcr.io/iprodev/notifycenter`.

## License

[MIT](LICENSE) © Hemin Chawroka Yekshava. The admin panel bundles the [Vazirmatn](https://github.com/rastikerdar/vazirmatn) font under the SIL Open Font License.
