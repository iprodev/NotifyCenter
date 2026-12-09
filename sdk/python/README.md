# NotifyCenter for Python

A client for the management API of [NotifyCenter](https://github.com/iprodev/NotifyCenter): publish and manage notifications from your backend, send to one user on all of their devices, record events, and work with segments, automations, funnels and reports.

One file that needs only the standard library, for Python 3.9 or newer.

## Install

Copy [`notifycenter.py`](notifycenter.py) into your project, or install it from this repository:

```bash
pip install "git+https://github.com/iprodev/NotifyCenter#subdirectory=sdk/python"
```

## Use

```python
import os
from notifycenter import NotifyCenter

nc = NotifyCenter("https://notify.example.com", os.environ["NOTIFYCENTER_SECRET"])

# One user: their inbox and, as a push, every browser, phone, chat and address they have
nc.send_to_user(user.id, {
    "title": "Your order shipped",
    "body": "Order **#1042** arrives on Friday.",
    "format": "markdown",
    "url": "https://shop.example/orders/1042",
}, idempotency_key="order-1042-shipped")

# Several users, or everyone using the app
nc.send([42, 43], "New invoice", "Your invoice for December is ready.", {"display": "toast"})
nc.publish({"display": "banner", "level": "warning", "title": "Maintenance tonight at 23:00", "ttl": 6 * 3600})
```

The key is an app's secret key, a scoped API key (`sk_…`) or the admin token. With the admin token, say which app: `NotifyCenter(server, token, app="shop")`.

With an `idempotency_key`, a repeated call returns the first notification instead of making a second one, so a retried job does not notify twice.

### Notifications

```python
n = nc.publish({"title": "Hi {{name|there}}", "push": True, "target": {"users": ["42"], "platforms": ["web"]}})
nc.get(n["id"])                                    # with its stats
nc.update(n["id"], {"title": "Hello", "endsAt": None})
nc.archive(n["id"]); nc.unarchive(n["id"]); nc.delete(n["id"])

page = nc.list(status="active", q="order", limit=50)   # {"items": [...], "nextCursor": "…"}
for item in nc.all(status="active"):                   # every page
    ...

nc.deliveries(n["id"], status="failed")            # per device: what arrived, what failed and why
nc.conversions(n["id"])                            # what it brought in
nc.preview({"title": "Hi {{name|there}}"}, locale="fa", user=42)
```

An **A/B test** is a notification with `variants`:

```python
test = nc.publish({"title": "20% off until Friday", "url": "/pricing", "variants": [{"title": "Until Friday only: pay 20% less"}]})
report = nc.variants(test["id"])                   # report["leader"] is None while it is too early
if report["leader"] is not None:
    nc.pick_variant(test["id"], report["leader"])
```

### Users

```python
nc.set_properties(42, {"name": "Sara", "plan": "pro", "trial": None})   # for {{name}} and segments; None removes
nc.properties(42)
nc.set_email(42, "sara@example.com", locale="fa")                        # pushes can go out as email too
nc.devices(42)                                                           # browsers, app installs, chats, address
nc.delete_devices(42); nc.delete_analytics(42)                           # when the account is deleted
```

For apps that require signed users, give the browser a hash of the user's ID:

```python
from notifycenter import user_hash
hash = user_hash(os.environ["NOTIFYCENTER_SIGNING_SECRET"], user.id)
```

### Events and statistics

```python
nc.track(42, "purchase", {"plan": "pro"}, 29)       # counts as a conversion of the notification they clicked
nc.track_events(42, [{"name": "signup"}, {"name": "purchase", "value": 29}])

nc.analytics(days=30)
nc.retention(weeks=8)
# One event per value of one of its properties, e.g. practice by lang.
nc.event_breakdown("practice", by="lang", where={"collection": "b_colours"}, days=30)
nc.event_props("practice")
csv_text = nc.export_csv("days", days=30)           # or notifications, page, source, country, event, …
```

### Segments, automations and funnels

Each has `list`, `create`, `get`, `update` and `delete`; segments and funnels also have `preview` for something that is not saved yet.

```python
buyers = nc.segments.create({
    "name": "Saw pricing, did not buy",
    "rules": {"match": "all", "conditions": [
        {"type": "visited", "path": "/pricing", "days": 7},
        {"type": "didNot", "event": "purchase", "days": 7},
    ]},
})
nc.publish({"title": "Need help choosing a plan?", "target": {"segment": buyers["id"]}})

nc.automations.create({
    "name": "Welcome",
    "trigger": {"type": "event", "event": "signup"},
    "notification": {"title": "Welcome {{name|}}", "push": True},
    "steps": [{"delayMinutes": 1440, "notification": {"title": "A tip for your first day"}}],
    "unless": "purchase",
})

funnel = nc.funnels.create({"name": "Buying", "steps": [{"type": "page", "path": "/pricing"}, {"type": "event", "event": "purchase"}]})
nc.funnels.get(funnel["id"], days=30)["result"]["visitors"]   # [964, 148]
```

### Anything else

`nc.request(method, path, query=…, body=…)` calls the API directly, for example `nc.request("GET", "/v1/apps")` with the admin token. The [API reference](../../docs/API.md) lists everything.

## Errors, timeouts and retries

A failed call raises `NotifyCenterError` with `status`, `code`, `message` and, for invalid input, `fields`:

```python
from notifycenter import NotifyCenterError

try:
    nc.get(id)
except NotifyCenterError as e:
    if not e.not_found:
        raise
```

`status` is `0` when the server was not reached (`code` is `network` or `timeout`). A request waits 10 seconds (`timeout`) and is tried up to two more times (`retries`) after a network error or a 429, 502, 503 or 504. A `POST` that creates something is only tried again when it has an `idempotency_key`. Proxies set in the environment (`HTTPS_PROXY`) are used.

A client can be shared between threads.

## Tests

```bash
python -m unittest discover -s tests                 # the client against a small server of its own
NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_ADMIN=<admin token> python -m unittest discover -s tests   # and against a server
```
