import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:notifycenter/notifycenter.dart';

import 'helpers.dart';

NotifyCenterClient newClient(
  FakeServer server, {
  bool realtime = false,
  http.Client Function()? streamClientFactory,
}) =>
    NotifyCenterClient(
      server: Uri.parse('https://nc.test/base/'),
      publicKey: 'pk_test',
      user: 'u1',
      platform: 'android',
      locale: 'fa-IR',
      version: '1.2.0',
      tags: const ['pro', 'beta'],
      realtime: realtime,
      httpClient: server.client,
      streamClientFactory: streamClientFactory,
      flushDelay: const Duration(hours: 1),
    );

void main() {
  test('fetches the inbox with the client context', () async {
    final server = FakeServer()
      ..items = [
        itemJson('a'),
        itemJson('b', state: {'read': true}),
        itemJson('t', display: 'toast'),
      ];
    final client = newClient(server);
    var notified = 0;
    client.addListener(() => notified++);

    await client.refresh();

    expect(client.loaded, isTrue);
    expect(client.items, hasLength(3));
    expect(client.unread, 2);
    expect(notified, greaterThan(0));
    final req = server.requestsTo('/v1/inbox');
    final q = req.single.url.queryParameters;
    expect(req.single.url.path, '/base/v1/inbox');
    expect(q['user'], 'u1');
    expect(q['platform'], 'android');
    expect(q['locale'], 'fa-IR');
    expect(q['version'], '1.2.0');
    expect(q['tags'], 'pro,beta');
    expect(req.single.headers['X-App-Key'], 'pk_test');
    client.dispose();
  });

  test('revalidates with the ETag and keeps the data on 304', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final client = newClient(server);
    await client.refresh();
    await client.refresh();
    final reqs = server.requests.where((r) => r.url.path.endsWith('/v1/inbox')).toList();
    expect(reqs, hasLength(2));
    expect(reqs.last.headers['If-None-Match'], 'W/"1"');
    expect(client.items, hasLength(1));
    client.dispose();
  });

  test('applies events locally and sends them in a batch', () async {
    final server = FakeServer()..items = [itemJson('a'), itemJson('b'), itemJson('c')];
    final client = newClient(server);
    await client.refresh();

    client.markRead('a');
    client.dismiss('b');
    client.click('c');
    client.markRead('a'); // already read: no second event
    expect(client.snapshot.find('a')!.state.read, isTrue);
    expect(client.snapshot.find('b')!.state.dismissed, isTrue);
    expect(client.snapshot.find('c')!.state.clicked, isTrue);
    expect(client.unread, 0);

    await client.flush();
    final events = server.requests.where((r) => r.url.path.endsWith('/v1/inbox/events')).toList();
    expect(events, hasLength(1));
    expect(events.single.url.queryParameters['key'], 'pk_test');
    final body = jsonDecode(events.single.body) as Map<String, dynamic>;
    expect(body['user'], 'u1');
    expect(body['events'], [
      {'id': 'a', 'type': 'read'},
      {'id': 'b', 'type': 'dismiss'},
      {'id': 'c', 'type': 'click'},
    ]);
    client.dispose();
  });

  test('unsent changes survive a refresh with stale server data', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final client = newClient(server);
    await client.refresh();
    client.markRead('a');
    server.etag = 'W/"2"';
    await client.refresh();
    expect(client.snapshot.find('a')!.state.read, isTrue);
    client.dispose();
  });

  test('markAllRead updates locally and posts read-all', () async {
    final server = FakeServer()..items = [itemJson('a'), itemJson('b')];
    final client = newClient(server);
    await client.refresh();
    await client.markAllRead();
    expect(client.unread, 0);
    final req = server.requests.singleWhere((r) => r.url.path.endsWith('/v1/inbox/read-all'));
    final body = jsonDecode(req.body) as Map<String, dynamic>;
    expect(body['user'], 'u1');
    expect(body['tags'], ['pro', 'beta']);
    client.dispose();
  });

  test('announces only notifications that arrive later', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final client = newClient(server);
    final arrived = <String>[];
    final sub = client.onNotification.listen((i) => arrived.add(i.id));
    await client.refresh();
    server
      ..items = [itemJson('a'), itemJson('b')]
      ..etag = 'W/"2"';
    await client.refresh();
    await Future<void>.delayed(Duration.zero);
    expect(arrived, ['b']);
    await sub.cancel();
    client.dispose();
  });

  test('reports server errors', () async {
    final server = FakeServer()..inboxStatus = 401;
    final client = newClient(server);
    final errors = <Object>[];
    final sub = client.onError.listen(errors.add);
    await client.refresh();
    await Future<void>.delayed(Duration.zero);
    expect(client.loaded, isFalse);
    expect(client.lastError, isA<NotifyCenterException>());
    expect((client.lastError! as NotifyCenterException).code, 'invalid_key');
    expect((client.lastError! as NotifyCenterException).statusCode, 401);
    expect(errors, hasLength(1));
    await sub.cancel();
    client.dispose();
  });

  test('switching user starts over', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final client = newClient(server);
    await client.refresh();
    await client.setUser('u2');
    expect(client.loaded, isFalse);
    await client.refresh();
    final last = server.requests.lastWhere((r) => r.url.path.endsWith('/v1/inbox'));
    expect(last.url.queryParameters['user'], 'u2');
    expect(last.headers.containsKey('If-None-Match'), isFalse);
    client.dispose();
  });

  test('fetches again when the live stream says something changed', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final streamRequests = <http.BaseRequest>[];
    final stream = MockClient.streaming((request, body) async {
      streamRequests.add(request);
      return http.StreamedResponse(
        Stream.fromIterable([utf8.encode('event: ready\ndata: {}\n\nevent: changed\ndata: {"id":"b"}\n\n')]),
        200,
        headers: {'content-type': 'text/event-stream'},
      );
    });
    final client = newClient(server, realtime: true, streamClientFactory: () => stream);
    await client.start();
    await Future<void>.delayed(const Duration(milliseconds: 100));
    final inboxCalls = server.requests.where((r) => r.url.path.endsWith('/v1/inbox')).length;
    expect(inboxCalls, greaterThanOrEqualTo(2));
    expect(streamRequests, isNotEmpty);
    final q = streamRequests.first.url.queryParameters;
    expect(streamRequests.first.url.path, '/base/v1/stream');
    expect(q['key'], 'pk_test');
    expect(q['user'], 'u1');
    client.dispose();
    await Future<void>.delayed(const Duration(milliseconds: 10));
  });

  test('sending failed events again later', () async {
    var fail = true;
    final sent = <String>[];
    final mock = MockClient((req) async {
      if (req.url.path.endsWith('/v1/inbox')) {
        return http.Response.bytes(utf8.encode(jsonEncode({'items': [itemJson('a')], 'pollAfter': 30})), 200,
            headers: {'content-type': 'application/json; charset=utf-8'});
      }
      if (fail) throw http.ClientException('offline');
      sent.add(req.body);
      return http.Response('{"applied":1}', 200);
    });
    final client = NotifyCenterClient(
      server: Uri.parse('https://nc.test'),
      publicKey: 'pk_test',
      user: 'u1',
      platform: 'ios',
      locale: 'en',
      realtime: false,
      httpClient: mock,
      flushDelay: const Duration(hours: 1),
    );
    await client.refresh();
    client.markRead('a');
    await client.flush();
    expect(sent, isEmpty);
    fail = false;
    await client.flush();
    expect(sent, hasLength(1));
    expect(sent.single, contains('"type":"read"'));
    client.dispose();
  });

  test('sends the user hash with every request', () async {
    final server = FakeServer()..items = [itemJson('a')];
    final client = NotifyCenterClient(
      server: Uri.parse('https://nc.test'),
      publicKey: 'pk_test',
      user: '42',
      userHash: 'abc123',
      platform: 'android',
      locale: 'fa',
      realtime: false,
      httpClient: server.client,
      flushDelay: const Duration(hours: 1),
    );
    await client.refresh();
    expect(server.requestsTo('/v1/inbox').single.url.queryParameters['userHash'], 'abc123');
    client.markRead('a');
    await client.flush();
    expect((jsonDecode(server.requestsTo('/v1/inbox/events').single.body) as Map<String, dynamic>)['userHash'], 'abc123');
    await client.markAllRead();
    expect((jsonDecode(server.requestsTo('/v1/inbox/read-all').single.body) as Map<String, dynamic>)['userHash'], 'abc123');

    await client.setUser('43', userHash: 'def456');
    await Future<void>.delayed(Duration.zero);
    expect(client.userHash, 'def456');
    client.dispose();
  });

  test('reads links of notifications', () {
    final item = NotifyItem.fromJson({...itemJson('a'), 'url': 'https://shop.example/orders/1'});
    expect(item.url, 'https://shop.example/orders/1');
    expect(item.copyWith(state: const NotifyState(read: true)).url, item.url);
    expect(NotifyItem.fromJson(itemJson('b')).url, isNull);
  });

  test('registers push tokens and sends them again when the user changes', () async {
    final server = FakeServer();
    final client = newClient(server);
    final config = await client.pushConfig();
    expect(config.fcm, isTrue);
    expect(config.telegramBot, 'shop_bot');

    expect(await client.registerPushToken('tok-1'), isTrue);
    var body = jsonDecode(server.requestsTo('/v1/push/subscriptions').single.body) as Map<String, dynamic>;
    expect(body['type'], 'fcm');
    expect(body['token'], 'tok-1');
    expect(body['user'], 'u1');
    expect(body['platform'], 'android');
    expect(body['locale'], 'fa-IR');
    expect(server.requestsTo('/v1/push/subscriptions').single.url.queryParameters['key'], 'pk_test');

    await client.setUser('u2');
    await Future<void>.delayed(const Duration(milliseconds: 10));
    final subs = server.requestsTo('/v1/push/subscriptions');
    expect(subs, hasLength(2));
    body = jsonDecode(subs.last.body) as Map<String, dynamic>;
    expect(body['user'], 'u2');

    expect(await client.unregisterPushToken(), isTrue);
    expect(client.pushToken, isNull);
    expect(jsonDecode(server.requestsTo('/v1/push/unsubscribe').single.body), {'type': 'fcm', 'token': 'tok-1'});
    client.dispose();
  });

  test('identifies the user', () async {
    final server = FakeServer();
    final client = newClient(server);
    final props = await client.identify({'name': 'Sara', 'age': 31, 'old': null});
    expect(props, {'name': 'Sara', 'age': '31'});
    expect(jsonDecode(server.requestsTo('/v1/identify').single.body), {
      'user': 'u1',
      'props': {'name': 'Sara', 'age': 31, 'old': null},
    });
    client.dispose();
  });

  test('creates Telegram links', () async {
    final server = FakeServer();
    final client = newClient(server);
    final link = await client.telegramLink();
    expect(link.url.toString(), 'https://t.me/shop_bot?start=abc');
    expect(link.bot, 'shop_bot');
    expect(jsonDecode(server.requestsTo('/v1/push/telegram/link').single.body), {'user': 'u1', 'locale': 'fa-IR'});
    client.dispose();
  });

  test('reports push opens with the delivery token', () async {
    final server = FakeServer();
    final client = newClient(server);
    await client.trackPushOpen({'nc_id': 'n1', 'nc_delivery': 'abc.def'});
    await client.trackPushOpen({'other': 'message'});
    final reqs = server.requestsTo('/v1/push/opened');
    expect(reqs, hasLength(1));
    expect(jsonDecode(reqs.single.body), {'delivery': 'abc.def'});
    client.dispose();
  });

  test('platform names', () {
    expect(['android', 'ios', 'macos', 'windows', 'linux', 'fuchsia', 'web'], contains(NotifyCenterClient.defaultPlatform()));
  });

  test('statistics are sent only when the app has them on', () async {
    final server = FakeServer()..analytics = true;
    final client = NotifyCenterClient(
      server: Uri.parse('https://nc.test'),
      publicKey: 'pk_test',
      user: '42',
      userHash: 'abc',
      realtime: false,
      httpClient: server.client,
    );
    client.trackScreen('home'); // queued until the inbox says statistics are on
    await client.refresh();
    expect(client.statsEnabled, isTrue);
    client.trackEvent('purchase', props: {'plan': 'pro'}, value: 29.5);
    await client.flushStats();
    final sent = server.requestsTo('/v1/collect');
    expect(sent, hasLength(1));
    final body = jsonDecode(sent.single.body) as Map<String, dynamic>;
    expect(body['user'], '42');
    expect(body['userHash'], 'abc');
    expect(body.containsKey('anonymous'), isFalse);
    final events = (body['events'] as List).cast<Map<String, dynamic>>();
    expect(events[0], {'type': 'pageview', 'path': '/home'});
    expect(events[1], {'type': 'event', 'name': 'purchase', 'props': {'plan': 'pro'}, 'value': 29.5});
    client.dispose();

    // Off for the app: nothing is sent.
    final quiet = FakeServer();
    final off = NotifyCenterClient(server: Uri.parse('https://nc.test'), publicKey: 'pk_test', user: '42', realtime: false, httpClient: quiet.client);
    await off.refresh();
    off.trackEvent('purchase');
    await off.flushStats();
    expect(off.statsEnabled, isFalse);
    expect(quiet.requestsTo('/v1/collect'), isEmpty);
    off.dispose();
  });
}
