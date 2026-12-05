import 'dart:async';

// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';

import '../models.dart';
import 'body.dart';
import 'scope.dart';
import 'style.dart';

/// Opens the inbox as a bottom sheet.
Future<void> showNotificationInbox(BuildContext context) {
  final scope = NotifyCenterScope.read(context);
  return showModalBottomSheet<void>(
    context: context,
    isScrollControlled: true,
    useSafeArea: true,
    showDragHandle: true,
    builder: (sheetContext) => NotifyCenterScope(
      client: scope.client,
      strings: scope.customStrings,
      onAction: scope.onAction,
      onLink: scope.onLink,
      autoStart: false,
      pauseInBackground: false,
      child: DraggableScrollableSheet(
        expand: false,
        initialChildSize: 0.6,
        minChildSize: 0.3,
        maxChildSize: 0.95,
        builder: (context, controller) => NotificationInbox(scrollController: controller),
      ),
    ),
  );
}

/// The list of inbox notifications with a header. Use it in a page, a
/// drawer or a sheet. Items are marked as seen while it is shown.
class NotificationInbox extends StatefulWidget {
  const NotificationInbox({
    super.key,
    this.showHeader = true,
    this.scrollController,
    this.padding = const EdgeInsets.fromLTRB(8, 0, 8, 16),
    this.emptyBuilder,
  });

  final bool showHeader;
  final ScrollController? scrollController;
  final EdgeInsetsGeometry padding;

  /// Builds the view shown when there are no notifications.
  final WidgetBuilder? emptyBuilder;

  @override
  State<NotificationInbox> createState() => _NotificationInboxState();
}

class _NotificationInboxState extends State<NotificationInbox> {
  void _markSeen(List<NotifyItem> items) {
    final unseen = items.where((i) => !i.state.seen).map((i) => i.id).toList();
    if (unseen.isEmpty) return;
    final client = NotifyCenterScope.read(context).client;
    WidgetsBinding.instance.addPostFrameCallback((_) {
      for (final id in unseen) {
        client.markSeen(id);
      }
    });
  }

  @override
  Widget build(BuildContext context) {
    final scope = NotifyCenterScope.dataOf(context);
    final client = scope.client;
    final strings = scope.strings;
    final theme = Theme.of(context);
    final items = client.snapshot.inbox;
    final unread = client.unread;
    _markSeen(items);

    final header = widget.showHeader
        ? Padding(
            padding: const EdgeInsetsDirectional.fromSTEB(20, 4, 8, 8),
            child: Row(
              children: [
                Expanded(child: Text(strings.title, style: theme.textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700))),
                if (unread > 0)
                  Text(strings.unread(unread), style: theme.textTheme.labelMedium?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
                IconButton(
                  tooltip: strings.markAllRead,
                  onPressed: unread == 0 ? null : () => unawaited(client.markAllRead()),
                  icon: const Icon(Icons.done_all_rounded),
                ),
              ],
            ),
          )
        : null;

    Widget body;
    if (!client.loaded && client.lastError == null) {
      body = const Padding(padding: EdgeInsets.all(40), child: Center(child: CircularProgressIndicator()));
    } else if (items.isEmpty) {
      body = widget.emptyBuilder?.call(context) ?? _Empty(text: strings.empty);
    } else {
      body = ListView.separated(
        controller: widget.scrollController,
        padding: widget.padding,
        itemCount: items.length,
        separatorBuilder: (context, index) => const SizedBox(height: 2),
        itemBuilder: (context, i) => NotificationTile(key: ValueKey(items[i].id), item: items[i]),
      );
    }

    return Directionality(
      textDirection: strings.rtl ? TextDirection.rtl : Directionality.of(context),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        crossAxisAlignment: CrossAxisAlignment.stretch,
        children: [
          ?header,
          if (items.isEmpty || !client.loaded) body else Flexible(child: body),
        ],
      ),
    );
  }
}

class _Empty extends StatelessWidget {
  const _Empty({required this.text});

  final String text;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 48, horizontal: 24),
      child: Column(
        mainAxisSize: MainAxisSize.min,
        children: [
          Container(
            width: 64,
            height: 64,
            decoration: BoxDecoration(color: theme.colorScheme.surfaceContainerHighest, shape: BoxShape.circle),
            child: Icon(Icons.notifications_none_rounded, size: 30, color: theme.colorScheme.onSurfaceVariant),
          ),
          const SizedBox(height: 12),
          Text(text, textAlign: TextAlign.center, style: theme.textTheme.bodyMedium?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
        ],
      ),
    );
  }
}

/// One inbox row. Tap to mark it read, long-press to toggle read, swipe to
/// dismiss when the notification allows it.
class NotificationTile extends StatelessWidget {
  const NotificationTile({super.key, required this.item});

  final NotifyItem item;

  @override
  Widget build(BuildContext context) {
    final scope = NotifyCenterScope.dataOf(context);
    final client = scope.client;
    final strings = scope.strings;
    final theme = Theme.of(context);
    final unread = !item.state.read;

    final content = Directionality(
      textDirection: item.direction,
      child: Material(
        color: unread ? theme.colorScheme.primary.withValues(alpha: 0.05) : Colors.transparent,
        borderRadius: BorderRadius.circular(14),
        clipBehavior: Clip.antiAlias,
        child: InkWell(
          onTap: item.url != null
              ? () => unawaited(runNotifyOpen(context, item))
              : unread
                  ? () => client.markRead(item.id)
                  : null,
          onLongPress: () => unread ? client.markRead(item.id) : client.markUnread(item.id),
          child: Padding(
            padding: const EdgeInsets.fromLTRB(12, 12, 12, 12),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                NotifyLevelBadge(level: item.level),
                const SizedBox(width: 12),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Row(
                        children: [
                          Flexible(
                            child: Text(
                              item.title,
                              style: theme.textTheme.titleSmall?.copyWith(fontWeight: unread ? FontWeight.w700 : FontWeight.w600),
                            ),
                          ),
                          if (unread) ...[
                            const SizedBox(width: 8),
                            Container(
                              width: 8,
                              height: 8,
                              decoration: BoxDecoration(color: theme.colorScheme.primary, shape: BoxShape.circle),
                            ),
                          ],
                        ],
                      ),
                      if (item.html.isNotEmpty || item.text.isNotEmpty) ...[
                        const SizedBox(height: 2),
                        NotificationBody(item: item),
                      ],
                      if (item.imageUrl case final url?) ...[
                        const SizedBox(height: 8),
                        ClipRRect(
                          borderRadius: BorderRadius.circular(10),
                          child: Image.network(
                            url,
                            height: 160,
                            width: double.infinity,
                            fit: BoxFit.cover,
                            errorBuilder: (context, error, stackTrace) => const SizedBox.shrink(),
                          ),
                        ),
                      ],
                      if (item.actions.isNotEmpty) ...[
                        const SizedBox(height: 8),
                        NotificationActions(item: item, dense: true),
                      ],
                      const SizedBox(height: 4),
                      Text(
                        strings.timeAgo(item.createdAt),
                        style: theme.textTheme.labelSmall?.copyWith(color: theme.colorScheme.onSurfaceVariant),
                        textDirection: strings.rtl ? TextDirection.rtl : TextDirection.ltr,
                      ),
                    ],
                  ),
                ),
              ],
            ),
          ),
        ),
      ),
    );

    if (!item.dismissible) return content;
    return Dismissible(
      key: ValueKey('dismiss-${item.id}'),
      direction: DismissDirection.horizontal,
      onDismissed: (_) => client.dismiss(item.id),
      background: _swipeBackground(context, strings.dismiss, AlignmentDirectional.centerStart),
      secondaryBackground: _swipeBackground(context, strings.dismiss, AlignmentDirectional.centerEnd),
      child: content,
    );
  }

  Widget _swipeBackground(BuildContext context, String label, AlignmentGeometry alignment) {
    final theme = Theme.of(context);
    return Container(
      alignment: alignment,
      padding: const EdgeInsets.symmetric(horizontal: 20),
      decoration: BoxDecoration(color: theme.colorScheme.errorContainer, borderRadius: BorderRadius.circular(14)),
      child: Icon(Icons.delete_outline_rounded, color: theme.colorScheme.onErrorContainer, semanticLabel: label),
    );
  }
}

/// The buttons of a notification. The first one is the primary button.
class NotificationActions extends StatelessWidget {
  const NotificationActions({super.key, required this.item, this.dense = false, this.onPressed});

  final NotifyItem item;
  final bool dense;

  /// Called after a button ran, for example to close a popup.
  final void Function(NotifyAction action)? onPressed;

  @override
  Widget build(BuildContext context) {
    final style = dense
        ? const ButtonStyle(
            visualDensity: VisualDensity.compact,
            tapTargetSize: MaterialTapTargetSize.shrinkWrap,
          )
        : null;
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      children: [
        for (var i = 0; i < item.actions.length; i++)
          _button(context, item.actions[i], i == 0, style),
      ],
    );
  }

  Widget _button(BuildContext context, NotifyAction action, bool primary, ButtonStyle? style) {
    void press() {
      unawaited(runNotifyAction(context, action, item));
      onPressed?.call(action);
    }

    final label = Text(action.label);
    return primary
        ? FilledButton(style: style, onPressed: press, child: label)
        : OutlinedButton(style: style, onPressed: press, child: label);
  }
}
