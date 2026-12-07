# Generates docs/openapi.json, the OpenAPI description served at /openapi.json.
# Edit this file, then run:  python3 docs/openapi.py docs/openapi.json
import json, sys

def ref(name): return {"$ref": f"#/components/schemas/{name}"}
def arr(x): return {"type": "array", "items": x}
S = lambda **kw: {"type": "string", **kw}
B = {"type": "boolean"}
I = lambda **kw: {"type": "integer", **kw}
T = {"type": "string", "format": "date-time"}
TN = {"type": ["string", "null"], "format": "date-time"}
def obj(props, required=None, extra=False, desc=None):
    o = {"type": "object", "properties": props}
    if required: o["required"] = required
    if not extra: o["additionalProperties"] = False
    if desc: o["description"] = desc
    return o

schemas = {
 "Error": obj({"error": obj({"code": S(), "message": S(), "fields": arr(ref("FieldError"))}, ["code", "message"])}, ["error"]),
 "FieldError": obj({"field": S(), "message": S()}, ["field", "message"]),
 "Action": obj({"id": S(), "label": S(maxLength=60), "url": S(description="https://…, /path, mailto:, tel: or an app deep link")}, ["label"]),
 "Translation": obj({"title": S(), "body": S(), "actions": arr(S(description="Button label, in the order of actions"))}),
 "Variant": obj({"title": S(maxLength=200), "body": S(maxLength=5000), "url": S(), "imageUrl": S(format="uri"),
                 "translations": {"type": "object", "additionalProperties": ref("Translation"), "description": "Title and body per language"}},
                desc="Another content of an A/B test. Empty fields keep the notification's own"),
 "VariantResult": obj({"variant": I(description="0 is the notification's own content"), "name": S(description="A, B, C or D"),
                       "title": S(), "body": S(), "url": S(), "stats": ref("Stats"), "clickRate": {"type": "number"},
                       "conversions": I(), "amount": {"type": "number"}, "conversionRate": {"type": "number"},
                       "events": arr(obj({"name": S(), "count": I(), "amount": {"type": "number"}}))}),
 "Target": obj({"users": arr(S()), "platforms": arr(S(examples=["web", "android", "ios"])), "locales": arr(S()), "tags": arr(S()),
                "minVersion": S(), "maxVersion": S(), "segment": S(description="Send to a saved segment instead of users"),
                "segmentUsers": I(description="Read only: how many users the segment had")}, desc="Empty fields do not restrict."),
 "Stats": obj({"seen": I(), "read": I(), "clicked": I(), "dismissed": I(), "pushSent": I(), "pushFailed": I(), "pushOpened": I()}),
 "DeliveryCounts": obj({"total": I(), "pending": I(), "delivered": I(), "failed": I(), "opened": I()}),
 "Delivery": obj({"id": I(), "notification": S(), "app": S(), "subscription": S(), "kind": S(enum=["webpush", "fcm", "telegram", "webhook"]),
                  "user": S(), "owner": B, "label": S(), "platform": S(), "status": S(enum=["pending", "delivered", "failed"]),
                  "attempts": I(), "error": S(), "createdAt": T, "deliveredAt": TN, "openedAt": TN}),
 "Appearance": obj({
    "position": S(enum=["top-start", "top-center", "top-end", "bottom-start", "bottom-center", "bottom-end", "top", "bottom", "center"],
                  description="Toasts: top-/bottom- with start, center or end. Banners: top or bottom. Modals: center, top or bottom"),
    "size": S(enum=["small", "medium", "large"]),
    "duration": {"type": ["integer", "null"], "minimum": 0, "maximum": 3600, "description": "Seconds before it closes by itself; 0 keeps it until closed"},
    "delay": {"type": ["integer", "null"], "minimum": 0, "maximum": 3600, "description": "Seconds to wait before showing it"},
 }, desc="Display settings of a toast, banner or modal. Unset fields use the app's defaults."),
 "AppAppearance": obj({"toast": ref("Appearance"), "banner": ref("Appearance"), "modal": ref("Appearance")},
                      desc="Default display settings per display type."),
 "CollectEvent": obj({
    "type": S(enum=["pageview", "event"]), "name": S(maxLength=80, description="Event name"),
    "url": S(description="The page; only its path and utm_source, utm_medium, utm_campaign and ref are kept"),
    "path": S(description="For apps: a screen, like /settings, instead of url"), "referrer": S(),
    "props": {"type": "object", "description": "Up to 2 KB"}, "value": {"type": "number", "description": "An amount, such as revenue"},
 }, ["type"]),
 "AnalyticsTotals": obj({"visitors": I(), "pageviews": I(), "sessions": I(), "events": I(), "bounceRate": {"type": "number"}, "pagesPerSession": {"type": "number"}}),
 "AnalyticsRow": obj({"value": S(), "hits": I(), "sessions": I(), "amount": {"type": "number"}}),
 "AnalyticsReport": obj({
    "app": S(), "from": S(), "to": S(), "totals": ref("AnalyticsTotals"), "previous": ref("AnalyticsTotals"),
    "days": arr(obj({"day": S(), "visitors": I(), "pageviews": I(), "sessions": I(), "events": I()})),
    "lists": {"type": "object", "description": "page, entry, source, medium, campaign, device, browser, os, country, event and conversion (by notification ID)",
              "additionalProperties": arr(ref("AnalyticsRow"))},
    "current": I(description="Visitors in the last five minutes"),
    "users": obj({"active": I(), "new": I(), "total": I()}),
    "titles": {"type": "object", "description": "Titles of the notifications in lists.conversion", "additionalProperties": S()},
 }),
 "Condition": obj({
    "type": S(enum=["active", "inactive", "new", "visited", "notVisited", "did", "didNot", "prop"]),
    "days": I(minimum=1, maximum=400, description="Not for prop"), "path": S(description="For visited and notVisited"), "match": S(enum=["exact", "prefix"]),
    "event": S(description="For did and didNot"), "min": I(minimum=1, description="For did: at least this many times"),
    "key": S(description="For prop: the user property"), "op": S(enum=["is", "isNot", "contains", "gt", "lt", "exists", "notExists"], default="is"),
    "value": S(description="For prop: what it is compared with"),
 }, ["type"]),
 "UserProps": obj({"user": S(), "props": {"type": "object", "additionalProperties": S(), "description": "Every property of the user, as text"}}),
 "SegmentRules": obj({"match": S(enum=["all", "any"], default="all"), "conditions": {**arr(ref("Condition")), "minItems": 1, "maxItems": 10}}, ["conditions"]),
 "Segment": obj({"id": S(), "app": S(), "name": S(), "rules": ref("SegmentRules"), "createdAt": T, "updatedAt": T, "users": I(description="When counted")}),
 "SegmentInput": obj({"app": S(description="With the admin token"), "name": S(maxLength=80), "rules": ref("SegmentRules")}),
 "Trigger": obj({"type": S(enum=["event", "pageview", "inactive"]), "event": S(), "path": S(), "match": S(enum=["exact", "prefix"]),
                 "days": I(minimum=1, maximum=365, description="For inactive")}, ["type"]),
 "AutomationStep": obj({"delayMinutes": I(minimum=1, maximum=43200, description="After the notification before it was sent"),
                        "notification": ref("NotificationInput")}, ["delayMinutes", "notification"]),
 "Automation": obj({"id": S(), "app": S(), "name": S(), "enabled": B, "trigger": ref("Trigger"), "delayMinutes": I(), "unless": S(),
                    "cooldownDays": I(), "notification": ref("NotificationInput"), "steps": arr(ref("AutomationStep")),
                    "sent": I(), "pending": I(), "lastSentAt": TN,
                    "createdAt": T, "updatedAt": T}),
 "AutomationInput": obj({"app": S(description="With the admin token"), "name": S(maxLength=80), "enabled": B, "trigger": ref("Trigger"),
                         "delayMinutes": I(minimum=0, maximum=43200), "unless": S(description="Do not send if the user does this event meanwhile"),
                         "cooldownDays": I(minimum=0, maximum=365, default=7), "notification": ref("NotificationInput"),
                         "steps": {**arr(ref("AutomationStep")), "maxItems": 5, "description": "Follow-ups, sent one after another to the users who got the one before"}}),
 "AppAnalytics": obj({"enabled": B, "attributionHours": I(minimum=1, maximum=720)}),
 "AppDelivery": obj({"quietStart": S(description="Start of the daily quiet hours, like 22:00"), "quietEnd": S(description="Their end, like 08:00"),
                     "timeZone": S(description="IANA name such as Europe/Stockholm; empty is UTC"),
                     "maxPerDay": I(minimum=0, maximum=1000, description="Pushes, and automatic notifications, per user in 24 hours; 0 is no cap")}),
 "NotificationInput": obj({
    "app": S(description="App ID. Required with the admin token or a session"),
    "display": S(enum=["inbox", "toast", "banner", "modal"], default="inbox"),
    "level": S(enum=["info", "success", "warning", "error"], default="info"),
    "title": S(maxLength=200), "body": S(maxLength=5000), "format": S(enum=["text", "markdown"], default="text"),
    "translations": {"type": "object", "additionalProperties": ref("Translation")},
    "imageUrl": S(format="uri"), "url": S(description="Opened when the notification is clicked"),
    "actions": {**arr(ref("Action")), "maxItems": 3},
    "data": {"type": "object", "description": "Your JSON, up to 8 KB"},
    "priority": I(minimum=0, maximum=100), "dismissible": B, "inbox": B, "appearance": ref("Appearance"),
    "variants": {**arr(ref("Variant")), "maxItems": 3, "description": "Makes it an A/B test: each user gets the notification's own content or one of these"},
    "push": {"type": "boolean", "description": "Also send as a push notification when it starts"},
    "urgent": {"type": "boolean", "description": "The push ignores the app's quiet hours and daily cap"},
    "target": ref("Target"), "startsAt": T, "endsAt": TN,
    "ttl": I(description="Seconds; sets endsAt = startsAt + ttl"), "draft": B,
 }, ["title"]),
 "Notification": obj({
    "id": S(), "app": S(), "display": S(), "level": S(), "title": S(), "body": S(), "format": S(),
    "translations": {"type": "object", "additionalProperties": ref("Translation")},
    "imageUrl": S(), "url": S(), "actions": arr(ref("Action")), "data": {"type": "object"}, "priority": I(),
    "dismissible": B, "inbox": B, "appearance": ref("Appearance"), "variants": arr(ref("Variant")),
    "push": B, "urgent": B, "pushedAt": TN, "target": ref("Target"), "startsAt": T, "endsAt": TN,
    "automation": S(description="The automation that sent it"),
    "draft": B, "archivedAt": TN, "createdAt": T, "updatedAt": T,
    "status": S(enum=["draft", "scheduled", "active", "expired", "archived"]), "stats": ref("Stats"),
 }, extra=True),
 "InboxItem": obj({
    "id": S(), "display": S(), "level": S(), "title": S(), "html": S(description="Safe HTML"), "text": S(),
    "locale": S(), "dir": S(enum=["ltr", "rtl"]), "imageUrl": S(), "url": S(), "actions": arr(ref("Action")),
    "data": {"type": "object"}, "priority": I(), "dismissible": B, "inbox": B,
    "appearance": {**ref("Appearance"), "description": "The notification's settings over the app's defaults; absent when none are set"},
    "createdAt": T, "endsAt": TN,
    "state": obj({"seen": B, "read": B, "clicked": B, "dismissed": B}),
 }, extra=True),
 "Inbox": obj({"items": arr(ref("InboxItem")), "unread": I(), "pollAfter": I()}),
 "App": obj({
    "id": S(), "name": S(), "publicKey": S(), "secretHint": S(), "allowedOrigins": arr(S()),
    "requireSignedUsers": B, "signingSecret": S(), "fcm": ref("AppFCM"), "appearance": ref("AppAppearance"), "analytics": ref("AppAnalytics"), "delivery": ref("AppDelivery"), "createdAt": T, "updatedAt": T,
    "counts": obj({"active": I(), "scheduled": I(), "draft": I(), "total": I()}, extra=True),
    "secretKey": S(description="Only when created or rotated"),
 }, extra=True),
 "AppFCM": obj({"configured": B, "projectId": S(), "clientEmail": S()}),
 "AppInput": obj({"id": S(pattern="^[a-z0-9][a-z0-9-]{0,39}$"), "name": S(), "allowedOrigins": arr(S()), "requireSignedUsers": {"type": "boolean", "default": True, "description": "Clients must send userHash with user IDs. On by default for new apps."},
    "appearance": {**ref("AppAppearance"), "description": "Replaces all display defaults; {} clears them"},
    "analytics": ref("AppAnalytics"), "delivery": {**ref("AppDelivery"), "description": "Replaces the quiet hours and the daily cap"}}),
 "APIKey": obj({"id": S(), "app": S(), "name": S(), "hint": S(), "scopes": arr(S(enum=["publish", "manage"])),
                "createdAt": T, "expiresAt": TN, "lastUsedAt": TN, "revokedAt": TN}),
 "KeyInput": obj({"name": S(maxLength=80), "scopes": arr(S(enum=["publish", "manage"])), "expiresInDays": I(minimum=0, maximum=3650)}, ["name", "scopes"]),
 "WebPushSubscription": obj({"endpoint": S(format="uri"), "keys": obj({"p256dh": S(), "auth": S()}, ["p256dh", "auth"])}, ["endpoint", "keys"], extra=True),
 "PushSubscription": obj({"id": S(), "app": S(), "kind": S(enum=["webpush", "fcm", "telegram", "webhook"]), "user": S(), "owner": B,
                          "platform": S(description="Device platform, or the format of a webhook"), "locale": S(), "version": S(), "tags": arr(S()), "label": S(), "createdAt": T,
                          "updatedAt": T, "lastSuccessAt": TN, "failures": I(), "lastError": S(), "allNotifications": B}),
 "PushCounts": obj({"webpush": I(), "fcm": I(), "telegram": I(), "webhook": I(), "owner": I(), "users": I(), "pending": I()}),
 "PushSettings": obj({"webPush": obj({"publicKey": S(), "contact": S(), "managed": B}),
                      "publicUrl": obj({"value": S(), "managed": B}),
                      "telegram": obj({"configured": B, "managed": B, "running": B, "bot": S(), "error": S()})}),
}

def resp(code, desc, schema=None):
    r = {"description": desc}
    if schema: r["content"] = {"application/json": {"schema": schema}}
    return {str(code): r}

ERR = {"default": {"description": "Error", "content": {"application/json": {"schema": ref("Error")}}}}
def body(schema, required=True): return {"required": required, "content": {"application/json": {"schema": schema}}}
def op(summary, tag, security, responses, req=None, params=None, desc=None):
    o = {"summary": summary, "tags": [tag], "responses": {**responses, **ERR}}
    if security is not None: o["security"] = security
    if req: o["requestBody"] = req
    if params: o["parameters"] = params
    if desc: o["description"] = desc
    return o

PK = [{"publicKey": []}, {"publicKeyQuery": []}]
MG = [{"bearer": []}, {"session": []}]
AD = [{"bearer": []}, {"session": []}]
NONE = []
def q(name, desc, required=False, schema=None): return {"name": name, "in": "query", "required": required, "description": desc, "schema": schema or S()}
def p(name): return {"name": name, "in": "path", "required": True, "schema": S()}
H_IDEM = {"name": "Idempotency-Key", "in": "header", "required": False, "schema": S(maxLength=200)}
USERHASH = q("userHash", "Required when the app requires signed users")
CTX = [q("user", "User ID or anonymous device ID", True), USERHASH, q("platform", "web, android, ios…"), q("locale", "fa, ckb, sv…"),
       q("version", "App version"), q("tags", "Comma separated")]

paths = {
 "/v1/inbox": {"get": op("A user's live notifications", "Client", PK, resp(200, "Inbox", ref("Inbox")) | resp(304, "Not modified"),
                         params=CTX + [q("dismissed", "1 to include dismissed")])},
 "/v1/inbox/events": {"post": op("Record seen, read, click, dismiss or unread", "Client", PK, resp(200, "Applied", obj({"applied": I()})),
    req=body(obj({"user": S(), "userHash": S(), "id": S(), "type": S(enum=["seen", "read", "click", "dismiss", "unread"]),
                  "events": arr(obj({"id": S(), "type": S()}))}, ["user"])))},
 "/v1/collect": {"post": op("Send page views and events for site statistics", "Client", PK,
    resp(202, "Taken", obj({"accepted": I(), "reason": S()})),
    req=body(obj({"user": S(description="Signed-in user, or an anonymous device ID"), "userHash": S(),
                  "anonymous": {"type": "boolean", "description": "Count signed-out visitors by device ID; only with their consent"},
                  "events": {**arr(ref("CollectEvent")), "minItems": 1, "maxItems": 50}}, ["events"])),
    desc="Ignored (accepted: 0) when statistics are off for the app, or for bots. Plain text bodies are accepted, for sendBeacon.")},
 "/v1/identify": {"post": op("Tell about the user: name, plan and other properties", "Client", PK, resp(200, "All properties of the user", ref("UserProps")),
    req=body(obj({"user": S(), "userHash": S(), "props": {"type": "object", "description": "Text, numbers or booleans by name; null removes one"}}, ["user", "props"])),
    desc="Notifications use the properties in {{name|fallback}} placeholders and segments filter by them. Up to 50 per user.")},
 "/v1/inbox/read-all": {"post": op("Mark every visible inbox notification read", "Client", PK, resp(200, "Updated", obj({"updated": I()})),
    req=body(obj({"user": S(), "userHash": S(), "platform": S(), "locale": S(), "version": S(), "tags": arr(S())}, ["user"])))},
 "/v1/stream": {"get": op("Server-Sent Events: ready, changed, state", "Client", PK, {"200": {"description": "text/event-stream"}},
    params=[q("user", "User ID", True), USERHASH])},
 "/v1/push/config": {"get": op("Push channels this server and app offer", "Push", PK, resp(200, "Config", obj({
    "webPush": obj({"enabled": B, "publicKey": S()}), "fcm": obj({"enabled": B}), "telegram": obj({"enabled": B, "bot": S()})})))},
 "/v1/push/subscriptions": {"post": op("Register a browser (Web Push) or app install (FCM)", "Push", PK,
    resp(201, "Saved", obj({"id": S(), "type": S(), "fcmConfigured": B})),
    req=body(obj({"user": S(), "userHash": S(), "type": S(enum=["webpush", "fcm"]), "subscription": ref("WebPushSubscription"),
                  "token": S(description="FCM registration token"), "platform": S(), "locale": S(), "version": S(),
                  "tags": arr(S()), "label": S()}, ["user", "type"])))},
 "/v1/push/unsubscribe": {"post": op("Remove a browser or app install", "Push", PK, resp(200, "Done", obj({"removed": B})),
    req=body(obj({"type": S(enum=["webpush", "fcm"]), "endpoint": S(), "token": S()}, ["type"])))},
 "/v1/push/opened": {"post": op("Count the open of a push message", "Push", NONE, {"204": {"description": "Counted"}},
    req=body(obj({"delivery": S(description="The delivery token from the push: delivery in Web Push, nc_delivery in FCM data")}, ["delivery"])),
    desc="No key: the signed delivery token is the proof. Also records a click for the user.")},
 "/v1/push/open/{token}": {"parameters": [p("token"), q("a", "Index of the button whose link to open", schema=I())],
    "get": op("Open link: counts the open and forwards to the notification's link", "Push", NONE, {"302": {"description": "Forward to the link"}, "200": {"description": "A page with the notification when it has no web link"}})},
 "/v1/push/telegram/link": {"post": op("One-time t.me link that connects the user's Telegram", "Push", PK,
    resp(201, "Link", obj({"url": S(), "bot": S(), "expiresAt": T})),
    req=body(obj({"user": S(), "userHash": S(), "locale": S()}, ["user"])))},

 "/v1/notifications": {
    "get": op("List notifications, newest first", "Notifications", MG, resp(200, "Page", obj({"items": arr(ref("Notification")), "nextCursor": S()})),
              params=[q("app", "App ID"), q("status", "all, active, scheduled, draft, expired, archived"), q("q", "Search"),
                      q("limit", "1–100", schema=I()), q("cursor", "nextCursor of the previous page")],
              desc="Scope: manage."),
    "post": op("Create a notification", "Notifications", MG, resp(201, "Created", ref("Notification")) | resp(200, "Idempotent replay", ref("Notification")),
               req=body(ref("NotificationInput")), params=[H_IDEM], desc="Scope: publish."),
 },
 "/v1/notifications/broadcast": {"post": op("Create the same notification in several or all apps", "Notifications", AD,
    resp(201, "Created", obj({"notifications": arr(ref("Notification"))})),
    req=body({"allOf": [ref("NotificationInput"), obj({"apps": arr(S()), "allApps": B}, extra=True)]}), params=[H_IDEM],
    desc="Admin token or session only.")},
 "/v1/notifications/{id}": {
    "parameters": [p("id")],
    "get": op("Get a notification with stats", "Notifications", MG, resp(200, "Notification", ref("Notification")), desc="Scope: manage."),
    "patch": op("Update some fields", "Notifications", MG, resp(200, "Updated", ref("Notification")),
                req=body({"type": "object", "description": "Any fields of NotificationInput except app"}), desc="Scope: manage."),
    "delete": op("Delete a notification and its stats", "Notifications", MG, {"204": {"description": "Deleted"}}, desc="Scope: manage."),
 },
 "/v1/notifications/{id}/deliveries": {"parameters": [p("id")], "get": op("Delivery report: where it was pushed, what arrived, failed and was opened", "Notifications", MG,
    resp(200, "Report", obj({"notification": S(), "push": B, "pushedAt": TN, "summary": ref("DeliveryCounts"),
                             "byKind": {"type": "object", "additionalProperties": ref("DeliveryCounts")}, "items": arr(ref("Delivery")), "nextCursor": S(),
                             "pruned": {"type": "boolean", "description": "The per-device log is gone; summary and byKind remain"},
                             "detailsDays": {"type": "integer", "description": "How many days per-device details are kept"}})),
    params=[q("status", "pending, delivered, failed or opened"), q("kind", "webpush, fcm, telegram or webhook"), q("user", "User ID"),
            q("limit", "1–200, default 50", schema=I()), q("cursor", "nextCursor of the previous page")], desc="Scope: manage.")},
 "/v1/users/{user}/notifications": {"parameters": [p("user")], "post": op("Send to one user: their inbox and, as a push, every device they registered", "Users", MG,
    resp(201, "Created", ref("Notification")) | resp(200, "Idempotent replay", ref("Notification")),
    req=body(ref("NotificationInput")), params=[H_IDEM, q("app", "App ID, with the admin token")],
    desc="Scope: publish. target.users is set to this user; push is true unless the body says \"push\": false.")},
 "/v1/users/{user}/devices": {"parameters": [p("user"), q("app", "App ID, with the admin token")],
    "get": op("A user's browsers, app installs and Telegram chats", "Users", MG, resp(200, "Devices", obj({"app": S(), "user": S(), "items": arr(ref("PushSubscription"))})), desc="Scope: manage."),
    "delete": op("Remove every device of a user", "Users", MG, resp(200, "Removed", obj({"removed": I()})), desc="Scope: manage.")},
 "/v1/users/{user}/properties": {"parameters": [p("user"), q("app", "App ID, with the admin token")],
    "get": op("The properties of a user", "Users", MG, resp(200, "Properties", ref("UserProps")), desc="Scope: manage."),
    "put": op("Set properties of a user", "Users", MG, resp(200, "All properties of the user", ref("UserProps")),
              req=body({"type": "object", "description": "Text, numbers or booleans by name; null removes one"}), desc="Scope: publish. Properties left out stay.")},
 "/v1/users/{user}/analytics": {"parameters": [p("user"), q("app", "App ID, with the admin token")],
    "delete": op("Delete a user's page views, events and profile", "Users", MG, resp(200, "Removed", obj({"removed": I()})), desc="Scope: manage.")},
 "/v1/track": {"post": op("Record events of a user from your server", "Analytics", MG,
    resp(202, "Taken", obj({"accepted": I(), "notification": S(description="The notification they were credited to"), "reason": S()})),
    req=body(obj({"app": S(description="With the admin token"), "user": S(), "name": S(), "props": {"type": "object"}, "value": {"type": "number"},
                  "events": arr(ref("CollectEvent"))}, ["user"])), desc="Scope: publish. Send name (with props and value) or up to 50 events.")},
 "/v1/notifications/{id}/conversions": {"parameters": [p("id")], "get": op("Events credited to a notification", "Analytics", MG,
    resp(200, "Conversions", obj({"notification": S(), "enabled": B, "attributionHours": I(), "clicked": I(), "conversions": I(),
                                  "amount": {"type": "number"}, "rate": {"type": "number"},
                                  "events": arr(obj({"name": S(), "count": I(), "amount": {"type": "number"}}))})), desc="Scope: manage.")},
 "/v1/notifications/{id}/variants": {"parameters": [p("id")], "get": op("Results of a notification's A/B test", "Notifications", MG,
    resp(200, "One entry per content", obj({"notification": S(), "items": arr(ref("VariantResult")),
                                            "leader": {"type": ["integer", "null"], "description": "The variant that converts best (or is clicked most), once every one was seen by minSeen users"},
                                            "minSeen": I()})), desc="Scope: manage.")},
 "/v1/notifications/{id}/variants/{variant}/pick": {"parameters": [p("id"), p("variant")], "post": op("End the A/B test with one content for everyone", "Notifications", MG,
    resp(200, "Updated", ref("Notification")), desc="Scope: manage. variant 0 keeps the notification's own content.")},
 "/v1/segments": {
    "get": op("List the segments of an app", "Segments", MG, resp(200, "Segments", obj({"items": arr(ref("Segment"))})),
              params=[q("app", "App ID, with the admin token"), q("count", "Set to count each segment's users now")], desc="Scope: manage."),
    "post": op("Save a segment", "Segments", MG, resp(201, "Created, with its user count", ref("Segment")), req=body(ref("SegmentInput")), desc="Scope: manage.")},
 "/v1/segments/preview": {"post": op("Count the users of unsaved rules", "Segments", MG,
    resp(200, "Count and a sample", obj({"users": I(), "sample": arr(S())})), req=body(ref("SegmentInput")), desc="Scope: manage.")},
 "/v1/segments/{id}": {"parameters": [p("id")],
    "get": op("A segment with its user count", "Segments", MG, resp(200, "Segment", obj({"segment": ref("Segment"), "users": arr(S())})),
              params=[q("users", "List up to this many of its users", schema=I())], desc="Scope: manage."),
    "patch": op("Change a segment", "Segments", MG, resp(200, "Segment", ref("Segment")), req=body(ref("SegmentInput")), desc="Scope: manage."),
    "delete": op("Delete a segment", "Segments", MG, resp(204, "Deleted"), desc="Scope: manage.")},
 "/v1/automations": {
    "get": op("List the automations of an app", "Automations", MG, resp(200, "Automations", obj({"items": arr(ref("Automation"))})),
              params=[q("app", "App ID, with the admin token")], desc="Scope: manage."),
    "post": op("Create an automation", "Automations", MG, resp(201, "Created", ref("Automation")), req=body(ref("AutomationInput")), desc="Scope: manage.")},
 "/v1/automations/{id}": {"parameters": [p("id")],
    "get": op("An automation", "Automations", MG, resp(200, "Automation", ref("Automation")), desc="Scope: manage."),
    "patch": op("Change an automation", "Automations", MG, resp(200, "Automation", ref("Automation")), req=body(ref("AutomationInput")),
                desc="Scope: manage. Fields left out keep their value. Turning it off drops its waiting sends."),
    "delete": op("Delete an automation", "Automations", MG, resp(204, "Deleted"), desc="Scope: manage.")},
 "/v1/analytics": {"get": op("Site statistics of an app", "Analytics", MG, resp(200, "Report", ref("AnalyticsReport")),
    params=[q("app", "App ID, with the admin token"), q("days", "Last N days, 1 to 400", schema=I()),
            q("from", "First day, YYYY-MM-DD"), q("to", "Last day, YYYY-MM-DD"), q("limit", "Rows per list, up to 100", schema=I())],
    desc="Scope: manage.")},
 "/v1/notifications/{id}/archive": {"parameters": [p("id")], "post": op("Archive", "Notifications", MG, resp(200, "Archived", ref("Notification")))},
 "/v1/notifications/{id}/unarchive": {"parameters": [p("id")], "post": op("Restore from the archive", "Notifications", MG, resp(200, "Restored", ref("Notification")))},
 "/v1/preview": {"post": op("Render an unsaved notification as a client would get it", "Notifications", MG, resp(200, "Item", ref("InboxItem")),
    req=body(ref("NotificationInput")), params=[q("locale", "Locale to render"), q("variant", "Which content of an A/B test: 1 is the first variant", schema=I()),
            q("user", "Fill {{placeholders}} with this user's properties")], desc="Scope: publish.")},

 "/v1/apps": {
    "get": op("List apps", "Apps", AD, resp(200, "Apps", obj({"items": arr(ref("App"))}))),
    "post": op("Create an app", "Apps", AD, resp(201, "Created, with secretKey", ref("App")), req=body(ref("AppInput"))),
 },
 "/v1/apps/{id}": {
    "parameters": [p("id")],
    "get": op("Get an app", "Apps", AD, resp(200, "App", ref("App"))),
    "patch": op("Update an app", "Apps", AD, resp(200, "App", ref("App")), req=body(ref("AppInput"))),
    "delete": op("Delete an app with everything in it", "Apps", AD, {"204": {"description": "Deleted"}}),
 },
 "/v1/apps/{id}/rotate-secret": {"parameters": [p("id")], "post": op("New secret key", "Apps", AD, resp(200, "App with secretKey", ref("App")))},
 "/v1/apps/{id}/rotate-public-key": {"parameters": [p("id")], "post": op("New public key", "Apps", AD, resp(200, "App", ref("App")))},
 "/docs": {"get": op("This reference as a web page", "Server", NONE, {"200": {"description": "text/html"}})},
 "/openapi.json": {"get": op("This OpenAPI description", "Server", NONE, {"200": {"description": "application/json"}})},
 "/llms.txt": {"get": op("Short guide for AI assistants", "Server", NONE, {"200": {"description": "text/plain"}})},
 "/llms-full.txt": {"get": op("The guide with the whole reference", "Server", NONE, {"200": {"description": "text/plain"}})},
 "/v1/apps/{id}/rotate-signing-secret": {"parameters": [p("id")], "post": op("New signing secret", "Apps", AD, resp(200, "App", ref("App")))},
 "/v1/apps/{id}/keys": {
    "parameters": [p("id")],
    "get": op("List API keys", "Apps", AD, resp(200, "Keys", obj({"items": arr(ref("APIKey"))}))),
    "post": op("Create an API key", "Apps", AD, resp(201, "Created; the token is shown once", obj({"key": ref("APIKey"), "token": S()})), req=body(ref("KeyInput"))),
 },
 "/v1/apps/{id}/keys/{key}": {"parameters": [p("id"), p("key")], "delete": op("Revoke an API key", "Apps", AD, resp(200, "Revoked", ref("APIKey")))},

 "/v1/push/settings": {
    "get": op("Push settings", "Push administration", AD, resp(200, "Settings", ref("PushSettings"))),
    "patch": op("Change the Telegram bot or Web Push contact", "Push administration", AD, resp(200, "Settings", ref("PushSettings")),
                req=body(obj({"telegramBotToken": S(), "webPushContact": S(), "publicUrl": S()}))),
 },
 "/v1/apps/{id}/push": {"parameters": [p("id")], "get": op("Push setup, counts and subscriptions of an app", "Push administration", AD,
    resp(200, "Push", obj({"fcm": ref("AppFCM"), "counts": ref("PushCounts"), "subscriptions": arr(ref("PushSubscription"))})))},
 "/v1/apps/{id}/push/fcm": {
    "parameters": [p("id")],
    "put": op("Set the Firebase service account", "Push administration", AD, resp(200, "App", ref("App")),
              req=body(obj({"credentials": {"description": "Service account JSON, as an object or a string"}}, ["credentials"]))),
    "delete": op("Remove the Firebase service account", "Push administration", AD, resp(200, "App", ref("App"))),
 },
 "/v1/apps/{id}/push/owner": {"parameters": [p("id")], "post": op("Register your own browser for every push of the app", "Push administration", AD,
    resp(201, "Subscription", ref("PushSubscription")), req=body(obj({"subscription": ref("WebPushSubscription"), "label": S()}, ["subscription"])))},
 "/v1/apps/{id}/push/webhooks": {"parameters": [p("id")], "post": op("Add a Discord, Slack or JSON webhook", "Push administration", AD,
    resp(201, "Added; secret only for JSON webhooks, shown once", obj({"subscription": ref("PushSubscription"), "secret": S()})),
    req=body(obj({"url": S(format="uri"), "format": S(enum=["discord", "slack", "json"], description="Detected from the URL when left out"), "label": S(),
                  "locale": S(), "allNotifications": {"type": "boolean", "description": "Also notifications that are not pushed"},
                  "targeted": {"type": "boolean", "description": "Also notifications for specific users"}}, ["url"])),
    desc="A test message is sent first; the webhook is only added when it is accepted.")},
 "/v1/apps/{id}/push/telegram": {"parameters": [p("id")], "post": op("Connect a Telegram chat, group or channel to every push of the app", "Push administration", AD,
    resp(201, "Subscription", ref("PushSubscription")), req=body(obj({"chatId": S(), "label": S()}, ["chatId"])))},
 "/v1/apps/{id}/push/subscriptions/{sub}": {"parameters": [p("id"), p("sub")], "delete": op("Remove a subscription", "Push administration", AD, {"204": {"description": "Removed"}})},
 "/v1/apps/{id}/push/test": {"parameters": [p("id")], "post": op("Send a test push now", "Push administration", AD,
    resp(200, "Results", obj({"results": arr(obj({"id": S(), "kind": S(), "label": S(), "result": S(), "error": S()}))})),
    req=body(obj({"subscription": S()}), required=False))},

 "/v1/overview": {"get": op("Counts and daily activity", "Admin", AD, resp(200, "Overview", {"type": "object"}),
                            params=[q("app", "App ID"), q("days", "Days of activity", schema=I())])},
 "/v1/auth/login": {"post": op("Sign in to the admin panel", "Admin", NONE, resp(200, "Signed in", obj({"authenticated": B, "expiresAt": T})), req=body(obj({"password": S()}, ["password"])))},
 "/v1/auth/logout": {"post": op("Sign out", "Admin", NONE, resp(200, "Signed out", obj({"authenticated": B})))},
 "/v1/auth/session": {"get": op("Session state", "Admin", NONE, resp(200, "Session", obj({"authenticated": B, "version": S(), "passwordManaged": B})))},
 "/v1/auth/password": {"post": op("Change the admin password", "Admin", AD, resp(200, "Changed", obj({"ok": B})), req=body(obj({"current": S(), "new": S(minLength=8)}, ["current", "new"])))},
 "/healthz": {"get": op("Health check", "Server", NONE, resp(200, "OK", obj({"ok": B, "version": S(), "streams": I()})))},
}

doc = {
 "openapi": "3.1.0",
 "info": {"title": "NotifyCenter API", "version": "1.6.0",
          "description": "Self-hosted in-app and push notifications. See /docs for the full reference and /llms.txt for a short guide.",
          "license": {"name": "MIT", "identifier": "MIT"}},
 "servers": [{"url": "/"}],
 "tags": [{"name": n} for n in ["Client", "Push", "Notifications", "Users", "Analytics", "Segments", "Automations", "Apps", "Push administration", "Admin", "Server"]],
 "paths": paths,
 "components": {
    "schemas": schemas,
    "securitySchemes": {
        "publicKey": {"type": "apiKey", "in": "header", "name": "X-App-Key", "description": "The app's public key (pk_…)"},
        "publicKeyQuery": {"type": "apiKey", "in": "query", "name": "key"},
        "bearer": {"type": "http", "scheme": "bearer", "description": "App secret key, scoped API key (sk_…) or the admin token"},
        "session": {"type": "apiKey", "in": "cookie", "name": "nc_session", "description": "Admin panel session; changes also need X-Requested-With: NotifyCenter"},
    },
 },
}
json.dump(doc, open(sys.argv[1], "w"), indent=1, ensure_ascii=False)
print(len(paths), "paths")
