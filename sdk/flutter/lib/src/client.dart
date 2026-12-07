import 'dart:async';
import 'dart:convert';

import 'package:flutter/foundation.dart';
import 'package:http/http.dart' as http;

import 'models.dart';
import 'sse.dart';

/// Talks to a NotifyCenter server for one user and keeps their live
/// notifications up to date.
///
/// It is a [ChangeNotifier]: listeners run whenever [snapshot] changes.
/// New notifications that arrive after the first fetch are also announced
/// on [onNotification].
///
/// ```dart
/// final nc = NotifyCenterClient(
///   server: Uri.parse('https://notify.example.com'),
///   publicKey: 'pk_…',
///   user: currentUser.id,
///   locale: 'fa',
///   version: '1.4.0',
/// );
/// await nc.start();
/// ```
class NotifyCenterClient extends ChangeNotifier {
  NotifyCenterClient({
    required Uri server,
    required this.publicKey,
    required String user,
    String? userHash,
    String? platform,
    String? locale,
    String version = '',
    List<String> tags = const [],
    bool? realtime,
    http.Client? httpClient,
    http.Client Function()? streamClientFactory,
    this.requestTimeout = const Duration(seconds: 20),
    this.flushDelay = const Duration(milliseconds: 600),
    this.analytics = true,
    this.trackAnonymous = false,
  })  : assert(publicKey.startsWith('pk_'), 'publicKey must be an app public key (pk_…)'),
        assert(user.isNotEmpty, 'user must not be empty'),
        server = _trimServer(server),
        _user = user,
        _userHash = userHash ?? '',
        _platform = platform ?? defaultPlatform(),
        _locale = locale ?? PlatformDispatcher.instance.locale.toLanguageTag(),
        _version = version,
        _tags = List.unmodifiable(tags),
        realtime = realtime ?? !kIsWeb,
        _http = httpClient ?? http.Client(),
        _ownsHttp = httpClient == null,
        _streamClientFactory = streamClientFactory;

  /// The NotifyCenter server, e.g. `https://notify.example.com`.
  final Uri server;

  /// The app's public key (`pk_…`).
  final String publicKey;

  /// Whether to keep a live stream open. Off on the web, where the
  /// JavaScript SDK is the better fit.
  final bool realtime;

  final Duration requestTimeout;
  final Duration flushDelay;

  /// false never sends site statistics. Otherwise [trackScreen] and
  /// [trackEvent] are sent when the app has statistics on in the admin
  /// panel.
  final bool analytics;

  /// Count a signed-out user by their anonymous ID instead of a daily hash.
  /// Set it only when the user agreed to it.
  final bool trackAnonymous;

  final http.Client _http;
  final bool _ownsHttp;
  final http.Client Function()? _streamClientFactory;

  String _user;
  String _userHash;
  String _platform;
  String _locale;
  String _version;
  List<String> _tags;

  String get user => _user;

  /// HMAC-SHA256 of [user] with the app's signing secret, from your backend.
  /// Needed when the app requires signed users.
  String get userHash => _userHash;
  String get platform => _platform;
  String get locale => _locale;
  String get version => _version;
  List<String> get tags => _tags;

  InboxSnapshot _snapshot = InboxSnapshot.empty;

  /// The current live notifications.
  InboxSnapshot get snapshot => _snapshot;
  List<NotifyItem> get items => _snapshot.items;
  int get unread => _snapshot.unread;
  bool get loaded => _snapshot.loaded;

  /// The last error, cleared by the next successful fetch.
  Object? get lastError => _lastError;
  Object? _lastError;

  final _newController = StreamController<NotifyItem>.broadcast();
  final _errorController = StreamController<Object>.broadcast();

  /// Notifications that arrived after the first fetch.
  Stream<NotifyItem> get onNotification => _newController.stream;

  /// Network and server errors. The client keeps retrying by itself.
  Stream<Object> get onError => _errorController.stream;

  String? _etag;
  final Set<String> _known = {};
  Duration _pollAfter = const Duration(seconds: 60);
  Timer? _pollTimer;
  Timer? _flushTimer;
  Future<void>? _inflight;
  bool _again = false;
  bool _active = false;
  bool _disposed = false;
  SseConnection? _sse;
  final List<Map<String, String>> _queue = [];

  // Site statistics: null until the first inbox says whether they are on.
  bool? _statsOn;
  final List<Map<String, Object?>> _stats = [];
  Timer? _statsTimer;

  /// Whether the app has statistics on, as the server last said; null
  /// before the first fetch.
  bool? get statsEnabled => _statsOn;

  /// Whether a live stream is open.
  bool get streaming => _sse?.connected ?? false;

  static Uri _trimServer(Uri u) {
    var path = u.path;
    while (path.endsWith('/')) {
      path = path.substring(0, path.length - 1);
    }
    return Uri(
      scheme: u.scheme,
      userInfo: u.userInfo,
      host: u.host,
      port: u.hasPort ? u.port : null,
      path: path,
    );
  }

  /// The platform name sent for targeting: android, ios, web, windows,
  /// macos, linux or fuchsia.
  static String defaultPlatform() {
    if (kIsWeb) return 'web';
    return switch (defaultTargetPlatform) {
      TargetPlatform.android => 'android',
      TargetPlatform.iOS => 'ios',
      TargetPlatform.macOS => 'macos',
      TargetPlatform.windows => 'windows',
      TargetPlatform.linux => 'linux',
      TargetPlatform.fuchsia => 'fuchsia',
    };
  }

  Uri _endpoint(String path, [Map<String, String>? query]) {
    final q = <String, String>{...?query}..removeWhere((_, v) => v.isEmpty);
    return server.replace(path: '${server.path}$path', queryParameters: q.isEmpty ? null : q);
  }

  Map<String, String> get _context => {
        'user': _user,
        'userHash': _userHash,
        'platform': _platform,
        'locale': _locale,
        'version': _version,
        'tags': _tags.join(','),
      };

  /// Fetches the inbox and opens the live stream. Safe to call twice.
  Future<void> start() {
    if (_disposed) return Future.value();
    _active = true;
    _connect();
    return refresh();
  }

  /// Stops polling and the live stream, for example while the app is in
  /// the background. Pending events are sent first.
  void pause() {
    _active = false;
    _pollTimer?.cancel();
    _sse?.close();
    _sse = null;
    unawaited(flush());
  }

  /// Undoes [pause]: fetches again and reopens the stream.
  Future<void> resume() => start();

  /// Fetches the inbox now. Concurrent calls share one request.
  Future<void> refresh() {
    if (_disposed) return Future.value();
    final inflight = _inflight;
    if (inflight != null) {
      _again = true;
      return inflight;
    }
    final f = _fetch().whenComplete(() {
      _inflight = null;
      if (_disposed) return;
      if (_again) {
        _again = false;
        unawaited(refresh());
      } else {
        _schedule();
      }
    });
    _inflight = f;
    return f;
  }

  Future<void> _fetch() async {
    final headers = {'X-App-Key': publicKey, 'Accept': 'application/json'};
    final etag = _etag;
    if (etag != null) headers['If-None-Match'] = etag;
    try {
      final res = await _http.get(_endpoint('/v1/inbox', _context), headers: headers).timeout(requestTimeout);
      if (_disposed) return;
      if (res.statusCode == 304) {
        _lastError = null;
        return;
      }
      if (res.statusCode != 200) throw _errorFrom(res);
      final body = jsonDecode(utf8.decode(res.bodyBytes)) as Map<String, dynamic>;
      _etag = res.headers['etag'];
      _lastError = null;
      _apply(body);
    } catch (e) {
      _fail(e);
    }
  }

  void _apply(Map<String, dynamic> body) {
    final first = !_snapshot.loaded;
    _statsOn = analytics && body['analytics'] == true;
    if (_statsOn!) {
      _scheduleStats();
    } else {
      _stats.clear();
    }
    final poll = (body['pollAfter'] as num?)?.toInt() ?? 60;
    _pollAfter = Duration(seconds: poll < 5 ? 5 : poll);
    final items = [
      for (final i in (body['items'] as List<dynamic>? ?? const []))
        NotifyItem.fromJson(i as Map<String, dynamic>),
    ];
    // Keep local changes that were not sent yet.
    final pending = <String, NotifyState>{};
    for (final ev in _queue) {
      final id = ev['id']!;
      final current = pending[id] ?? _snapshot.find(id)?.state;
      if (current != null) pending[id] = current;
    }
    final merged = [
      for (final i in items)
        if (pending[i.id] case final s?) i.copyWith(state: _union(i.state, s)) else i,
    ];
    final fresh = <NotifyItem>[];
    for (final i in merged) {
      if (_known.add(i.id) && !first) fresh.add(i);
    }
    _snapshot = InboxSnapshot(items: List.unmodifiable(merged), loaded: true);
    notifyListeners();
    for (final i in fresh) {
      _newController.add(i);
    }
  }

  static NotifyState _union(NotifyState server, NotifyState local) => NotifyState(
        seen: server.seen || local.seen,
        read: local.read,
        clicked: server.clicked || local.clicked,
        dismissed: server.dismissed || local.dismissed,
      );

  void _schedule() {
    _pollTimer?.cancel();
    if (!_active || _disposed) return;
    final wait = streaming && _pollAfter < const Duration(minutes: 5) ? const Duration(minutes: 5) : _pollAfter;
    _pollTimer = Timer(wait, () => unawaited(refresh()));
  }

  void _connect() {
    if (!realtime || _sse != null || _disposed) return;
    final sse = SseConnection(
      uri: _endpoint('/v1/stream', {'key': publicKey, 'user': _user, 'userHash': _userHash}),
      clientFactory: _streamClientFactory,
      onEvent: (ev) {
        if (ev.event == 'changed' || ev.event == 'state') unawaited(refresh());
      },
      onConnected: _schedule,
      onDisconnected: (error) {
        if (error != null) _fail(error, quiet: true);
        _schedule();
      },
    );
    _sse = sse;
    sse.start();
  }

  void _fail(Object error, {bool quiet = false}) {
    if (_disposed) return;
    _lastError = error;
    if (!quiet) notifyListeners();
    _errorController.add(error);
  }

  NotifyCenterException _errorFrom(http.Response res) {
    try {
      final body = jsonDecode(utf8.decode(res.bodyBytes)) as Map<String, dynamic>;
      final err = body['error'] as Map<String, dynamic>;
      return NotifyCenterException(
        err['message'] as String? ?? 'HTTP ${res.statusCode}',
        statusCode: res.statusCode,
        code: err['code'] as String? ?? 'error',
      );
    } catch (_) {
      return NotifyCenterException('HTTP ${res.statusCode}', statusCode: res.statusCode);
    }
  }

  // ---------------------------------------------------------------------------
  // State changes

  /// Records that the user saw a notification.
  void markSeen(String id) => _track(id, 'seen');

  /// Marks a notification as read.
  void markRead(String id) => _track(id, 'read');

  /// Clears the read mark of a notification.
  void markUnread(String id) => _track(id, 'unread');

  /// Records a click on a notification or one of its buttons. A click also
  /// counts as read.
  void click(String id) => _track(id, 'click');

  /// Hides a notification for this user for good.
  void dismiss(String id) => _track(id, 'dismiss');

  void _track(String id, String type) {
    if (_disposed) return;
    final item = _snapshot.find(id);
    if (item != null) {
      final s = item.state;
      final next = switch (type) {
        'seen' => s.copyWith(seen: true),
        'read' => s.copyWith(seen: true, read: true),
        'click' => s.copyWith(seen: true, read: true, clicked: true),
        'dismiss' => s.copyWith(seen: true, dismissed: true),
        'unread' => s.copyWith(read: false),
        _ => s,
      };
      if (next == s) return;
      _snapshot = InboxSnapshot(
        items: List.unmodifiable([for (final i in _snapshot.items) i.id == id ? i.copyWith(state: next) : i]),
        loaded: _snapshot.loaded,
      );
      notifyListeners();
    }
    _queue.add({'id': id, 'type': type});
    _flushTimer?.cancel();
    _flushTimer = Timer(flushDelay, () => unawaited(flush()));
  }

  /// Sends pending events now.
  Future<void> flush() async {
    _flushTimer?.cancel();
    if (_queue.isEmpty) return;
    final batch = _queue.take(100).toList();
    _queue.removeRange(0, batch.length);
    try {
      final res = await _http
          .post(
            _endpoint('/v1/inbox/events', {'key': publicKey}),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({'user': _user, if (_userHash.isNotEmpty) 'userHash': _userHash, 'events': batch}),
          )
          .timeout(requestTimeout);
      if (res.statusCode >= 500 || res.statusCode == 429) throw _errorFrom(res);
      if (res.statusCode != 200) _fail(_errorFrom(res), quiet: true);
    } catch (e) {
      // Put the events back to try again with the next batch.
      if (_queue.length < 500) _queue.insertAll(0, batch);
      _fail(e, quiet: true);
      return;
    }
    if (_queue.isNotEmpty) await flush();
  }

  // ---------------------------------------------------------------------------
  // Site statistics

  /// Records that a screen was shown, for the app's statistics. [name] may
  /// be a route such as `/settings` or a plain name.
  void trackScreen(String name) {
    final path = name.startsWith('/') ? name : '/$name';
    _addStat({'type': 'pageview', 'path': path});
  }

  /// Records an event such as `signup` or `purchase`, with details and an
  /// amount such as revenue. It counts as a conversion of the notification
  /// the user clicked last.
  void trackEvent(String name, {Map<String, Object?>? props, num? value}) {
    _addStat({
      'type': 'event',
      'name': name.length > 80 ? name.substring(0, 80) : name,
      if (props != null && props.isNotEmpty) 'props': props,
      'value': ?value,
    });
  }

  void _addStat(Map<String, Object?> ev) {
    if (_disposed || !analytics || _statsOn == false) return;
    if (_stats.length >= 200) _stats.removeAt(0);
    _stats.add(ev);
    if (_statsOn == true) _scheduleStats();
  }

  void _scheduleStats() {
    if (_stats.isEmpty || (_statsTimer?.isActive ?? false)) return;
    _statsTimer = Timer(const Duration(seconds: 2), () => unawaited(flushStats()));
  }

  /// Sends recorded screens and events now.
  Future<void> flushStats() async {
    _statsTimer?.cancel();
    if (_statsOn != true || _stats.isEmpty) return;
    final batch = _stats.take(50).toList();
    _stats.removeRange(0, batch.length);
    try {
      final res = await _http
          .post(
            _endpoint('/v1/collect', {'key': publicKey}),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({
              'user': _user,
              if (_userHash.isNotEmpty) 'userHash': _userHash,
              if (trackAnonymous) 'anonymous': true,
              'events': batch,
            }),
          )
          .timeout(requestTimeout);
      if (res.statusCode >= 500 || res.statusCode == 429) throw _errorFrom(res);
      if (res.statusCode != 202) _fail(_errorFrom(res), quiet: true);
    } catch (e) {
      if (_stats.length < 200) _stats.insertAll(0, batch);
      _fail(e, quiet: true);
      return;
    }
    if (_stats.isNotEmpty) await flushStats();
  }

  /// Marks every inbox notification as read.
  Future<void> markAllRead() async {
    if (_disposed) return;
    _snapshot = InboxSnapshot(
      items: List.unmodifiable([
        for (final i in _snapshot.items)
          i.inbox && !i.state.read ? i.copyWith(state: i.state.copyWith(seen: true, read: true)) : i,
      ]),
      loaded: _snapshot.loaded,
    );
    notifyListeners();
    try {
      final res = await _http
          .post(
            _endpoint('/v1/inbox/read-all', {'key': publicKey}),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({
              'user': _user,
              if (_userHash.isNotEmpty) 'userHash': _userHash,
              'platform': _platform,
              'locale': _locale,
              'version': _version,
              'tags': _tags,
            }),
          )
          .timeout(requestTimeout);
      if (res.statusCode != 200) throw _errorFrom(res);
    } catch (e) {
      _fail(e, quiet: true);
    }
  }

  // ---------------------------------------------------------------------------
  // Push

  String? _pushToken;
  String? _pushLabel;

  /// The FCM token registered with [registerPushToken], if any.
  String? get pushToken => _pushToken;

  Future<Map<String, dynamic>> _post(String path, Map<String, dynamic> body) async {
    final res = await _http
        .post(
          _endpoint(path, {'key': publicKey}),
          headers: {'Content-Type': 'application/json', 'Accept': 'application/json'},
          body: jsonEncode(body),
        )
        .timeout(requestTimeout);
    if (res.statusCode >= 300) throw _errorFrom(res);
    if (res.bodyBytes.isEmpty) return const {};
    return jsonDecode(utf8.decode(res.bodyBytes)) as Map<String, dynamic>;
  }

  /// What the server offers for push: Web Push, FCM for this app, and the
  /// Telegram bot.
  Future<PushConfig> pushConfig() async {
    final res = await _http
        .get(_endpoint('/v1/push/config', {'key': publicKey}), headers: {'Accept': 'application/json'})
        .timeout(requestTimeout);
    if (res.statusCode != 200) throw _errorFrom(res);
    return PushConfig.fromJson(jsonDecode(utf8.decode(res.bodyBytes)) as Map<String, dynamic>);
  }

  /// Registers this device's Firebase Cloud Messaging token, so the
  /// notifications you publish with "push" reach it while the app is closed.
  ///
  /// Get the token from the firebase_messaging package and call this again
  /// when it changes (`FirebaseMessaging.instance.onTokenRefresh`). The
  /// client sends it again by itself after [setUser], [setLocale],
  /// [setTags], [setVersion] and [setPlatform]. Returns whether the app has
  /// Firebase credentials on the server; without them nothing is sent.
  Future<bool> registerPushToken(String token, {String? label}) async {
    _pushToken = token;
    _pushLabel = label;
    final res = await _post('/v1/push/subscriptions', _pushBody(token));
    return res['fcmConfigured'] == true;
  }

  Map<String, dynamic> _pushBody(String token) => {
        'user': _user,
        if (_userHash.isNotEmpty) 'userHash': _userHash,
        'type': 'fcm',
        'token': token,
        'platform': _platform,
        'locale': _locale,
        'version': _version,
        'tags': _tags,
        if (_pushLabel != null) 'label': _pushLabel,
      };

  void _resendPushToken() {
    final token = _pushToken;
    if (token == null || _disposed) return;
    unawaited(_post('/v1/push/subscriptions', _pushBody(token)).then((_) {}, onError: (Object e) => _fail(e, quiet: true)));
  }

  /// Stops push to this device, for example when the user signs out.
  /// Returns whether the server knew the token.
  Future<bool> unregisterPushToken([String? token]) async {
    final t = token ?? _pushToken;
    if (t == null) return false;
    if (t == _pushToken) _pushToken = null;
    final res = await _post('/v1/push/unsubscribe', {'type': 'fcm', 'token': t});
    return res['removed'] == true;
  }

  /// Counts the open of a push message in the notification's delivery
  /// report. Call it when the user taps a push, with the message's data:
  ///
  /// ```dart
  /// FirebaseMessaging.onMessageOpenedApp.listen((m) => notifications.trackPushOpen(m.data));
  /// ```
  ///
  /// It also records a click for the user. Messages that did not come from
  /// NotifyCenter are ignored.
  Future<void> trackPushOpen(Map<String, dynamic> data) async {
    final token = data['nc_delivery'];
    if (token is! String || token.isEmpty || _disposed) return;
    try {
      final res = await _http
          .post(
            _endpoint('/v1/push/opened'),
            headers: {'Content-Type': 'application/json'},
            body: jsonEncode({'delivery': token}),
          )
          .timeout(requestTimeout);
      if (res.statusCode >= 300) throw _errorFrom(res);
    } catch (e) {
      _fail(e, quiet: true);
    }
  }

  /// Creates a one-time link that connects the user's Telegram account to
  /// the server's bot. Open [TelegramLink.url] with url_launcher; the link
  /// works for a few minutes.
  Future<TelegramLink> telegramLink() async {
    final res = await _post('/v1/push/telegram/link', {
      'user': _user,
      if (_userHash.isNotEmpty) 'userHash': _userHash,
      'locale': _locale,
    });
    return TelegramLink.fromJson(res);
  }

  /// Tells the server about the user: a name, a plan. Notifications can
  /// use them in `{{name}}` placeholders and segments can filter by them.
  /// A null value removes a property. Returns all properties of the user.
  Future<Map<String, String>> identify(Map<String, Object?> props) async {
    final res = await _post('/v1/identify', {
      'user': _user,
      if (_userHash.isNotEmpty) 'userHash': _userHash,
      'props': props,
    });
    final all = res['props'];
    if (all is! Map) return const {};
    return {for (final e in all.entries) '${e.key}': '${e.value}'};
  }

  // ---------------------------------------------------------------------------
  // Context changes

  /// Switches to another user, for example after sign-in. Pass the new
  /// user's [userHash] when the app requires signed users.
  Future<void> setUser(String user, {String? userHash}) async {
    if (user == _user && (userHash ?? '') == _userHash) return;
    await flush();
    _user = user;
    _userHash = userHash ?? '';
    _reset();
  }

  /// Changes the language used for translations.
  void setLocale(String locale) {
    if (locale == _locale) return;
    _locale = locale;
    _reset();
  }

  /// Changes the tags used for targeting.
  void setTags(List<String> tags) {
    _tags = List.unmodifiable(tags);
    _reset();
  }

  /// Changes the app version used for targeting.
  void setVersion(String version) {
    if (version == _version) return;
    _version = version;
    _reset();
  }

  /// Changes the platform used for targeting.
  void setPlatform(String platform) {
    if (platform == _platform) return;
    _platform = platform;
    _reset();
  }

  void _reset() {
    _resendPushToken();
    _etag = null;
    _known.clear();
    _snapshot = InboxSnapshot.empty;
    notifyListeners();
    _sse?.close();
    _sse = null;
    if (_active) {
      _connect();
      unawaited(refresh());
    }
  }

  @override
  void dispose() {
    if (_disposed) return;
    _active = false;
    _pollTimer?.cancel();
    _flushTimer?.cancel();
    _statsTimer?.cancel();
    _sse?.close();
    _sse = null;
    unawaited(Future.wait([flush(), flushStats()]).whenComplete(() {
      if (_ownsHttp) _http.close();
    }));
    _disposed = true;
    unawaited(_newController.close());
    unawaited(_errorController.close());
    super.dispose();
  }
}
