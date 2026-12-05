import 'dart:async';

// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';

import 'inbox.dart';
import 'scope.dart';

/// A bell button with the unread count. Opens the inbox sheet unless you
/// pass [onPressed].
///
/// ```dart
/// AppBar(actions: const [NotificationBell()])
/// ```
class NotificationBell extends StatelessWidget {
  const NotificationBell({
    super.key,
    this.onPressed,
    this.icon = const Icon(Icons.notifications_outlined),
    this.activeIcon = const Icon(Icons.notifications_active_outlined),
    this.color,
    this.badgeColor,
    this.maxCount = 99,
  });

  final VoidCallback? onPressed;

  /// Shown when there is nothing unread.
  final Widget icon;

  /// Shown when there are unread notifications.
  final Widget activeIcon;
  final Color? color;
  final Color? badgeColor;

  /// Counts above this show as "99+".
  final int maxCount;

  @override
  Widget build(BuildContext context) {
    final scope = NotifyCenterScope.dataOf(context);
    final unread = scope.client.unread;
    final strings = scope.strings;
    final label = unread > maxCount ? '${strings.number(maxCount)}+' : strings.number(unread);
    return IconButton(
      tooltip: unread > 0 ? '${strings.title} · ${strings.unread(unread)}' : strings.title,
      color: color,
      onPressed: onPressed ?? () => unawaited(showNotificationInbox(context)),
      icon: Badge(
        isLabelVisible: unread > 0,
        backgroundColor: badgeColor,
        label: Text(label),
        child: unread > 0 ? activeIcon : icon,
      ),
    );
  }
}
