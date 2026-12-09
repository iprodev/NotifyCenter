"""The client against a small server of our own: what it sends, and what
it does with errors, timeouts and retries.

    python -m unittest discover -s tests -v
"""

import hashlib
import hmac
import json
import os
import sys
import threading
import time
import unittest
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from notifycenter import NotifyCenter, NotifyCenterError, __version__, user_hash  # noqa: E402


class Fake:
    """Answers from a list and remembers what it was asked."""

    def __init__(self):
        self.answers = []
        self.calls = []
        fake = self

        class Handler(BaseHTTPRequestHandler):
            protocol_version = "HTTP/1.1"

            def log_message(self, *args):
                pass

            def handle_one(self):
                length = int(self.headers.get("Content-Length") or 0)
                raw = self.rfile.read(length) if length else b""
                fake.calls.append({"method": self.command, "path": self.path, "headers": dict(self.headers), "body": json.loads(raw) if raw else None})
                a = fake.answers.pop(0) if len(fake.answers) > 1 else fake.answers[0]
                if a.get("sleep"):
                    time.sleep(a["sleep"])
                body = a.get("body", {})
                data = body.encode() if isinstance(body, str) else json.dumps(body).encode()
                status = a.get("status", 200)
                self.send_response(status)
                for k, v in a.get("headers", {}).items():
                    self.send_header(k, v)
                if status == 204:
                    data = b""
                try:
                    self.send_header("Content-Length", str(len(data)))
                    self.end_headers()
                    self.wfile.write(data)
                except OSError:
                    pass  # the client gave up waiting, as the timeout test wants

            do_GET = do_POST = do_PUT = do_PATCH = do_DELETE = handle_one

        self.httpd = ThreadingHTTPServer(("127.0.0.1", 0), Handler)
        self.url = "http://127.0.0.1:%d" % self.httpd.server_address[1]
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()

    def close(self):
        self.httpd.shutdown()
        self.httpd.server_close()


class ClientTest(unittest.TestCase):
    def setUp(self):
        self.fake = Fake()
        self.addCleanup(self.fake.close)

    def client(self, **options):
        return NotifyCenter(self.fake.url + "/", "sk_test", **options)

    def test_sends_the_key_json_and_the_idempotency_key(self):
        self.fake.answers = [{"status": 201, "body": {"id": "n1", "title": "سلام"}}]
        n = self.client().publish({"title": "سلام"}, idempotency_key="order-1")
        self.assertEqual(n["id"], "n1")
        c = self.fake.calls[0]
        self.assertEqual((c["method"], c["path"]), ("POST", "/v1/notifications"))
        self.assertEqual(c["headers"]["Authorization"], "Bearer sk_test")
        self.assertEqual(c["headers"]["Content-Type"], "application/json")
        self.assertEqual(c["headers"]["Idempotency-Key"], "order-1")
        self.assertEqual(c["headers"]["User-Agent"], "notifycenter-python/" + __version__)
        self.assertEqual(c["body"], {"title": "سلام"})

    def test_the_app_goes_where_each_call_wants_it(self):
        self.fake.answers = [{"body": {"items": [], "nextCursor": "", "props": {}, "notifications": []}}]
        nc = self.client(app="shop")
        nc.publish({"title": "a"})
        nc.publish({"title": "a", "app": "blog"})
        nc.list(status="active", limit=5)
        nc.send_to_user("user 1/x", {"title": "a", "push": False})
        nc.set_properties(42, {"plan": "pro"}, app="other")
        nc.track(42, "purchase", {"plan": "pro"}, 29)
        nc.track_events(42, [{"name": "signup"}], app="blog")
        nc.segments.list(count=1)
        nc.funnels.get("f1", days=7)
        nc.broadcast("all", {"title": "a", "app": "shop"})
        nc.broadcast(["a", "b"], {"title": "a"})
        nc.analytics(from_day="2026-12-01", to_day="2026-12-07")
        p1, p2, lst, user, props, t1, t2, segs, funnel, b1, b2, an = self.fake.calls
        self.assertEqual(p1["body"], {"title": "a", "app": "shop"})
        self.assertEqual(p2["body"], {"title": "a", "app": "blog"})
        self.assertEqual(lst["path"], "/v1/notifications?app=shop&status=active&limit=5")
        self.assertEqual(user["path"], "/v1/users/user%201%2Fx/notifications?app=shop")
        self.assertEqual(user["body"], {"title": "a", "push": False})
        self.assertEqual((props["method"], props["path"]), ("PUT", "/v1/users/42/properties?app=other"))
        self.assertEqual(t1["body"], {"user": "42", "name": "purchase", "props": {"plan": "pro"}, "value": 29, "app": "shop"})
        self.assertEqual(t2["body"], {"user": "42", "events": [{"name": "signup"}], "app": "blog"})
        self.assertEqual(segs["path"], "/v1/segments?app=shop&count=1")
        self.assertEqual(funnel["path"], "/v1/funnels/f1?days=7")
        self.assertEqual(b1["body"], {"title": "a", "allApps": True})
        self.assertEqual(b2["body"], {"title": "a", "apps": ["a", "b"]})
        self.assertEqual(an["path"], "/v1/analytics?app=shop&from=2026-12-01&to=2026-12-07")

    def test_breakdowns_repeat_where_in_the_query(self):
        self.fake.answers = [{"body": {"rows": [], "props": [{"key": "lang"}]}}]
        nc = self.client(app="shop")
        nc.event_breakdown("practice: a", by="lang", where={"collection": "b_colours", "level": 2.0}, days=7)
        self.assertEqual(nc.event_props("practice"), [{"key": "lang"}])
        nc.export_csv("event", event="practice", by="lang", where={"installed": True})
        self.assertEqual(self.fake.calls[0]["path"], "/v1/analytics/events/practice%3A%20a?app=shop&by=lang&where=collection%3Ab_colours&where=level%3A2&days=7")
        self.assertEqual(self.fake.calls[1]["path"], "/v1/analytics/events/practice/props?app=shop")
        self.assertEqual(self.fake.calls[2]["path"], "/v1/export?app=shop&what=event&event=practice&by=lang&where=installed%3Atrue")

    def test_without_an_app_nothing_is_added(self):
        self.fake.answers = [{"body": {"items": [], "nextCursor": ""}}]
        nc = self.client()
        nc.list()
        nc.send(7, "T", "B", {"display": "toast", "target": {"platforms": ["web"]}})
        self.assertEqual(self.fake.calls[0]["path"], "/v1/notifications")
        self.assertEqual(self.fake.calls[1]["body"], {"display": "toast", "title": "T", "body": "B", "target": {"platforms": ["web"], "users": ["7"]}})

    def test_all_follows_the_cursor(self):
        self.fake.answers = [{"body": {"items": [{"id": "a"}, {"id": "b"}], "nextCursor": "c1"}}, {"body": {"items": [{"id": "c"}], "nextCursor": ""}}]
        self.assertEqual([n["id"] for n in self.client().all(status="active")], ["a", "b", "c"])
        self.assertEqual(self.fake.calls[1]["path"], "/v1/notifications?status=active&cursor=c1")

    def test_an_error_answer_becomes_an_exception(self):
        self.fake.answers = [{"status": 422, "body": {"error": {"code": "invalid_input", "message": "Some fields are invalid.", "fields": [{"field": "title", "message": "is required"}]}}}]
        with self.assertRaises(NotifyCenterError) as cm:
            self.client().publish({})
        e = cm.exception
        self.assertEqual((e.status, e.code, e.not_found), (422, "invalid_input", False))
        self.assertEqual(e.fields, [{"field": "title", "message": "is required"}])
        self.assertIn("title: is required", str(e))
        self.assertEqual(len(self.fake.calls), 1)
        self.fake.answers = [{"status": 404, "body": "<html>nginx</html>"}]
        with self.assertRaises(NotifyCenterError) as cm:
            self.client().get("x")
        self.assertTrue(cm.exception.not_found)
        self.assertEqual(cm.exception.code, "")

    def test_reads_are_tried_again_a_plain_post_is_not(self):
        busy = {"status": 503, "body": {"error": {"code": "unavailable", "message": "busy"}}}
        self.fake.answers = [busy, busy, {"body": {"id": "n1"}}]
        self.assertEqual(self.client().get("n1")["id"], "n1")
        self.assertEqual(len(self.fake.calls), 3)

        self.fake.calls.clear()
        self.fake.answers = [busy, {"body": {"id": "n1"}}]
        with self.assertRaises(NotifyCenterError):
            self.client().publish({"title": "a"})
        self.assertEqual(len(self.fake.calls), 1, "a POST that may have worked is not sent twice")

        self.fake.calls.clear()
        self.fake.answers = [busy, {"status": 201, "body": {"id": "n1"}}]
        self.assertEqual(self.client().publish({"title": "a"}, idempotency_key="k")["id"], "n1")
        self.assertEqual(len(self.fake.calls), 2)

        self.fake.calls.clear()
        self.fake.answers = [busy]
        with self.assertRaises(NotifyCenterError):
            self.client(retries=1).get("n1")
        self.assertEqual(len(self.fake.calls), 2)

    def test_network_errors_and_timeouts(self):
        down = NotifyCenter("http://127.0.0.1:1", "k", retries=0)
        with self.assertRaises(NotifyCenterError) as cm:
            down.get("n1")
        self.assertEqual((cm.exception.status, cm.exception.code), (0, "network"))

        self.fake.answers = [{"sleep": 0.5, "body": {}}]
        with self.assertRaises(NotifyCenterError) as cm:
            self.client(timeout=0.1, retries=1).get("n1")
        self.assertEqual(cm.exception.code, "timeout")
        self.assertEqual(len(self.fake.calls), 2)

    def test_a_redirect_is_an_error_that_names_the_address(self):
        self.fake.answers = [{"status": 301, "body": "", "headers": {"Location": "https://notify.example.com/v1/notifications"}}]
        with self.assertRaises(NotifyCenterError) as cm:
            self.client().list()
        self.assertEqual(cm.exception.code, "redirect")
        self.assertIn("https://notify.example.com", str(cm.exception))
        self.assertEqual(len(self.fake.calls), 1)

    def test_export_csv_returns_text_and_delete_returns_nothing(self):
        self.fake.answers = [{"body": "﻿day,visitors\n2026-12-01,5\n", "headers": {"Content-Type": "text/csv"}}, {"status": 204}]
        nc = self.client(app="shop")
        self.assertIn("day,visitors", nc.export_csv("days", days=7))
        self.assertEqual(self.fake.calls[0]["path"], "/v1/export?app=shop&what=days&days=7")
        self.assertIsNone(nc.delete("n1"))

    def test_user_hash_is_hmac_sha256_in_hex(self):
        self.assertEqual(user_hash("signing-secret", 42), hmac.new(b"signing-secret", b"42", hashlib.sha256).hexdigest())
        self.assertEqual(user_hash("کلید", "کاربر"), hmac.new("کلید".encode(), "کاربر".encode(), hashlib.sha256).hexdigest())

    def test_the_constructor_checks_its_arguments(self):
        with self.assertRaises(ValueError):
            NotifyCenter("", "k")
        with self.assertRaises(ValueError):
            NotifyCenter("https://x", "")
        self.assertEqual(NotifyCenter("https://x///", "k").server, "https://x")


if __name__ == "__main__":
    unittest.main()
