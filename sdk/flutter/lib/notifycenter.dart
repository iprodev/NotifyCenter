/// Flutter client and widgets for NotifyCenter, a self-hosted in-app
/// notification service.
///
/// * [NotifyCenterClient] fetches and syncs one user's notifications.
/// * [NotifyCenterScope] provides the client to the widgets below it.
/// * [NotifyCenterPopups] shows banners, toasts and modals over your app.
/// * [NotificationBell] and [NotificationInbox] show the inbox.
library;

export 'src/client.dart';
export 'src/html.dart';
export 'src/models.dart';
export 'src/sse.dart' show SseEvent, parseSse;
export 'src/strings.dart';
export 'src/widgets/bell.dart';
export 'src/widgets/body.dart';
export 'src/widgets/inbox.dart';
export 'src/widgets/popups.dart';
export 'src/widgets/scope.dart';
export 'src/widgets/style.dart';
