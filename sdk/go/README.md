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

## Users, A/B tests and statistics

```go
// What you know about a user, for {{name}} in notifications and for segments; nil removes one
nc.SetProperties(ctx, "42", "", map[string]any{"name": "Sara", "plan": "pro", "trial": nil})

// An address, so pushes can go out as email too
nc.SetEmail(ctx, "42", "", "sara@example.com", notifycenter.EmailOptions{Locale: "fa"})

// An A/B test: the notification's own content is A
n, _ := nc.Publish(ctx, notifycenter.Notification{
	Title:    "20% off until Friday",
	Variants: []notifycenter.Variant{{Title: "Until Friday only: pay 20% less"}},
})
rep, _ := nc.Variants(ctx, n.ID)
if rep.Leader != nil {
	nc.PickVariant(ctx, n.ID, *rep.Leader)
}

// Segments, automations and funnels
seg, _ := nc.CreateSegment(ctx, notifycenter.Segment{
	Name: "Saw pricing, did not buy",
	Rules: notifycenter.Rules{Match: "all", Conditions: []notifycenter.Condition{
		{Type: "visited", Path: "/pricing", Days: 7},
		{Type: "didNot", Event: "purchase", Days: 7},
	}},
})
nc.Publish(ctx, notifycenter.Notification{Title: "Need help choosing a plan?", Target: notifycenter.Target{Segment: seg.ID}})

nc.CreateAutomation(ctx, notifycenter.Automation{
	Name:         "Welcome",
	Trigger:      notifycenter.Trigger{Type: "event", Event: "signup"},
	Notification: notifycenter.Message{Title: "Welcome {{name|}}", Push: true},
	Steps:        []notifycenter.Step{{DelayMinutes: 1440, Notification: notifycenter.Message{Title: "A tip for your first day"}}},
	Unless:       "purchase",
})

f, _ := nc.CreateFunnel(ctx, notifycenter.Funnel{Name: "Buying", Steps: []notifycenter.FunnelStep{
	{Type: "page", Path: "/pricing"}, {Type: "event", Event: "purchase"},
}})
report, _ := nc.FunnelReport(ctx, f.ID, 30) // report.Result.Visitors: [964 148]

weeks, _ := nc.Retention(ctx, "", 8)
// One event per value of one of its properties, e.g. practice by lang.
by, _ := nc.EventBreakdown(ctx, "", "practice", notifycenter.BreakdownOptions{By: "lang", Where: map[string]string{"collection": "b_colours"}, Days: 30})
keys, _ := nc.EventProps(ctx, "", "practice", 30)
csv, _ := nc.ExportCSV(ctx, "", "days", 30)
```

The empty string is the app, which only the admin token needs. `Email`, `DeleteEmail`, `Properties`, `DeleteAnalytics`, and `Segments`, `Segment`, `UpdateSegment`, `DeleteSegment` with their likes for automations and funnels complete the set.

For anything else in the [API](../../docs/API.md), `Do` sends a request with the client's key, retries and errors:

```go
var apps struct{ Items []struct{ ID, Name string } }
err := nc.Do(ctx, http.MethodGet, "/v1/apps", nil, &apps)
```

## Tests

```bash
go test ./...
# against a server:
NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_SECRET=sk_… NC_E2E_ADMIN=… go test ./...
```

## License

MIT © Hemin Chawroka Yekshava
