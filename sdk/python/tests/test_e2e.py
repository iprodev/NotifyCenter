"""The client against a real NotifyCenter.

Set NC_E2E_SERVER and NC_E2E_ADMIN (the admin token); the test makes an
app of its own and removes it at the end.
"""

import os
import sys
import time
import unittest
import uuid

sys.path.insert(0, os.path.join(os.path.dirname(__file__), ".."))

from notifycenter import NotifyCenter, NotifyCenterError  # noqa: E402

SERVER = os.environ.get("NC_E2E_SERVER")
ADMIN = os.environ.get("NC_E2E_ADMIN")


@unittest.skipUnless(SERVER and ADMIN, "set NC_E2E_SERVER and NC_E2E_ADMIN to run")
class E2ETest(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        cls.app_id = "py-e2e-" + uuid.uuid4().hex[:6]
        cls.admin = NotifyCenter(SERVER, ADMIN, app=cls.app_id)
        app = cls.admin.request("POST", "/v1/apps", body={"id": cls.app_id, "name": "Python E2E", "requireSignedUsers": False, "analytics": {"enabled": True}})
        cls.nc = NotifyCenter(SERVER, app["secretKey"])

    @classmethod
    def tearDownClass(cls):
        cls.admin.request("DELETE", "/v1/apps/" + cls.app_id)

    def test_1_notifications(self):
        nc = self.nc
        n = nc.publish({"title": "Hello", "body": "From **Python**", "format": "markdown", "display": "toast", "level": "success",
                        "url": "https://example.com/x", "data": {"order": 7}, "translations": {"fa": {"title": "سلام"}}, "ttl": 3600}, idempotency_key="py-1")
        self.assertEqual((n["title"], n["app"], n["status"]), ("Hello", self.app_id, "active"))
        self.assertTrue(n["endsAt"])
        self.assertEqual(nc.publish({"title": "Hello"}, idempotency_key="py-1")["id"], n["id"], "the idempotency key returns the first one")

        self.assertEqual(nc.get(n["id"])["translations"]["fa"]["title"], "سلام")
        self.assertEqual(nc.update(n["id"], {"title": "Hello again", "priority": 5})["title"], "Hello again")
        self.assertEqual(nc.archive(n["id"])["status"], "archived")
        self.assertEqual(nc.unarchive(n["id"])["status"], "active")
        self.assertEqual(nc.preview({"title": "Hi {{name|there}}", "body": "x"}, locale="fa")["title"], "Hi there")

        nc.send([1, "2"], "For two", "Text")
        nc.send(3, "For one")
        page = nc.list(limit=2)
        self.assertEqual(len(page["items"]), 2)
        self.assertTrue(page["nextCursor"])
        self.assertEqual(sorted(x["title"] for x in nc.all(limit=2)), ["For one", "For two", "Hello again"])
        self.assertEqual(len(nc.list(q="two")["items"]), 1)

        nc.delete(n["id"])
        with self.assertRaises(NotifyCenterError) as cm:
            nc.get(n["id"])
        self.assertTrue(cm.exception.not_found)
        self.assertEqual(cm.exception.code, "not_found")
        with self.assertRaises(NotifyCenterError) as cm:
            nc.publish({"titel": "typo"})
        self.assertEqual((cm.exception.status, cm.exception.code), (400, "bad_json"))
        with self.assertRaises(NotifyCenterError) as cm:
            nc.publish({"title": ""})
        self.assertEqual(cm.exception.status, 422)
        self.assertTrue(any(f["field"] == "title" for f in cm.exception.fields))

    def test_2_one_user(self):
        nc = self.nc
        n = nc.send_to_user(42, {"title": "Your order shipped", "push": False})
        self.assertEqual((n["target"]["users"], n["push"]), (["42"], False))
        pushed = nc.send_to_user("42", {"title": "With push"}, idempotency_key="py-user-1")
        self.assertTrue(pushed["push"])

        self.assertEqual(nc.devices(42), [])
        self.assertEqual(nc.delete_devices(42), 0)

        self.assertEqual(nc.set_properties(42, {"name": "Sara", "plan": "pro", "seats": 3, "trial": True}), {"name": "Sara", "plan": "pro", "seats": 3, "trial": True})
        self.assertEqual(nc.set_properties(42, {"plan": None, "trial": None}), {"name": "Sara", "seats": 3})
        self.assertEqual(nc.properties(42), {"name": "Sara", "seats": 3})
        self.assertEqual(nc.preview({"title": "Hi {{name|there}}"}, user=42)["title"], "Hi Sara")

        got = nc.set_email(42, "Sara@Example.com", locale="fa")
        self.assertTrue(got["subscribed"])
        self.assertNotEqual(got["email"], "sara@example.com", "the address comes back hidden")
        self.assertTrue(nc.email(42)["email"].endswith("@example.com"))
        self.assertEqual(len([d for d in nc.devices(42) if d["kind"] == "email"]), 1)
        self.assertEqual(nc.delete_email(42), 1)
        self.assertEqual(nc.email(42)["email"], "")

        report = nc.deliveries(pushed["id"], limit=10)
        self.assertIsInstance(report["summary"]["total"], int)
        self.assertIsInstance(report["items"], list)

    def test_3_statistics(self):
        nc = self.nc
        self.assertEqual(nc.track(42, "purchase", {"plan": "pro"}, 29)["accepted"], 1)
        self.assertEqual(nc.track_events(43, [{"name": "signup"}, {"name": "purchase", "value": 10}])["accepted"], 2)

        self.assertEqual(nc.analytics(days=7)["app"], self.app_id)
        self.assertIsInstance(nc.retention(weeks=4)["weeks"], list)
        self.assertTrue(nc.export_csv("days", days=7).lstrip("﻿").lower().startswith("day,"))
        self.assertIn("title", nc.export_csv("notifications").lower())

        # Events by property.
        nc.track_events(44, [{"name": "practice", "props": {"lang": "fa", "level": 2}}, {"name": "practice", "props": {"lang": "ar", "level": 1}},
                             {"name": "practice: b_colours"}])
        time.sleep(1.5)  # statistics are written every second
        b = nc.event_breakdown("practice", by="lang", where={"level": 2}, days=7)
        self.assertEqual([(r["value"], r["hits"]) for r in b["rows"]], [("fa", 1)])
        self.assertEqual(len(b["days"]), 7)
        self.assertEqual(nc.event_breakdown("practice", prefix=True)["total"]["hits"], 3)
        self.assertEqual(sorted(k["key"] for k in nc.event_props("practice")), ["lang", "level"])
        self.assertTrue(nc.export_csv("event", event="practice", by="lang").lstrip("\ufeff").startswith("lang,count,visitors,value"))
        self.assertEqual(nc.segments.preview({"rules": {"conditions": [{"type": "did", "event": "practice", "props": {"lang": "fa"}, "days": 7}]}})["users"], 1)

        rules = {"match": "all", "conditions": [{"type": "did", "event": "purchase", "days": 30}]}
        seg = nc.segments.create({"name": "Buyers", "rules": rules})
        self.assertIsInstance(nc.segments.preview({"rules": rules})["users"], int)
        self.assertEqual(nc.segments.update(seg["id"], {"name": "Customers"})["name"], "Customers")
        got = nc.segments.get(seg["id"], users=5)
        self.assertEqual(got["segment"]["id"], seg["id"])
        self.assertIsInstance(got["users"], list)
        self.assertEqual([s["name"] for s in nc.segments.list(count=1)], ["Customers"])
        nc.segments.delete(seg["id"])
        self.assertEqual(nc.segments.list(), [])

        auto = nc.automations.create({"name": "Welcome", "trigger": {"type": "event", "event": "signup", "props": {"plan": "pro"}}, "delayMinutes": 5,
                                      "unless": "purchase", "unlessMatch": "prefix", "unlessProps": {"plan": "pro"},
                                      "notification": {"title": "Welcome {{name|}}"}, "steps": [{"delayMinutes": 1440, "notification": {"title": "A tip"}}]})
        self.assertEqual(len(auto["steps"]), 1)
        self.assertEqual((auto["trigger"]["props"], auto["unlessMatch"], auto["unlessProps"]), ({"plan": "pro"}, "prefix", {"plan": "pro"}))
        self.assertFalse(nc.automations.update(auto["id"], {"enabled": False})["enabled"])
        self.assertEqual(nc.automations.get(auto["id"])["name"], "Welcome")
        self.assertEqual(len(nc.automations.list()), 1)
        nc.automations.delete(auto["id"])

        steps = [{"type": "page", "path": "/pricing"}, {"type": "event", "event": "purchase"}]
        funnel = nc.funnels.create({"name": "Buying", "steps": steps})
        self.assertEqual(len(nc.funnels.get(funnel["id"], days=7)["result"]["visitors"]), 2)
        self.assertEqual(len(nc.funnels.preview({"steps": steps}, days=7)["result"]["visitors"]), 2)
        self.assertEqual(nc.funnels.update(funnel["id"], {"name": "Checkout", "steps": steps})["name"], "Checkout")
        self.assertEqual(len(nc.funnels.list()), 1)
        nc.funnels.delete(funnel["id"])

    def test_4_ab_tests_and_conversions(self):
        nc = self.nc
        n = nc.publish({"title": "A title", "variants": [{"title": "B title"}, {"title": "C title"}]})
        rep = nc.variants(n["id"])
        self.assertEqual([v["name"] for v in rep["items"]], ["A", "B", "C"])
        self.assertIsNone(rep["leader"])
        picked = nc.pick_variant(n["id"], 1)
        self.assertEqual(picked["title"], "B title")
        self.assertFalse(picked.get("variants"))
        conv = nc.conversions(n["id"])
        self.assertEqual((conv["conversions"], conv["enabled"]), (0, True))

    def test_5_the_admin_token_with_an_app(self):
        admin = self.admin
        n = admin.publish({"title": "From the admin"})
        self.assertEqual(n["app"], self.app_id)
        self.assertTrue(any(x["id"] == n["id"] for x in admin.list(q="From the admin")["items"]))
        self.assertEqual(admin.send_to_user(7, {"title": "One user", "push": False})["app"], self.app_id)
        self.assertEqual(admin.set_properties(7, {"city": "Erbil"}), {"city": "Erbil"})
        self.assertIsInstance(admin.delete_analytics(7), int)
        self.assertEqual(admin.properties(7), {}, "the properties went with the statistics")
        made = admin.broadcast([self.app_id], {"title": "Everywhere"}, idempotency_key="py-b-1")
        self.assertEqual([m["app"] for m in made], [self.app_id])
        self.assertTrue(any(a["id"] == self.app_id for a in admin.request("GET", "/v1/apps")["items"]))


if __name__ == "__main__":
    unittest.main()
