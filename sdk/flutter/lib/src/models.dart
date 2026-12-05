import 'dart:ui' show TextDirection;

import 'package:flutter/foundation.dart';

/// How a notification is presented.
enum NotifyDisplay {
  /// Listed in the inbox under the bell.
  inbox,

  /// A short popup that is shown once.
  toast,

  /// A bar at the top of the screen until it is closed.
  banner,

  /// A dialog that asks for attention.
  modal;

  static NotifyDisplay parse(Object? value) => NotifyDisplay.values.firstWhere(
        (d) => d.name == value,
        orElse: () => NotifyDisplay.inbox,
      );
}

/// The severity of a notification.
enum NotifyLevel {
  info,
  success,
  warning,
  error;

  static NotifyLevel parse(Object? value) => NotifyLevel.values.firstWhere(
        (l) => l.name == value,
        orElse: () => NotifyLevel.info,
      );
}

/// A button on a notification.
@immutable
class NotifyAction {
  const NotifyAction({required this.id, required this.label, this.url});

  factory NotifyAction.fromJson(Map<String, dynamic> json) => NotifyAction(
        id: json['id'] as String? ?? '',
        label: json['label'] as String? ?? '',
        url: (json['url'] as String?)?.isEmpty ?? true ? null : json['url'] as String,
      );

  final String id;
  final String label;

  /// An absolute URL, an app deep link or a path. Null when the button only
  /// closes the notification or is handled by your code.
  final String? url;

  Map<String, dynamic> toJson() => {
        'id': id,
        'label': label,
        if (url != null) 'url': url,
      };

  @override
  bool operator ==(Object other) =>
      other is NotifyAction && other.id == id && other.label == label && other.url == url;

  @override
  int get hashCode => Object.hash(id, label, url);
}

/// What the current user has done with a notification.
@immutable
class NotifyState {
  const NotifyState({
    this.seen = false,
    this.read = false,
    this.clicked = false,
    this.dismissed = false,
  });

  factory NotifyState.fromJson(Map<String, dynamic>? json) => NotifyState(
        seen: json?['seen'] == true,
        read: json?['read'] == true,
        clicked: json?['clicked'] == true,
        dismissed: json?['dismissed'] == true,
      );

  final bool seen;
  final bool read;
  final bool clicked;
  final bool dismissed;

  NotifyState copyWith({bool? seen, bool? read, bool? clicked, bool? dismissed}) => NotifyState(
        seen: seen ?? this.seen,
        read: read ?? this.read,
        clicked: clicked ?? this.clicked,
        dismissed: dismissed ?? this.dismissed,
      );

  Map<String, dynamic> toJson() =>
      {'seen': seen, 'read': read, 'clicked': clicked, 'dismissed': dismissed};

  @override
  bool operator ==(Object other) =>
      other is NotifyState &&
      other.seen == seen &&
      other.read == read &&
      other.clicked == clicked &&
      other.dismissed == dismissed;

  @override
  int get hashCode => Object.hash(seen, read, clicked, dismissed);
}

/// Display settings of a toast, banner or modal, set in the admin panel or
/// the API. Fields that are null fall back to the widget's own settings.
@immutable
class NotifyAppearance {
  const NotifyAppearance({this.position, this.size, this.duration, this.delay});

  factory NotifyAppearance.fromJson(Object? json) {
    if (json is! Map<String, dynamic>) return const NotifyAppearance();
    Duration? seconds(Object? v) => v is num && v >= 0 ? Duration(milliseconds: (v * 1000).round()) : null;
    final position = json['position'];
    final size = json['size'];
    return NotifyAppearance(
      position: position is String && position.isNotEmpty ? position : null,
      size: size is String && size.isNotEmpty ? size : null,
      duration: seconds(json['duration']),
      delay: seconds(json['delay']),
    );
  }

  /// Toasts: `top-start`, `top-center`, `top-end`, `bottom-start`,
  /// `bottom-center` or `bottom-end`. Banners: `top` or `bottom`. Modals:
  /// `center`, `top` or `bottom`.
  final String? position;

  /// `small`, `medium` or `large`.
  final String? size;

  /// How long it stays before closing by itself; zero keeps it until it is
  /// closed. A banner or modal with a duration is shown only once.
  final Duration? duration;

  /// How long to wait before showing it.
  final Duration? delay;

  /// Whether it belongs at the bottom of the screen.
  bool get atBottom => position != null && position!.startsWith('bottom');

  /// Whether it closes by itself.
  bool get timed => duration != null && duration! > Duration.zero;

  Map<String, dynamic> toJson() => {
        if (position != null) 'position': position,
        if (size != null) 'size': size,
        if (duration != null) 'duration': duration!.inMilliseconds / 1000,
        if (delay != null) 'delay': delay!.inMilliseconds / 1000,
      };

  @override
  bool operator ==(Object other) =>
      other is NotifyAppearance &&
      other.position == position &&
      other.size == size &&
      other.duration == duration &&
      other.delay == delay;

  @override
  int get hashCode => Object.hash(position, size, duration, delay);
}

/// A notification as one user on one device receives it.
@immutable
class NotifyItem {
  const NotifyItem({
    required this.id,
    required this.display,
    required this.level,
    required this.title,
    required this.createdAt,
    this.html = '',
    this.text = '',
    this.locale,
    this.direction = TextDirection.ltr,
    this.imageUrl,
    this.url,
    this.actions = const [],
    this.data = const {},
    this.priority = 0,
    this.dismissible = true,
    this.inbox = true,
    this.appearance = const NotifyAppearance(),
    this.endsAt,
    this.state = const NotifyState(),
  });

  factory NotifyItem.fromJson(Map<String, dynamic> json) {
    final image = json['imageUrl'] as String?;
    final url = json['url'] as String?;
    final locale = json['locale'] as String?;
    final data = json['data'];
    return NotifyItem(
      id: json['id'] as String,
      display: NotifyDisplay.parse(json['display']),
      level: NotifyLevel.parse(json['level']),
      title: json['title'] as String? ?? '',
      html: json['html'] as String? ?? '',
      text: json['text'] as String? ?? '',
      locale: locale == null || locale.isEmpty ? null : locale,
      direction: json['dir'] == 'rtl' ? TextDirection.rtl : TextDirection.ltr,
      imageUrl: image == null || image.isEmpty ? null : image,
      url: url == null || url.isEmpty ? null : url,
      actions: [
        for (final a in (json['actions'] as List<dynamic>? ?? const []))
          NotifyAction.fromJson(a as Map<String, dynamic>),
      ],
      data: data is Map<String, dynamic> ? data : const {},
      priority: (json['priority'] as num?)?.toInt() ?? 0,
      dismissible: json['dismissible'] != false,
      inbox: json['inbox'] != false,
      appearance: NotifyAppearance.fromJson(json['appearance']),
      createdAt: DateTime.tryParse(json['createdAt'] as String? ?? '') ?? DateTime.now(),
      endsAt: DateTime.tryParse(json['endsAt'] as String? ?? ''),
      state: NotifyState.fromJson(json['state'] as Map<String, dynamic>?),
    );
  }

  final String id;
  final NotifyDisplay display;
  final NotifyLevel level;

  /// The title, already translated for the client's locale.
  final String title;

  /// The body as safe HTML built by the server from escaped text. It only
  /// uses p, br, strong, em, del, code, a, ul, ol and li.
  final String html;

  /// The body as plain text.
  final String text;

  /// The translation that was used, or null for the default text.
  final String? locale;

  /// Writing direction of this notification's text.
  final TextDirection direction;

  final String? imageUrl;

  /// Opened when the notification itself is tapped: https://…, /path or an
  /// app deep link.
  final String? url;
  final List<NotifyAction> actions;

  /// Your own JSON payload, passed through unchanged.
  final Map<String, dynamic> data;

  final int priority;
  final bool dismissible;

  /// Whether the notification is also listed in the inbox.
  final bool inbox;

  /// How a toast, banner or modal is shown: position, size, duration and
  /// delay.
  final NotifyAppearance appearance;

  /// When the notification started being delivered.
  final DateTime createdAt;
  final DateTime? endsAt;
  final NotifyState state;

  /// True for inbox items the user has neither read nor dismissed.
  bool get isUnread => inbox && !state.read && !state.dismissed;

  NotifyItem copyWith({NotifyState? state}) => NotifyItem(
        id: id,
        display: display,
        level: level,
        title: title,
        createdAt: createdAt,
        html: html,
        text: text,
        locale: locale,
        direction: direction,
        imageUrl: imageUrl,
        url: url,
        actions: actions,
        data: data,
        priority: priority,
        dismissible: dismissible,
        inbox: inbox,
        appearance: appearance,
        endsAt: endsAt,
        state: state ?? this.state,
      );

  @override
  bool operator ==(Object other) => other is NotifyItem && other.id == id && other.state == state;

  @override
  int get hashCode => Object.hash(id, state);

  @override
  String toString() => 'NotifyItem($id, ${display.name}, "$title")';
}

/// The live notifications of the current user at one moment.
@immutable
class InboxSnapshot {
  const InboxSnapshot({this.items = const [], this.loaded = false});

  static const empty = InboxSnapshot();

  /// Every live notification, highest priority first.
  final List<NotifyItem> items;

  /// False until the first successful fetch.
  final bool loaded;

  /// Inbox notifications, newest first.
  List<NotifyItem> get inbox {
    final list = items.where((i) => i.inbox && !i.state.dismissed).toList();
    list.sort((a, b) => b.createdAt.compareTo(a.createdAt));
    return list;
  }

  /// Inbox notifications the user has not read.
  int get unread => items.where((i) => i.isUnread).length;

  /// Banners that are still open.
  List<NotifyItem> get banners =>
      items.where((i) => i.display == NotifyDisplay.banner && !i.state.dismissed).toList();

  /// Toasts that were not shown yet.
  List<NotifyItem> get pendingToasts =>
      items.where((i) => i.display == NotifyDisplay.toast && !i.state.seen).toList();

  /// Modals that still want attention, highest priority first.
  List<NotifyItem> get pendingModals => items
      .where((i) =>
          i.display == NotifyDisplay.modal &&
          !i.state.dismissed &&
          !(i.dismissible && i.state.clicked))
      .toList();

  NotifyItem? find(String id) {
    for (final i in items) {
      if (i.id == id) return i;
    }
    return null;
  }
}

/// An error answered by the NotifyCenter server, or a network failure
/// (with a null [statusCode]).
class NotifyCenterException implements Exception {
  const NotifyCenterException(this.message, {this.statusCode, this.code = 'error'});

  final String message;
  final int? statusCode;
  final String code;

  @override
  String toString() =>
      'NotifyCenterException(${statusCode ?? 'network'} $code): $message';
}

/// What the server offers for push. See [NotifyCenterClient.pushConfig].
@immutable
class PushConfig {
  const PushConfig({this.webPush = false, this.webPushKey = '', this.fcm = false, this.telegram = false, this.telegramBot = ''});

  factory PushConfig.fromJson(Map<String, dynamic> json) {
    Map<String, dynamic> part(String k) => (json[k] as Map<String, dynamic>?) ?? const {};
    return PushConfig(
      webPush: part('webPush')['enabled'] == true,
      webPushKey: part('webPush')['publicKey'] as String? ?? '',
      fcm: part('fcm')['enabled'] == true,
      telegram: part('telegram')['enabled'] == true,
      telegramBot: part('telegram')['bot'] as String? ?? '',
    );
  }

  /// Whether Web Push works, and the VAPID public key for browsers.
  final bool webPush;
  final String webPushKey;

  /// Whether this app has Firebase credentials, so FCM tokens get pushes.
  final bool fcm;

  /// Whether the server has a Telegram bot, and its username.
  final bool telegram;
  final String telegramBot;
}

/// A one-time link that connects a user's Telegram account.
@immutable
class TelegramLink {
  const TelegramLink({required this.url, required this.bot, required this.expiresAt});

  factory TelegramLink.fromJson(Map<String, dynamic> json) => TelegramLink(
        url: Uri.parse(json['url'] as String),
        bot: json['bot'] as String? ?? '',
        expiresAt: DateTime.tryParse(json['expiresAt'] as String? ?? '') ?? DateTime.now().add(const Duration(minutes: 15)),
      );

  /// `https://t.me/<bot>?start=<code>`. Open it with url_launcher.
  final Uri url;
  final String bot;
  final DateTime expiresAt;
}
