import 'dart:async';

import 'package:flutter/widgets.dart';
import 'package:url_launcher/url_launcher.dart';

import '../client.dart';
import '../models.dart';
import '../strings.dart';

/// Handles a button press. Return true when you handled it, so the default
/// (opening the button's URL) is skipped.
typedef NotifyActionHandler = FutureOr<bool> Function(BuildContext context, NotifyAction action, NotifyItem item);

/// Handles a link tapped in a notification body. Return true when handled.
typedef NotifyLinkHandler = FutureOr<bool> Function(BuildContext context, Uri uri);

/// Handles a tap on a notification that has a link ([NotifyItem.url]).
/// Return true when you handled it, so the link is not opened.
typedef NotifyOpenHandler = FutureOr<bool> Function(BuildContext context, NotifyItem item);

/// Makes a [NotifyCenterClient] available to the NotifyCenter widgets below
/// it, starts it, and pauses it while the app is in the background.
///
/// Put it above `MaterialApp` so pages and bottom sheets can reach it:
///
/// ```dart
/// NotifyCenterScope(
///   client: nc,
///   child: MaterialApp(
///     builder: (context, child) => NotifyCenterPopups(child: child!),
///     home: const HomePage(),
///   ),
/// )
/// ```
class NotifyCenterScope extends StatefulWidget {
  const NotifyCenterScope({
    super.key,
    required this.client,
    required this.child,
    this.strings,
    this.onAction,
    this.onLink,
    this.onOpen,
    this.autoStart = true,
    this.pauseInBackground = true,
  });

  final NotifyCenterClient client;
  final Widget child;

  /// UI labels. Defaults to the built-in strings for the client's locale.
  final NotifyCenterStrings? strings;

  /// Called when a notification button is pressed.
  final NotifyActionHandler? onAction;

  /// Called when a link in a notification body is tapped.
  final NotifyLinkHandler? onLink;

  /// Called when a notification with a link is tapped. Without it, links
  /// with a scheme (https://, myapp://) open outside the app and relative
  /// links go to [onLink].
  final NotifyOpenHandler? onOpen;

  /// Calls [NotifyCenterClient.start] when the scope is created.
  final bool autoStart;

  /// Pauses polling and the live stream while the app is in the background.
  final bool pauseInBackground;

  /// The client of the nearest scope. Widgets that call it rebuild when the
  /// notifications change.
  static NotifyCenterClient of(BuildContext context) => dataOf(context).client;

  /// Like [of], but returns null when there is no scope.
  static NotifyCenterClient? maybeOf(BuildContext context) =>
      context.dependOnInheritedWidgetOfExactType<_NotifyInherited>()?.data.client;

  /// The client, strings and handlers of the nearest scope.
  static NotifyCenterScopeData dataOf(BuildContext context) {
    final inherited = context.dependOnInheritedWidgetOfExactType<_NotifyInherited>();
    assert(inherited != null, 'No NotifyCenterScope found above this widget.');
    return inherited!.data;
  }

  /// Like [dataOf], without rebuilding the caller on changes. Use it in
  /// callbacks such as button handlers.
  static NotifyCenterScopeData read(BuildContext context) {
    final inherited = context.getInheritedWidgetOfExactType<_NotifyInherited>();
    assert(inherited != null, 'No NotifyCenterScope found above this widget.');
    return inherited!.data;
  }

  @override
  State<NotifyCenterScope> createState() => _NotifyCenterScopeState();
}

/// What a [NotifyCenterScope] provides.
@immutable
class NotifyCenterScopeData {
  const NotifyCenterScopeData({required this.client, this.customStrings, this.onAction, this.onLink, this.onOpen});

  final NotifyCenterClient client;
  final NotifyCenterStrings? customStrings;
  final NotifyActionHandler? onAction;
  final NotifyLinkHandler? onLink;
  final NotifyOpenHandler? onOpen;

  /// The labels to show: the scope's own, or the built-in ones for the
  /// client's current locale.
  NotifyCenterStrings get strings => customStrings ?? NotifyCenterStrings.forLocale(client.locale);
}

class _NotifyCenterScopeState extends State<NotifyCenterScope> {
  AppLifecycleListener? _lifecycle;

  @override
  void initState() {
    super.initState();
    if (widget.autoStart) unawaited(widget.client.start());
    if (widget.pauseInBackground) {
      _lifecycle = AppLifecycleListener(onStateChange: _onLifecycle);
    }
  }

  void _onLifecycle(AppLifecycleState state) {
    switch (state) {
      case AppLifecycleState.resumed:
        if (widget.autoStart) unawaited(widget.client.resume());
      case AppLifecycleState.paused:
      case AppLifecycleState.hidden:
      case AppLifecycleState.detached:
        widget.client.pause();
      case AppLifecycleState.inactive:
        break;
    }
  }

  @override
  void didUpdateWidget(NotifyCenterScope oldWidget) {
    super.didUpdateWidget(oldWidget);
    if (oldWidget.client != widget.client && widget.autoStart) {
      unawaited(widget.client.start());
    }
  }

  @override
  void dispose() {
    _lifecycle?.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    return _NotifyInherited(
      notifier: widget.client,
      data: NotifyCenterScopeData(
        client: widget.client,
        customStrings: widget.strings,
        onAction: widget.onAction,
        onLink: widget.onLink,
        onOpen: widget.onOpen,
      ),
      child: widget.child,
    );
  }
}

class _NotifyInherited extends InheritedNotifier<NotifyCenterClient> {
  const _NotifyInherited({required super.notifier, required this.data, required super.child});

  final NotifyCenterScopeData data;

  @override
  bool updateShouldNotify(_NotifyInherited oldWidget) =>
      super.updateShouldNotify(oldWidget) ||
      oldWidget.data.customStrings != data.customStrings ||
      oldWidget.data.onAction != data.onAction ||
      oldWidget.data.onLink != data.onLink ||
      oldWidget.data.onOpen != data.onOpen;
}

const _blockedSchemes = {'javascript', 'data', 'vbscript', 'file', 'blob', 'about'};

/// Opens [uri] outside the app. Relative links cannot be opened this way;
/// handle them with `onAction` or `onLink`.
Future<bool> openNotifyUri(Uri uri) async {
  if (!uri.hasScheme || _blockedSchemes.contains(uri.scheme.toLowerCase())) return false;
  try {
    return await launchUrl(uri, mode: LaunchMode.externalApplication);
  } catch (_) {
    return false;
  }
}

/// Runs a notification button: records the click, lets the scope's
/// `onAction` handle it, and otherwise opens the button's URL.
Future<void> runNotifyAction(BuildContext context, NotifyAction action, NotifyItem item) async {
  final scope = NotifyCenterScope.read(context);
  scope.client.click(item.id);
  final handler = scope.onAction;
  if (handler != null && await handler(context, action, item)) return;
  final url = action.url;
  if (url == null) return;
  final uri = Uri.tryParse(url);
  if (uri != null) await openNotifyUri(uri);
}

/// Opens a link from a notification body.
Future<void> runNotifyLink(BuildContext context, Uri uri) async {
  final handler = NotifyCenterScope.read(context).onLink;
  if (handler != null && await handler(context, uri)) return;
  await openNotifyUri(uri);
}

/// Opens a notification's own link: records the click, lets the scope's
/// `onOpen` handle it, and otherwise opens the link. Returns false when the
/// notification has no link.
Future<bool> runNotifyOpen(BuildContext context, NotifyItem item) async {
  final url = item.url;
  if (url == null) return false;
  final scope = NotifyCenterScope.read(context);
  scope.client.click(item.id);
  final handler = scope.onOpen;
  if (handler != null && await handler(context, item)) return true;
  final uri = Uri.tryParse(url);
  if (uri == null || !context.mounted) return true;
  if (uri.hasScheme) {
    await openNotifyUri(uri);
  } else {
    await runNotifyLink(context, uri);
  }
  return true;
}
