import 'dart:async';

// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter/scheduler.dart';

import '../client.dart';
import '../models.dart';
import 'body.dart';
import 'inbox.dart';
import 'scope.dart';
import 'style.dart';

/// Where toasts appear.
enum NotifyToastPosition { top, bottom }

/// Shows banners, toasts and modals on top of your app.
///
/// Place it in `MaterialApp.builder` so it covers every page:
///
/// ```dart
/// MaterialApp(builder: (context, child) => NotifyCenterPopups(child: child!))
/// ```
///
/// Banners sit above the app and push it down. Toasts appear at the top
/// (or bottom) and close by themselves. A modal covers the app until it is
/// closed or one of its buttons is pressed; modals that are not dismissible
/// stay until they end.
class NotifyCenterPopups extends StatefulWidget {
  const NotifyCenterPopups({
    super.key,
    required this.child,
    this.banners = true,
    this.toasts = true,
    this.modals = true,
    this.toastDuration = const Duration(seconds: 6),
    this.toastPosition = NotifyToastPosition.top,
    this.maxToasts = 3,
    this.maxBanners = 2,
  });

  final Widget child;
  final bool banners;
  final bool toasts;
  final bool modals;

  /// How long toasts stay. A notification can override it with a
  /// `duration` in milliseconds in its data; zero keeps it open.
  final Duration toastDuration;
  final NotifyToastPosition toastPosition;
  final int maxToasts;
  final int maxBanners;

  @override
  State<NotifyCenterPopups> createState() => _NotifyCenterPopupsState();
}

class _NotifyCenterPopupsState extends State<NotifyCenterPopups> {
  NotifyCenterClient? _client;
  final Set<String> _shownToasts = {};
  final List<NotifyItem> _toasts = [];
  final Map<String, Timer> _timers = {};
  final Set<String> _closed = {};

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    final client = NotifyCenterScope.of(context);
    if (!identical(client, _client)) {
      _client?.removeListener(_onChange);
      _client = client;
      client.addListener(_onChange);
      WidgetsBinding.instance.addPostFrameCallback((_) => _onChange());
    }
  }

  @override
  void dispose() {
    _client?.removeListener(_onChange);
    for (final t in _timers.values) {
      t.cancel();
    }
    _timers.clear();
    super.dispose();
  }

  Duration _durationFor(NotifyItem item) {
    final ms = item.data['duration'];
    if (ms is num) return Duration(milliseconds: ms.toInt());
    return widget.toastDuration;
  }

  void _onChange() {
    final client = _client;
    if (client == null || !mounted) return;
    final snap = client.snapshot;
    var changed = false;

    if (widget.toasts) {
      for (final item in snap.pendingToasts) {
        if (_shownToasts.contains(item.id) || _toasts.length >= widget.maxToasts) continue;
        _shownToasts.add(item.id);
        _toasts.add(item);
        final d = _durationFor(item);
        if (d > Duration.zero) _timers[item.id] = Timer(d, () => _removeToast(item.id));
        changed = true;
        client.markSeen(item.id);
      }
    }
    // Keep visible toasts in sync with updated content, and drop deleted ones.
    for (var i = _toasts.length - 1; i >= 0; i--) {
      final fresh = snap.find(_toasts[i].id);
      if (fresh == null && snap.loaded) {
        _timers.remove(_toasts[i].id)?.cancel();
        _toasts.removeAt(i);
        changed = true;
      }
    }
    if (widget.banners) {
      for (final b in _visibleBanners(snap)) {
        if (!b.state.seen) client.markSeen(b.id);
      }
    }
    final modal = _modal(snap);
    if (modal != null && !modal.state.seen) client.markSeen(modal.id);
    if (changed) _rebuild();
  }

  void _rebuild() {
    if (!mounted) return;
    if (SchedulerBinding.instance.schedulerPhase == SchedulerPhase.persistentCallbacks) {
      WidgetsBinding.instance.addPostFrameCallback((_) {
        if (mounted) setState(() {});
      });
    } else {
      setState(() {});
    }
  }

  void _removeToast(String id) {
    _timers.remove(id)?.cancel();
    final before = _toasts.length;
    _toasts.removeWhere((t) => t.id == id);
    if (_toasts.length != before) {
      _rebuild();
      _onChange();
    }
  }

  List<NotifyItem> _visibleBanners(InboxSnapshot snap) => widget.banners
      ? snap.banners.where((b) => !_closed.contains(b.id)).take(widget.maxBanners).toList()
      : const [];

  NotifyItem? _modal(InboxSnapshot snap) {
    if (!widget.modals) return null;
    for (final m in snap.pendingModals) {
      if (!_closed.contains(m.id)) return m;
    }
    return null;
  }

  void _close(NotifyItem item, {bool dismiss = true}) {
    _closed.add(item.id);
    if (dismiss) _client?.dismiss(item.id);
    _rebuild();
  }

  @override
  Widget build(BuildContext context) {
    final scope = NotifyCenterScope.dataOf(context);
    final snap = scope.client.snapshot;
    final banners = _visibleBanners(snap);
    final modal = _modal(snap);
    final padding = MediaQuery.paddingOf(context);
    final toasts = [for (final t in _toasts) snap.find(t.id) ?? t];

    return Stack(
      children: [
        Column(
          children: [
            for (var i = 0; i < banners.length; i++)
              _BannerView(
                key: ValueKey('banner-${banners[i].id}'),
                item: banners[i],
                topInset: i == 0 ? padding.top : 0,
                onClose: () => _close(banners[i]),
                onAction: (_) {
                  if (banners[i].dismissible) _close(banners[i], dismiss: false);
                },
                onOpen: () {
                  final b = banners[i];
                  unawaited(runNotifyOpen(context, b));
                  if (b.dismissible) _close(b, dismiss: false);
                },
              ),
            Expanded(
              child: MediaQuery.removePadding(
                context: context,
                removeTop: banners.isNotEmpty,
                child: widget.child,
              ),
            ),
          ],
        ),
        if (toasts.isNotEmpty)
          Positioned(
            left: 0,
            right: 0,
            top: widget.toastPosition == NotifyToastPosition.top ? 0 : null,
            bottom: widget.toastPosition == NotifyToastPosition.bottom ? 0 : null,
            child: SafeArea(
              child: Padding(
                padding: const EdgeInsets.all(12),
                child: Center(
                  child: ConstrainedBox(
                    constraints: const BoxConstraints(maxWidth: 440),
                    child: Column(
                      mainAxisSize: MainAxisSize.min,
                      verticalDirection: widget.toastPosition == NotifyToastPosition.top
                          ? VerticalDirection.down
                          : VerticalDirection.up,
                      children: [
                        for (final t in toasts)
                          Padding(
                            key: ValueKey('toast-${t.id}'),
                            padding: const EdgeInsets.only(bottom: 8),
                            child: _ToastView(
                              item: t,
                              duration: _durationFor(t),
                              fromTop: widget.toastPosition == NotifyToastPosition.top,
                              onClose: () => _removeToast(t.id),
                            ),
                          ),
                      ],
                    ),
                  ),
                ),
              ),
            ),
          ),
        if (modal != null)
          Positioned.fill(
            child: _ModalView(
              key: ValueKey('modal-${modal.id}'),
              item: modal,
              onClose: () => _close(modal),
              onAction: (_) {
                if (modal.dismissible) _close(modal, dismiss: false);
              },
            ),
          ),
      ],
    );
  }
}

class _BannerView extends StatelessWidget {
  const _BannerView({
    super.key,
    required this.item,
    required this.topInset,
    required this.onClose,
    required this.onAction,
    required this.onOpen,
  });

  final NotifyItem item;
  final double topInset;
  final VoidCallback onClose;
  final void Function(NotifyAction action) onAction;
  final VoidCallback onOpen;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = NotifyLevelColors.of(item.level, theme.brightness);
    final textStyle = theme.textTheme.bodyMedium?.copyWith(color: c.foreground);
    return Directionality(
      textDirection: item.direction,
      child: Material(
        color: c.background,
        child: InkWell(
          onTap: item.url != null ? onOpen : null,
          child: Padding(
            padding: EdgeInsets.fromLTRB(16, topInset + 10, 8, 10),
            child: Row(
              crossAxisAlignment: CrossAxisAlignment.start,
              children: [
                Padding(
                  padding: const EdgeInsets.only(top: 2),
                  child: Icon(notifyLevelIcon(item.level), color: c.foreground, size: 20),
                ),
                const SizedBox(width: 10),
                Expanded(
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(item.title, style: textStyle?.copyWith(fontWeight: FontWeight.w700)),
                      if (item.html.isNotEmpty || item.text.isNotEmpty)
                        NotificationBody(item: item, style: textStyle?.copyWith(color: c.foreground.withValues(alpha: 0.9))),
                      if (item.actions.isNotEmpty) ...[
                        const SizedBox(height: 6),
                        Theme(
                          data: theme.copyWith(
                            colorScheme: theme.colorScheme.copyWith(primary: c.foreground, onPrimary: c.background),
                          ),
                          child: NotificationActions(item: item, dense: true, onPressed: onAction),
                        ),
                      ],
                    ],
                  ),
                ),
                if (item.dismissible)
                  _CloseButton(color: c.foreground, onPressed: onClose, label: NotifyCenterScope.dataOf(context).strings.dismiss),
              ],
            ),
          ),
        ),
      ),
    );
  }
}

class _CloseButton extends StatelessWidget {
  const _CloseButton({required this.onPressed, required this.label, this.color});

  final VoidCallback onPressed;
  final String label;
  final Color? color;

  @override
  Widget build(BuildContext context) {
    return Semantics(
      button: true,
      label: label,
      child: InkResponse(
        onTap: onPressed,
        radius: 20,
        child: Padding(
          padding: const EdgeInsets.all(6),
          child: Icon(Icons.close_rounded, size: 20, color: color),
        ),
      ),
    );
  }
}

class _ToastView extends StatelessWidget {
  const _ToastView({required this.item, required this.duration, required this.fromTop, required this.onClose});

  final NotifyItem item;
  final Duration duration;
  final bool fromTop;
  final VoidCallback onClose;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final c = NotifyLevelColors.of(item.level, theme.brightness);
    final strings = NotifyCenterScope.dataOf(context).strings;
    final card = Material(
      elevation: 8,
      shadowColor: Colors.black38,
      color: theme.colorScheme.surface,
      surfaceTintColor: Colors.transparent,
      borderRadius: BorderRadius.circular(16),
      clipBehavior: Clip.antiAlias,
      child: Stack(
        children: [
          InkWell(
            onTap: item.url == null
                ? null
                : () {
                    unawaited(runNotifyOpen(context, item));
                    onClose();
                  },
            child: Padding(
              padding: const EdgeInsetsDirectional.fromSTEB(14, 14, 6, 14),
              child: Row(
                crossAxisAlignment: CrossAxisAlignment.start,
                children: [
                  NotifyLevelBadge(level: item.level, size: 34),
                  const SizedBox(width: 12),
                  Expanded(
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        Text(item.title, style: theme.textTheme.titleSmall?.copyWith(fontWeight: FontWeight.w700)),
                        if (item.html.isNotEmpty || item.text.isNotEmpty) ...[
                          const SizedBox(height: 2),
                          NotificationBody(item: item),
                        ],
                        if (item.actions.isNotEmpty) ...[
                          const SizedBox(height: 8),
                          NotificationActions(item: item, dense: true, onPressed: (_) => onClose()),
                        ],
                      ],
                    ),
                  ),
                  _CloseButton(onPressed: onClose, label: strings.close, color: theme.colorScheme.onSurfaceVariant),
                ],
              ),
            ),
          ),
          if (duration > Duration.zero)
            Positioned(
              left: 0,
              right: 0,
              bottom: 0,
              child: TweenAnimationBuilder<double>(
                tween: Tween(begin: 1, end: 0),
                duration: duration,
                builder: (context, v, _) => Align(
                  alignment: AlignmentDirectional.centerStart,
                  child: FractionallySizedBox(
                    widthFactor: v,
                    child: Container(height: 3, color: c.foreground.withValues(alpha: 0.4)),
                  ),
                ),
              ),
            ),
        ],
      ),
    );
    return Directionality(
      textDirection: item.direction,
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: 1),
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
        builder: (context, v, child) => Opacity(
          opacity: v,
          child: Transform.translate(offset: Offset(0, (1 - v) * (fromTop ? -12 : 12)), child: child),
        ),
        child: Dismissible(
          key: ValueKey('swipe-${item.id}'),
          direction: DismissDirection.horizontal,
          onDismissed: (_) => onClose(),
          child: card,
        ),
      ),
    );
  }
}

class _ModalView extends StatelessWidget {
  const _ModalView({super.key, required this.item, required this.onClose, required this.onAction});

  final NotifyItem item;
  final VoidCallback onClose;
  final void Function(NotifyAction action) onAction;

  @override
  Widget build(BuildContext context) {
    final theme = Theme.of(context);
    final strings = NotifyCenterScope.dataOf(context).strings;
    final narrow = MediaQuery.sizeOf(context).width < 520;
    final radius = narrow
        ? const BorderRadius.vertical(top: Radius.circular(24))
        : BorderRadius.circular(22);
    final image = item.imageUrl;

    final card = Material(
      color: theme.colorScheme.surface,
      surfaceTintColor: Colors.transparent,
      borderRadius: radius,
      clipBehavior: Clip.antiAlias,
      elevation: 12,
      child: ConstrainedBox(
        constraints: BoxConstraints(
          maxWidth: narrow ? double.infinity : 440,
          maxHeight: MediaQuery.sizeOf(context).height * 0.9,
        ),
        child: Stack(
          children: [
            SingleChildScrollView(
              child: Column(
                mainAxisSize: MainAxisSize.min,
                crossAxisAlignment: CrossAxisAlignment.stretch,
                children: [
                  if (image != null)
                    Image.network(
                      image,
                      height: 200,
                      fit: BoxFit.cover,
                      errorBuilder: (context, error, stackTrace) => const SizedBox.shrink(),
                    ),
                  Padding(
                    padding: EdgeInsets.fromLTRB(24, 24, 24, 20 + (narrow ? MediaQuery.paddingOf(context).bottom : 0)),
                    child: Column(
                      crossAxisAlignment: CrossAxisAlignment.start,
                      children: [
                        if (image == null) ...[
                          NotifyLevelBadge(level: item.level, size: 44),
                          const SizedBox(height: 14),
                        ],
                        Text(item.title, style: theme.textTheme.titleLarge?.copyWith(fontWeight: FontWeight.w700)),
                        if (item.html.isNotEmpty || item.text.isNotEmpty) ...[
                          const SizedBox(height: 8),
                          NotificationBody(item: item, style: theme.textTheme.bodyLarge?.copyWith(color: theme.colorScheme.onSurfaceVariant)),
                        ],
                        if (item.actions.isNotEmpty) ...[
                          const SizedBox(height: 20),
                          SizedBox(
                            width: double.infinity,
                            child: NotificationActions(item: item, onPressed: onAction),
                          ),
                        ],
                      ],
                    ),
                  ),
                ],
              ),
            ),
            if (item.dismissible)
              PositionedDirectional(
                top: 10,
                end: 10,
                child: Material(
                  color: theme.colorScheme.surface.withValues(alpha: 0.9),
                  shape: const CircleBorder(),
                  child: _CloseButton(onPressed: onClose, label: strings.close, color: theme.colorScheme.onSurface),
                ),
              ),
          ],
        ),
      ),
    );

    return Directionality(
      textDirection: item.direction,
      child: TweenAnimationBuilder<double>(
        tween: Tween(begin: 0, end: 1),
        duration: const Duration(milliseconds: 220),
        curve: Curves.easeOutCubic,
        builder: (context, v, child) => Opacity(opacity: v, child: child),
        child: GestureDetector(
          behavior: HitTestBehavior.opaque,
          onTap: item.dismissible ? onClose : null,
          child: ColoredBox(
            color: Colors.black.withValues(alpha: 0.5),
            child: SafeArea(
              bottom: !narrow,
              child: Align(
                alignment: narrow ? Alignment.bottomCenter : Alignment.center,
                child: Padding(
                  padding: narrow ? EdgeInsets.zero : const EdgeInsets.all(20),
                  // Taps on the card must not close the modal.
                  child: GestureDetector(onTap: () {}, child: card),
                ),
              ),
            ),
          ),
        ),
      ),
    );
  }
}
