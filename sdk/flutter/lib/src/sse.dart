import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

/// One Server-Sent Event.
class SseEvent {
  const SseEvent(this.event, this.data);

  final String event;
  final String data;

  @override
  String toString() => 'SseEvent($event, $data)';
}

/// Parses a Server-Sent Events byte stream into events.
///
/// Comment lines (": ping") are ignored. `retry:` values are passed to
/// [onRetry].
Stream<SseEvent> parseSse(Stream<List<int>> bytes, {void Function(Duration)? onRetry}) async* {
  var event = 'message';
  final data = StringBuffer();
  var hasData = false;
  // bind() instead of transform(): it also accepts subtypes such as
  // Stream<Uint8List>, which transform() rejects at runtime.
  await for (final line in const LineSplitter().bind(utf8.decoder.bind(bytes))) {
    if (line.isEmpty) {
      if (hasData || event != 'message') {
        yield SseEvent(event, data.toString());
      }
      event = 'message';
      data.clear();
      hasData = false;
      continue;
    }
    if (line.startsWith(':')) continue;
    final colon = line.indexOf(':');
    final field = colon < 0 ? line : line.substring(0, colon);
    var value = colon < 0 ? '' : line.substring(colon + 1);
    if (value.startsWith(' ')) value = value.substring(1);
    switch (field) {
      case 'event':
        event = value;
      case 'data':
        if (hasData) data.write('\n');
        data.write(value);
        hasData = true;
      case 'retry':
        final ms = int.tryParse(value);
        if (ms != null && onRetry != null) onRetry(Duration(milliseconds: ms));
    }
  }
}

/// Keeps a Server-Sent Events connection open, reconnecting with backoff.
///
/// Each connection uses its own HTTP client from [clientFactory], which is
/// closed to end a connection, because a streamed request cannot be
/// cancelled otherwise.
class SseConnection {
  SseConnection({
    required this.uri,
    required this.onEvent,
    this.headers = const {},
    this.onConnected,
    this.onDisconnected,
    http.Client Function()? clientFactory,
    this.idleTimeout = const Duration(seconds: 70),
    this.maxBackoff = const Duration(seconds: 60),
  }) : _clientFactory = clientFactory ?? http.Client.new;

  final Uri uri;
  final Map<String, String> headers;
  final void Function(SseEvent event) onEvent;
  final void Function()? onConnected;
  final void Function(Object? error)? onDisconnected;
  final Duration idleTimeout;
  final Duration maxBackoff;
  final http.Client Function() _clientFactory;

  http.Client? _client;
  bool _closed = false;
  bool _running = false;
  bool _connected = false;
  Completer<void>? _wait;

  /// Whether a stream is open right now.
  bool get connected => _connected;

  /// Starts connecting in the background. Calling it again does nothing.
  void start() {
    if (_running || _closed) return;
    _running = true;
    unawaited(_loop());
  }

  /// Ends the connection for good.
  void close() {
    _closed = true;
    _client?.close();
    _client = null;
    final w = _wait;
    if (w != null && !w.isCompleted) w.complete();
  }

  Future<void> _loop() async {
    var backoff = const Duration(seconds: 2);
    while (!_closed) {
      Object? error;
      try {
        final client = _clientFactory();
        _client = client;
        final req = http.Request('GET', uri)
          ..headers.addAll({'Accept': 'text/event-stream', 'Cache-Control': 'no-cache', ...headers});
        final res = await client.send(req);
        if (res.statusCode != 200) {
          await res.stream.drain<void>();
          throw http.ClientException('stream answered HTTP ${res.statusCode}', uri);
        }
        _connected = true;
        backoff = const Duration(seconds: 2);
        onConnected?.call();
        await for (final ev in parseSse(res.stream.timeout(idleTimeout))) {
          if (_closed) break;
          onEvent(ev);
        }
      } catch (e) {
        error = e;
      } finally {
        _client?.close();
        _client = null;
      }
      final wasConnected = _connected;
      _connected = false;
      if (wasConnected || error != null) onDisconnected?.call(error);
      if (_closed) break;
      await _sleep(backoff);
      backoff = backoff * 2 > maxBackoff ? maxBackoff : backoff * 2;
    }
    _running = false;
  }

  Future<void> _sleep(Duration d) {
    final c = Completer<void>();
    _wait = c;
    final t = Timer(d, () {
      if (!c.isCompleted) c.complete();
    });
    return c.future.whenComplete(t.cancel);
  }
}
