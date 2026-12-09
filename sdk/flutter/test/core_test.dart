import 'dart:convert';
import 'dart:ui' show TextDirection;

import 'package:flutter_test/flutter_test.dart';
import 'package:notifycenter/notifycenter.dart';

import 'helpers.dart';

void main() {
  group('NotifyItem', () {
    test('parses the server format', () {
      final item = NotifyItem.fromJson(itemJson(
        'n1',
        display: 'banner',
        level: 'warning',
        title: 'تعمیرات',
        dir: 'rtl',
        html: '<p>x</p>',
        text: 'x',
        actions: [
          {'id': 'go', 'label': 'Go', 'url': 'https://e.com'},
          {'id': 'later', 'label': 'Later'},
        ],
        data: {'duration': 3000},
        state: {'seen': true},
      ));
      expect(item.display, NotifyDisplay.banner);
      expect(item.level, NotifyLevel.warning);
      expect(item.direction, TextDirection.rtl);
      expect(item.actions.first.url, 'https://e.com');
      expect(item.actions.last.url, isNull);
      expect(item.data['duration'], 3000);
      expect(item.state.seen, isTrue);
      expect(item.state.read, isFalse);
      expect(item.createdAt, DateTime.utc(2026, 3, 1, 12));
    });

    test('falls back on unknown values', () {
      final item = NotifyItem.fromJson({'id': 'x', 'display': 'popup', 'level': 'fatal'});
      expect(item.display, NotifyDisplay.inbox);
      expect(item.level, NotifyLevel.info);
      expect(item.actions, isEmpty);
    });

    test('snapshot views', () {
      final snap = InboxSnapshot(loaded: true, items: [
        NotifyItem.fromJson(itemJson('a', createdAt: '2026-03-01T10:00:00Z')),
        NotifyItem.fromJson(itemJson('b', createdAt: '2026-03-02T10:00:00Z', state: {'read': true})),
        NotifyItem.fromJson(itemJson('t', display: 'toast')),
        NotifyItem.fromJson(itemJson('ban', display: 'banner', inbox: false)),
        NotifyItem.fromJson(itemJson('m', display: 'modal', inbox: false, state: {'clicked': true})),
        NotifyItem.fromJson(itemJson('m2', display: 'modal', inbox: false, dismissible: false, state: {'clicked': true})),
      ]);
      expect(snap.inbox.map((i) => i.id), ['b', 't', 'a']);
      expect(snap.unread, 2);
      expect(snap.banners.map((i) => i.id), ['ban']);
      expect(snap.pendingToasts.map((i) => i.id), ['t']);
      expect(snap.pendingModals.map((i) => i.id), ['m2']);
    });
  });

  group('NotifyHtml', () {
    test('parses the body subset', () {
      final nodes = NotifyHtml.parse(
          '<p>Hi <strong>there</strong> &amp; <a href="https://e.com/?a=1&amp;b=2">link</a></p><ul><li>one</li><li>two<br>lines</li></ul>');
      expect(nodes, hasLength(2));
      final p = nodes[0] as NotifyElement;
      expect(p.tag, 'p');
      final a = p.children.whereType<NotifyElement>().firstWhere((e) => e.tag == 'a');
      expect(a.attributes['href'], 'https://e.com/?a=1&b=2');
      expect(NotifyHtml.textOf(nodes), 'Hi there & link\none\ntwo\nlines');
    });

    test('decodes entities', () {
      expect(NotifyHtml.decode('&lt;b&gt; &#39;x&#34; &#x1F600; &unknown;'), "<b> 'x\" 😀 &unknown;");
    });

    test('keeps text of unknown tags and survives broken markup', () {
      expect(NotifyHtml.textOf(NotifyHtml.parse('<span>a</span><p>b')), 'ab');
      expect(NotifyHtml.textOf(NotifyHtml.parse('a < b')), 'a < b');
    });
  });

  group('NotifyCenterStrings', () {
    test('picks languages by base tag', () {
      expect(NotifyCenterStrings.forLocale('fa-IR').title, 'اعلان‌ها');
      expect(NotifyCenterStrings.forLocale('ckb').rtl, isTrue);
      expect(NotifyCenterStrings.forLocale('sv_SE').title, 'Aviseringar');
      expect(NotifyCenterStrings.forLocale('fr-CA').markAllRead, 'Tout marquer comme lu');
      expect(NotifyCenterStrings.forLocale('zh-Hans-CN').title, '通知');
      expect(NotifyCenterStrings.uk.unread(3), 'Непрочитаних: 3');
      expect(NotifyCenterStrings.forLocale('xx').title, 'Notifications');
    });

    test('formats numbers and relative times', () {
      final now = DateTime(2026, 3, 1, 12);
      expect(NotifyCenterStrings.fa.unread(12), '۱۲ خوانده‌نشده');
      expect(NotifyCenterStrings.ckb.number(305), '٣٠٥');
      expect(NotifyCenterStrings.en.timeAgo(now, now: now), 'now');
      expect(NotifyCenterStrings.en.timeAgo(now.subtract(const Duration(minutes: 5)), now: now), '5 min ago');
      expect(NotifyCenterStrings.fa.timeAgo(now.subtract(const Duration(hours: 3)), now: now), '۳ ساعت پیش');
      expect(NotifyCenterStrings.en.timeAgo(now.subtract(const Duration(days: 15)), now: now), '2 w ago');
    });
  });

  group('parseSse', () {
    test('splits events and ignores comments', () async {
      final bytes = Stream.fromIterable([
        utf8.encode('retry: 5000\nevent: ready\ndata: {"pollAfter":60}\n\n: ping\n\n'),
        utf8.encode('event: changed\ndata: a\ndata: b\n\n'),
      ]);
      Duration? retry;
      final events = await parseSse(bytes, onRetry: (d) => retry = d).toList();
      expect(events.map((e) => e.event), ['ready', 'changed']);
      expect(events.first.data, '{"pollAfter":60}');
      expect(events.last.data, 'a\nb');
      expect(retry, const Duration(seconds: 5));
    });
  });
}
