// End-to-end test against a running NotifyCenter server. CI starts one and
// sets NC_E2E_SERVER, NC_E2E_KEY (public key) and NC_E2E_SECRET (secret
// key); without them the test is skipped.
import 'dart:async';
import 'dart:convert';
import 'dart:io';
import 'dart:ui' show TextDirection;

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:notifycenter/notifycenter.dart';

final _env = Platform.environment;
final _server = _env['NC_E2E_SERVER'];
final _key = _env['NC_E2E_KEY'];
final _secret = _env['NC_E2E_SECRET'];
final _skip = _server == null || _key == null || _secret == null
    ? 'set NC_E2E_SERVER, NC_E2E_KEY and NC_E2E_SECRET to run against a server'
    : false;

Future<String> publish(Map<String, Object?> body) async {
  final res = await http.post(
    Uri.parse('$_server/v1/notifications'),
    headers: {'Authorization': 'Bearer $_secret', 'Content-Type': 'application/json'},
    body: jsonEncode(body),
  );
  expect(res.statusCode, 201, reason: res.body);
  return (jsonDecode(res.body) as Map<String, dynamic>)['id'] as String;
}

NotifyCenterClient client(String user, {bool realtime = false}) => NotifyCenterClient(
      server: Uri.parse(_server!),
      publicKey: _key!,
      user: user,
      platform: 'android',
      locale: 'fa-IR',
      version: '2.1.0',
      realtime: realtime,
      flushDelay: const Duration(hours: 1),
    );

Future<void> waitFor(bool Function() done, {Duration timeout = const Duration(seconds: 10)}) async {
  final end = DateTime.now().add(timeout);
  while (!done()) {
    if (DateTime.now().isAfter(end)) fail('timed out');
    await Future<void>.delayed(const Duration(milliseconds: 50));
  }
}

void main() {
  // flutter_test can install an HTTP override that answers every request
  // with 400; this test needs the real network.
  HttpOverrides.global = null;
  final user = 'flutter-${DateTime.now().microsecondsSinceEpoch}';

  test('receives targeted, translated notifications and syncs state', () async {
    final id = await publish({
      'display': 'toast',
      'level': 'success',
      'title': 'Order received',
      'body': 'Order **#1042** is on its way.',
      'format': 'markdown',
      'translations': {
        'fa': {'title': 'سفارش دریافت شد', 'body': 'سفارش **۱۰۴۲** در راه است.'},
      },
      'actions': [
        {'id': 'track', 'label': 'Track', 'url': 'https://example.com/track'},
      ],
      'target': {
        'users': [user],
        'platforms': ['android'],
        'minVersion': '2.0',
      },
    });
    await publish({'title': 'iOS only', 'target': {'platforms': ['ios'], 'users': [user]}});

    final c = client(user);
    await c.refresh();
    expect(c.lastError, isNull);
    final item = c.snapshot.find(id);
    expect(item, isNotNull);
    expect(c.items.where((i) => i.title == 'iOS only'), isEmpty);
    expect(item!.title, 'سفارش دریافت شد');
    expect(item.direction, TextDirection.rtl);
    expect(item.html, contains('<strong>۱۰۴۲</strong>'));
    expect(item.actions.single.id, 'track');
    expect(item.isUnread, isTrue);

    c.markRead(id);
    await c.flush();
    c.dispose();

    final again = client(user);
    await again.refresh();
    expect(again.snapshot.find(id)!.state.read, isTrue);
    expect(again.snapshot.find(id)!.state.seen, isTrue);
    again.dispose();
  }, skip: _skip);

  test('markAllRead and dismiss reach the server', () async {
    final a = await publish({'title': 'A', 'target': {'users': [user]}});
    final b = await publish({'title': 'B', 'target': {'users': [user]}});
    final c = client(user);
    await c.refresh();
    await c.markAllRead();
    c.dismiss(b);
    await c.flush();
    c.dispose();

    final again = client(user);
    await again.refresh();
    expect(again.snapshot.find(a)!.state.read, isTrue);
    expect(again.snapshot.find(b), isNull, reason: 'dismissed notifications are not listed');
    expect(again.unread, 0);
    again.dispose();
  }, skip: _skip);

  test('the live stream delivers new notifications quickly', () async {
    final c = client(user, realtime: true);
    await c.start();
    await waitFor(() => c.streaming);
    final arrived = Completer<NotifyItem>();
    final sub = c.onNotification.listen((i) {
      if (!arrived.isCompleted) arrived.complete(i);
    });
    final started = DateTime.now();
    final id = await publish({'title': 'Live!', 'display': 'banner', 'target': {'users': [user]}});
    final item = await arrived.future.timeout(const Duration(seconds: 10));
    expect(item.id, id);
    expect(item.display, NotifyDisplay.banner);
    expect(DateTime.now().difference(started), lessThan(const Duration(seconds: 5)));
    await sub.cancel();
    c.dispose();
  }, skip: _skip);

  test('registers an FCM token and reads the push config', () async {
    final c = client('$user-push');
    final config = await c.pushConfig();
    expect(config.webPush, isTrue);
    expect(config.fcm, isFalse); // no Firebase credentials on the CI server
    expect(await c.registerPushToken('e2e-token-${DateTime.now().microsecondsSinceEpoch}'), isFalse);
    expect(await c.unregisterPushToken(), isTrue);
    // Without a Telegram bot the link cannot be made.
    await expectLater(c.telegramLink(), throwsA(isA<NotifyCenterException>()));
    c.dispose();
  }, skip: _skip);
}
