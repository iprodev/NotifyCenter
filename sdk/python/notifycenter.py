"""NotifyCenter for Python: a client for the management API.

https://github.com/iprodev/NotifyCenter (MIT License)

One file that needs only the standard library (Python 3.9 or newer)::

    from notifycenter import NotifyCenter

    nc = NotifyCenter("https://notify.example.com", os.environ["NOTIFYCENTER_SECRET"])
    nc.send_to_user(42, {"title": "Your order shipped"})
"""

from __future__ import annotations

import hashlib
import hmac
import http.client
import json
import socket
import time
import urllib.error
import urllib.parse
import urllib.request
from typing import Any, Dict, Iterable, Iterator, List, Mapping, Optional, Sequence, Union

__version__ = "1.10.0"
__all__ = ["NotifyCenter", "NotifyCenterError", "user_hash", "__version__"]

UserID = Union[str, int]
JSON = Dict[str, Any]

_RETRY_STATUS = (429, 502, 503, 504)


class NotifyCenterError(Exception):
    """An error answer of the API.

    ``status`` is the HTTP status, or 0 when the server was not reached.
    ``code`` is the API's code, such as ``invalid_input`` or ``not_found``
    (``network`` or ``timeout`` when status is 0). ``fields`` lists the
    invalid fields of a 422 as ``{"field": ..., "message": ...}``.
    """

    def __init__(self, message: str, status: int = 0, code: str = "", fields: Optional[List[JSON]] = None, retry_after: float = 0):
        super().__init__(message)
        self.message = message
        self.status = status
        self.code = code
        self.fields = fields or []
        self.retry_after = retry_after

    @property
    def not_found(self) -> bool:
        return self.status == 404

    def __str__(self) -> str:
        s = self.message
        if self.status:
            s += " (%d %s)" % (self.status, self.code)
        for f in self.fields:
            s += "; %s: %s" % (f.get("field"), f.get("message"))
        return s


def user_hash(signing_secret: str, user_id: UserID) -> str:
    """HMAC-SHA256(signing secret, user ID) in hex.

    It is the ``userHash`` your site gives the browser SDK when the app
    requires signed users.
    """
    return hmac.new(str(signing_secret).encode(), str(user_id).encode(), hashlib.sha256).hexdigest()


class _NoRedirect(urllib.request.HTTPRedirectHandler):
    # Following a redirect would drop the key or turn a POST into a GET.
    def redirect_request(self, req, fp, code, msg, headers, newurl):  # noqa: D102
        return None


def _seg(value: Any) -> str:
    return urllib.parse.quote(str(value), safe="")


def _text(v: Any) -> str:
    if v is True or v is False:
        return "true" if v else "false"
    if isinstance(v, float) and v.is_integer():
        return str(int(v))
    return str(v)


def _plain(v: Any) -> str:
    return "true" if v is True else "false" if v is False else str(v)


def _where(where: Optional[Mapping[str, Any]]) -> List[str]:
    return ["%s:%s" % (k, _text(v)) for k, v in (where or {}).items()]


class _Resource:
    """Saved things with the usual calls: segments, automations, funnels."""

    def __init__(self, nc: "NotifyCenter", path: str):
        self._nc = nc
        self._path = path

    def list(self, *, app: Optional[str] = None, **query: Any) -> List[JSON]:
        """All of the app's."""
        return self._nc.request("GET", self._path, query={"app": self._nc._app(app), **query})["items"]

    def create(self, input: Mapping[str, Any], *, app: Optional[str] = None) -> JSON:
        return self._nc.request("POST", self._path, body=self._nc._with_app(input, app))

    def get(self, id: str, **query: Any) -> JSON:
        return self._nc.request("GET", "%s/%s" % (self._path, _seg(id)), query=query)

    def update(self, id: str, changes: Mapping[str, Any]) -> JSON:
        return self._nc.request("PATCH", "%s/%s" % (self._path, _seg(id)), body=changes)

    def delete(self, id: str) -> None:
        self._nc.request("DELETE", "%s/%s" % (self._path, _seg(id)))

    def preview(self, input: Mapping[str, Any], *, app: Optional[str] = None, **query: Any) -> JSON:
        """The numbers of something that is not saved yet."""
        return self._nc.request("POST", self._path + "/preview", body=self._nc._with_app(input, app), query=query, safe=True)


class NotifyCenter:
    """A client for one NotifyCenter server.

    :param server: its address, like ``https://notify.example.com``
    :param key: an app's secret key, a scoped API key (``sk_…``) or the admin token
    :param app: the app to work in; only needed with the admin token
    :param timeout: seconds for one request
    :param retries: extra tries after a network error or a 429, 502, 503 or 504
    """

    def __init__(self, server: str, key: str, *, app: str = "", timeout: float = 10.0, retries: int = 2, user_agent: Optional[str] = None):
        if not server or not isinstance(server, str):
            raise ValueError("NotifyCenter: the server address is required")
        if not key or not isinstance(key, str):
            raise ValueError("NotifyCenter: a key is required")
        self.server = server.rstrip("/")
        self._key = key
        self.app = app
        self.timeout = timeout
        self.retries = max(0, retries)
        self.user_agent = user_agent or "notifycenter-python/" + __version__
        self._opener = urllib.request.build_opener(_NoRedirect)
        #: Saved groups of users: ``list(count=1)``, ``create``, ``get(id, users=20)``, ``update``, ``delete``, ``preview({"rules": …})``.
        self.segments = _Resource(self, "/v1/segments")
        #: Notifications sent after something a user did: ``list``, ``create``, ``get``, ``update``, ``delete``.
        self.automations = _Resource(self, "/v1/automations")
        #: Steps visitors take in order: ``list``, ``create``, ``get(id, days=30)``, ``update``, ``delete``, ``preview({"steps": …}, days=30)``.
        self.funnels = _Resource(self, "/v1/funnels")

    def _app(self, app: Optional[str]) -> Optional[str]:
        return app or self.app or None

    def _with_app(self, body: Mapping[str, Any], app: Optional[str]) -> Mapping[str, Any]:
        a = self._app(app)
        if a and "app" not in body:
            return {**body, "app": a}
        return body

    # ---- Notifications ----

    def publish(self, notification: Mapping[str, Any], *, idempotency_key: Optional[str] = None, app: Optional[str] = None) -> JSON:
        """Creates a notification.

        With ``idempotency_key``, a repeated call returns the first
        notification instead of making a second one.
        """
        return self.request("POST", "/v1/notifications", body=self._with_app(notification, app), idempotency_key=idempotency_key)

    def send(self, users: Union[UserID, Iterable[UserID]], title: str, body: str = "", extra: Optional[Mapping[str, Any]] = None, *,
             idempotency_key: Optional[str] = None, app: Optional[str] = None) -> JSON:
        """Publishes to one or more of your users: ``send([42, 43], "Title", "Text", {"display": "toast"})``."""
        ids = [str(users)] if isinstance(users, (str, int)) else [str(u) for u in users]
        extra = dict(extra or {})
        target = {**extra.pop("target", {}), "users": ids}
        return self.publish({**extra, "title": title, "body": body, "target": target}, idempotency_key=idempotency_key, app=app)

    def send_to_user(self, user: UserID, notification: Mapping[str, Any], *, idempotency_key: Optional[str] = None, app: Optional[str] = None) -> JSON:
        """A notification for one user: their inbox and, as a push, every device they have.

        Put ``"push": False`` in the notification for the inbox only.
        """
        return self.request("POST", "/v1/users/%s/notifications" % _seg(user), body=notification, query={"app": self._app(app)}, idempotency_key=idempotency_key)

    def broadcast(self, apps: Union[str, Sequence[str]], notification: Mapping[str, Any], *, idempotency_key: Optional[str] = None) -> List[JSON]:
        """The same notification in several apps, or in all of them with ``"all"``.

        Needs the admin token. Returns one notification per app.
        """
        body = {k: v for k, v in notification.items() if k != "app"}
        if apps == "all":
            body["allApps"] = True
        else:
            body["apps"] = [apps] if isinstance(apps, str) else list(apps)
        return self.request("POST", "/v1/notifications/broadcast", body=body, idempotency_key=idempotency_key)["notifications"]

    def get(self, id: str) -> JSON:
        """A notification with its stats."""
        return self.request("GET", "/v1/notifications/" + _seg(id))

    def list(self, *, status: Optional[str] = None, q: Optional[str] = None, limit: Optional[int] = None, cursor: Optional[str] = None,
             app: Optional[str] = None) -> JSON:
        """One page: ``{"items": [...], "nextCursor": "…"}``."""
        return self.request("GET", "/v1/notifications", query={"app": self._app(app), "status": status, "q": q, "limit": limit, "cursor": cursor})

    def all(self, **filters: Any) -> Iterator[JSON]:
        """Every notification that matches, page after page: ``for n in nc.all(status="active")``."""
        cursor = filters.pop("cursor", None)
        while True:
            page = self.list(cursor=cursor, **filters)
            yield from page["items"]
            cursor = page.get("nextCursor")
            if not cursor:
                return

    def update(self, id: str, changes: Mapping[str, Any]) -> JSON:
        """Changes the fields you give; the others stay."""
        return self.request("PATCH", "/v1/notifications/" + _seg(id), body=changes)

    def archive(self, id: str) -> JSON:
        return self.request("POST", "/v1/notifications/%s/archive" % _seg(id), safe=True)

    def unarchive(self, id: str) -> JSON:
        return self.request("POST", "/v1/notifications/%s/unarchive" % _seg(id), safe=True)

    def delete(self, id: str) -> None:
        self.request("DELETE", "/v1/notifications/" + _seg(id))

    def preview(self, notification: Mapping[str, Any], *, locale: Optional[str] = None, variant: Optional[int] = None, user: Optional[UserID] = None,
                app: Optional[str] = None) -> JSON:
        """How a client would get a notification that is not saved."""
        return self.request("POST", "/v1/preview", body=self._with_app(notification, app), query={"locale": locale, "variant": variant, "user": user}, safe=True)

    def deliveries(self, id: str, *, status: Optional[str] = None, kind: Optional[str] = None, user: Optional[UserID] = None,
                   limit: Optional[int] = None, cursor: Optional[str] = None) -> JSON:
        """The delivery report."""
        return self.request("GET", "/v1/notifications/%s/deliveries" % _seg(id), query={"status": status, "kind": kind, "user": user, "limit": limit, "cursor": cursor})

    def conversions(self, id: str) -> JSON:
        """What the notification brought in: events of users who clicked it."""
        return self.request("GET", "/v1/notifications/%s/conversions" % _seg(id))

    def variants(self, id: str) -> JSON:
        """How each version of an A/B test did: ``{"items", "leader", "minSeen"}``."""
        return self.request("GET", "/v1/notifications/%s/variants" % _seg(id))

    def pick_variant(self, id: str, variant: int) -> JSON:
        """Ends an A/B test: version ``variant`` (0 is A) becomes the notification for everyone."""
        return self.request("POST", "/v1/notifications/%s/variants/%s/pick" % (_seg(id), _seg(variant)), safe=True)

    # ---- One user ----

    def devices(self, user: UserID, *, app: Optional[str] = None) -> List[JSON]:
        """The user's browsers, app installs, chats and address."""
        return self.request("GET", "/v1/users/%s/devices" % _seg(user), query={"app": self._app(app)})["items"]

    def delete_devices(self, user: UserID, *, app: Optional[str] = None) -> int:
        """Removes them all, for example when the account is deleted. Returns how many."""
        return self.request("DELETE", "/v1/users/%s/devices" % _seg(user), query={"app": self._app(app)})["removed"]

    def properties(self, user: UserID, *, app: Optional[str] = None) -> Dict[str, Any]:
        """What is known about the user, as it was given: ``{"name": "Sara", "seats": 3, "trial": True}``."""
        return self.request("GET", "/v1/users/%s/properties" % _seg(user), query={"app": self._app(app)})["props"]

    def set_properties(self, user: UserID, props: Mapping[str, Any], *, app: Optional[str] = None) -> Dict[str, Any]:
        """Sets properties for {{placeholders}} and segments. Others stay; ``None`` removes one."""
        return self.request("PUT", "/v1/users/%s/properties" % _seg(user), body=props, query={"app": self._app(app)})["props"]

    def email(self, user: UserID, *, app: Optional[str] = None) -> JSON:
        """``{"user", "email", "subscribed"}``; the address comes back with most of it hidden."""
        return self.request("GET", "/v1/users/%s/email" % _seg(user), query={"app": self._app(app)})

    def set_email(self, user: UserID, email: str, *, locale: Optional[str] = None, tags: Optional[Sequence[str]] = None,
                  resubscribe: Optional[bool] = None, app: Optional[str] = None) -> JSON:
        """Sets the address notifications are emailed to."""
        body: JSON = {"email": email}
        if locale is not None:
            body["locale"] = locale
        if tags is not None:
            body["tags"] = list(tags)
        if resubscribe is not None:
            body["resubscribe"] = resubscribe
        return self.request("PUT", "/v1/users/%s/email" % _seg(user), body=body, query={"app": self._app(app)})

    def delete_email(self, user: UserID, *, app: Optional[str] = None) -> int:
        """Removes the address. Returns how many were removed."""
        return self.request("DELETE", "/v1/users/%s/email" % _seg(user), query={"app": self._app(app)})["removed"]

    def delete_analytics(self, user: UserID, *, app: Optional[str] = None) -> int:
        """Removes the user's page views, events and properties. Returns how many rows."""
        return self.request("DELETE", "/v1/users/%s/analytics" % _seg(user), query={"app": self._app(app)})["removed"]

    # ---- Statistics ----

    def track(self, user: UserID, name: str, props: Optional[Mapping[str, Any]] = None, value: Optional[float] = None, *, app: Optional[str] = None) -> JSON:
        """An event from your server, such as a confirmed payment: ``track(42, "purchase", {"plan": "pro"}, 29)``."""
        body: JSON = {"user": str(user), "name": name}
        if props:
            body["props"] = dict(props)
        if value is not None:
            body["value"] = value
        return self.request("POST", "/v1/track", body=self._with_app(body, app))

    def track_events(self, user: UserID, events: Sequence[Mapping[str, Any]], *, app: Optional[str] = None) -> JSON:
        """Several events of one user at once: ``[{"name": "signup"}, {"name": "purchase", "value": 29}]``."""
        return self.request("POST", "/v1/track", body=self._with_app({"user": str(user), "events": list(events)}, app))

    def analytics(self, *, days: Optional[int] = None, from_day: Optional[str] = None, to_day: Optional[str] = None, limit: Optional[int] = None,
                  app: Optional[str] = None) -> JSON:
        """The statistics report, for ``days`` ending today or from ``from_day`` to ``to_day`` (YYYY-MM-DD)."""
        return self.request("GET", "/v1/analytics", query={"app": self._app(app), "days": days, "from": from_day, "to": to_day, "limit": limit})

    def event_breakdown(self, event: str, *, by: Optional[str] = None, where: Optional[Mapping[str, Any]] = None, prefix: bool = False,
                        days: Optional[int] = None, from_day: Optional[str] = None, to_day: Optional[str] = None, limit: Optional[int] = None,
                        app: Optional[str] = None) -> JSON:
        """An event in total and per value of one of its properties.

        ``event_breakdown("practice", by="lang", where={"collection": "b_colours"}, days=30)``.
        With ``prefix`` it counts every event whose name starts with ``event``.
        """
        return self.request("GET", "/v1/analytics/events/" + _seg(event), query={
            "app": self._app(app), "by": by, "where": _where(where), "match": "prefix" if prefix else None,
            "days": days, "from": from_day, "to": to_day, "limit": limit})

    def event_props(self, event: str, *, days: Optional[int] = None, app: Optional[str] = None) -> List[JSON]:
        """The properties an event was sent with, the most used first."""
        return self.request("GET", "/v1/analytics/events/%s/props" % _seg(event), query={"app": self._app(app), "days": days})["props"]

    def retention(self, *, weeks: Optional[int] = None, app: Optional[str] = None) -> JSON:
        """Weekly cohorts: of the users first seen in a week, how many came back in each week after."""
        return self.request("GET", "/v1/analytics/retention", query={"app": self._app(app), "weeks": weeks})

    def export_csv(self, what: str = "days", *, days: Optional[int] = None, from_day: Optional[str] = None, to_day: Optional[str] = None,
                   event: Optional[str] = None, by: Optional[str] = None, where: Optional[Mapping[str, Any]] = None,
                   app: Optional[str] = None) -> str:
        """A CSV file as text.

        ``what`` is ``days``, ``notifications``, or a list of the report:
        page, entry, source, medium, campaign, device, browser, os,
        country, event, conversion. With ``what="event"`` and ``event``,
        one event per day, or per value of the property ``by``.
        """
        return self.request("GET", "/v1/export", query={"app": self._app(app), "what": what, "days": days, "from": from_day, "to": to_day,
                                                       "event": event, "by": by, "where": _where(where)}, text=True)

    # ---- Any other call ----

    def request(self, method: str, path: str, *, query: Optional[Mapping[str, Any]] = None, body: Any = None,
                idempotency_key: Optional[str] = None, safe: Optional[bool] = None, text: bool = False) -> Any:
        """Calls the API directly, for anything this client has no method for.

        ``nc.request("GET", "/v1/apps")``. ``query`` values that are ``None``
        or empty are left out; a list repeats the name. ``safe`` says whether the call may be sent
        again after a failure; by default everything but a POST without an
        idempotency key. With ``text`` the answer comes back as a string.
        """
        url = self.server + path
        if query:
            pairs = [(k, _plain(x)) for k, v in query.items() for x in (v if isinstance(v, (list, tuple)) else [v]) if x is not None and x != ""]
            if pairs:
                url += ("&" if "?" in url else "?") + urllib.parse.urlencode(pairs)
        headers = {"Authorization": "Bearer " + self._key, "Accept": "*/*" if text else "application/json", "User-Agent": self.user_agent}
        payload = None
        if body is not None:
            payload = json.dumps(body, ensure_ascii=False, separators=(",", ":")).encode()
            headers["Content-Type"] = "application/json"
        if idempotency_key:
            headers["Idempotency-Key"] = idempotency_key
        if safe is None:
            safe = method != "POST" or bool(idempotency_key)

        attempt = 0
        while True:
            try:
                return self._once(method, url, headers, payload, text)
            except NotifyCenterError as e:
                retry = e.status == 0 or e.status in _RETRY_STATUS
                if not retry or not safe or attempt >= self.retries:
                    raise
                wait = 0.25 * (2 ** attempt)
                if e.status == 429:
                    wait = max(wait, min(e.retry_after or 1, 30))
                time.sleep(wait)
                attempt += 1

    def _once(self, method: str, url: str, headers: Mapping[str, str], payload: Optional[bytes], text: bool) -> Any:
        req = urllib.request.Request(url, data=payload, headers=dict(headers), method=method)
        try:
            with self._opener.open(req, timeout=self.timeout) as res:
                status = res.status
                raw = res.read()
        except urllib.error.HTTPError as e:
            raw = e.read()
            if 300 <= e.code < 400:
                to = e.headers.get("Location") or "another address"
                raise NotifyCenterError("The server redirects to %s; use the address it redirects to" % to, e.code, "redirect") from None
            err: JSON = {}
            try:
                err = json.loads(raw.decode("utf-8", "replace")).get("error") or {}
            except (ValueError, AttributeError):
                pass
            after = 0.0
            try:
                after = float(e.headers.get("Retry-After") or 0)
            except ValueError:
                pass
            raise NotifyCenterError(err.get("message") or e.reason or "HTTP %d" % e.code, e.code, err.get("code") or "", err.get("fields") or [], after) from None
        except (socket.timeout, TimeoutError) as e:
            raise NotifyCenterError("No answer within %g seconds" % self.timeout, 0, "timeout") from e
        except urllib.error.URLError as e:
            if isinstance(e.reason, (socket.timeout, TimeoutError)):
                raise NotifyCenterError("No answer within %g seconds" % self.timeout, 0, "timeout") from e
            raise NotifyCenterError(str(e.reason), 0, "network") from e
        except (OSError, http.client.HTTPException) as e:
            raise NotifyCenterError(str(e) or type(e).__name__, 0, "network") from e
        if text:
            return raw.decode("utf-8")
        if not raw:
            return None
        try:
            return json.loads(raw.decode("utf-8"))
        except ValueError as e:
            raise NotifyCenterError("The server sent an answer that is not JSON", status, "bad_answer") from e
