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
    this.actions = const [],
    this.data = const {},
    this.priority = 0,
    this.dismissible = true,
    this.inbox = true,
    this.endsAt,
    this.state = const NotifyState(),
  });

  factory NotifyItem.fromJson(Map<String, dynamic> json) {
    final image = json['imageUrl'] as String?;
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
      actions: [
        for (final a in (json['actions'] as List<dynamic>? ?? const []))
          NotifyAction.fromJson(a as Map<String, dynamic>),
      ],
      data: data is Map<String, dynamic> ? data : const {},
      priority: (json['priority'] as num?)?.toInt() ?? 0,
      dismissible: json['dismissible'] != false,
      inbox: json['inbox'] != false,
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
  final List<NotifyAction> actions;

  /// Your own JSON payload, passed through unchanged.
  final Map<String, dynamic> data;

  final int priority;
  final bool dismissible;

  /// Whether the notification is also listed in the inbox.
  final bool inbox;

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
        actions: actions,
        data: data,
        priority: priority,
        dismissible: dismissible,
        inbox: inbox,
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
