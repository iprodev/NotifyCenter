# NotifyCenter for Go

Go client for the management API of [NotifyCenter](https://github.com/iprodev/NotifyCenter): publish, list, update, archive and delete notifications from your Go services. No dependencies outside the standard library.

## Install

```bash
go get github.com/iprodev/notifycenter/sdk/go@main
```

```go
import notifycenter "github.com/iprodev/notifycenter/sdk/go"
```

## Use

```go
nc := notifycenter.New("https://notify.example.com", os.Getenv("NOTIFYCENTER_SECRET"))

n, err := nc.Publish(ctx, notifycenter.Notification{
	Display: notifycenter.DisplayToast,
	Level:   notifycenter.LevelSuccess,
	Title:   "Your order shipped",
	Body:    "Order **#1042** arrives on Friday.",
	Format:  "markdown",
	URL:     "https://shop.example/orders/1042", // opens on click
	Push:    true,                               // also as a push notification
	Translations: map[string]notifycenter.Translation{
		"fa": {Title: "سفارش شما ارسال شد"},
	},
	Target: notifycenter.Target{Users: []string{"42"}},
}, notifycenter.IdempotencyKey("order-1042-shipped"))
```

The key is the app's secret key (`sk_…`), a scoped API key of the app, or the admin token. With the admin token, set `App` on each notification.

| Method | |
|---|---|
| `Publish(ctx, n, opts...)` | Create a notification. `IdempotencyKey(k)` makes it safe to retry |
| `Send(ctx, users, title, body, opts...)` | Shortcut for users |
| `Broadcast(ctx, apps, n, opts...)` | The same notification in several apps, or all apps when `apps` is empty. Admin token only |
| `SendToUser(ctx, user, n, opts...)` | To one user's inbox and, as a push, to every browser, phone and Telegram chat they registered. `SendToUserNoPush` for the inbox only |
| `Devices(ctx, user, app)`, `DeleteDevices(ctx, user, app)` | A user's devices, for example to remove them when the account is deleted. `app` only with the admin token |
| `Deliveries(ctx, id, DeliveryOptions{…})` | Delivery report: totals and per channel (`webpush`, `fcm`, `telegram`, `webhook`) of delivered, failed, pending and opened, and each delivery with its error |
| `Get(ctx, id)` | One notification with its stats |
| `List(ctx, ListOptions{…})`, `All(ctx, o, fn)` | Newest first, filtered by app, status or text |
| `Update(ctx, id, map[string]any{…})` | Change some fields |
| `Archive`, `Unarchive`, `Delete` | |

Errors from the API are `*notifycenter.Error` with `Status`, `Code`, `Message` and `Fields`. `IsNotFound(err)` checks for 404. Reads, updates and idempotent publishes are retried after network errors, 429 and 502–504 (`WithRetries`).

## Signed users

When the app requires signed users, give each browser or app a hash next to the user ID:

```go
hash := notifycenter.UserHash(os.Getenv("NOTIFYCENTER_SIGNING_SECRET"), userID)
```

## Tests

```bash
go test ./...
# against a server:
NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_SECRET=sk_… NC_E2E_ADMIN=… go test ./...
```

## License

MIT © Hemin Chawroka Yekshava
