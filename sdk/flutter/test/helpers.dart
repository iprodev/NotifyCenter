import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:http/testing.dart';

/// Builds an inbox item as the server returns it.
Map<String, dynamic> itemJson(
  String id, {
  String display = 'inbox',
  String level = 'info',
  String title = 'Title',
  String html = '',
  String text = '',
  bool inbox = true,
  bool dismissible = true,
  String dir = 'ltr',
  List<Map<String, String>> actions = const [],
  Map<String, Object?> data = const {},
  Map<String, bool> state = const {},
  String createdAt = '2026-03-01T12:00:00Z',
  Map<String, Object?>? appearance,
}) =>
    {
      'id': id,
      'display': display,
      'level': level,
      'title': title,
      'html': html,
      'text': text,
      'locale': '',
      'dir': dir,
      'actions': actions,
      'data': data,
      'priority': 0,
      'dismissible': dismissible,
      'inbox': inbox,
      'createdAt': createdAt,
      'appearance': ?appearance,
      'state': {'seen': false, 'read': false, 'clicked': false, 'dismissed': false, ...state},
    };

/// A fake NotifyCenter server for the client API.
class FakeServer {
  List<Map<String, dynamic>> items = [];
  final List<http.Request> requests = [];
  String etag = 'W/"1"';
  int inboxStatus = 200;
  bool analytics = false;

  late final MockClient client = MockClient((req) async {
    requests.add(req);
    final path = req.url.path;
    switch (path.substring(path.indexOf('/v1/'))) {
      case '/v1/inbox':
        if (inboxStatus != 200) {
          return _json({'error': {'code': 'invalid_key', 'message': 'This public key does not belong to any app.'}}, inboxStatus);
        }
        if (req.headers['If-None-Match'] == etag) return http.Response('', 304);
        return _json({'items': items, 'unread': 0, 'pollAfter': 30, if (analytics) 'analytics': true}, 200, {'etag': etag});
      case '/v1/collect':
        return _json({'accepted': 1}, 202);
      case '/v1/identify':
        return _json({'user': 'u1', 'props': {'name': 'Sara', 'age': '31'}}, 200);
      case '/v1/inbox/events':
        return _json({'applied': 1}, 200);
      case '/v1/inbox/read-all':
        return _json({'updated': 1}, 200);
      case '/v1/push/config':
        return _json({
          'webPush': {'enabled': true, 'publicKey': 'BKey'},
          'fcm': {'enabled': true},
          'telegram': {'enabled': true, 'bot': 'shop_bot'},
        }, 200);
      case '/v1/push/subscriptions':
        return _json({'id': 'sub_1', 'type': 'fcm', 'fcmConfigured': true}, 201);
      case '/v1/push/opened':
        return http.Response('', 204);
      case '/v1/push/unsubscribe':
        return _json({'removed': true}, 200);
      case '/v1/push/telegram/link':
        return _json({'url': 'https://t.me/shop_bot?start=abc', 'bot': 'shop_bot', 'expiresAt': '2026-03-01T12:15:00Z'}, 201);
    }
    return _json({'error': {'code': 'not_found', 'message': 'no'}}, 404);
  });

  /// Requests whose path ends with [path], e.g. '/v1/inbox'.
  List<http.Request> requestsTo(String path) => requests.where((r) => r.url.path.endsWith(path)).toList();

  /// Every event sent so far, as {id, type} maps.
  List<Map<String, dynamic>> get events => [
        for (final r in requestsTo('/v1/inbox/events'))
          for (final e in (jsonDecode(r.body) as Map<String, dynamic>)['events'] as List<dynamic>)
            e as Map<String, dynamic>,
      ];
}

http.Response _json(Object body, int status, [Map<String, String> headers = const {}]) => http.Response.bytes(
      utf8.encode(jsonEncode(body)),
      status,
      headers: {'content-type': 'application/json; charset=utf-8', ...headers},
    );
