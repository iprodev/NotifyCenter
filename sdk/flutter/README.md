# NotifyCenter for Flutter

Flutter client and widgets for [NotifyCenter](https://github.com/iprodev/NotifyCenter), a self-hosted in-app notification service. Notifications you publish in the admin panel or from your backend show up in your app as:

- a **bell** with an unread badge and an **inbox** sheet,
- **toasts** that pop up once,
- **banners** across the top until closed,
- **modals**, which can also be made impossible to close (for example to force an update).

They update live over Server-Sent Events, are translated for the user's language and are laid out right to left for Persian, Kurdish and Arabic.

## Install

The package is not on pub.dev yet. Add it from GitHub:

```yaml
dependencies:
  notifycenter:
    git:
      url: https://github.com/iprodev/NotifyCenter.git
      path: sdk/flutter
```

## Use

```dart
import 'package:notifycenter/notifycenter.dart';

final notifications = NotifyCenterClient(
  server: Uri.parse('https://notify.example.com'),
  publicKey: 'pk_…',            // the app's public key from the admin panel
  user: currentUser.id,         // or a device ID when nobody is signed in
  locale: 'fa',                 // defaults to the device language
  version: '1.4.0',             // for version targeting
  tags: ['pro'],                // for tag targeting
);

void main() => runApp(
      NotifyCenterScope(
        client: notifications,
        child: MaterialApp(
          // Banners, toasts and modals over every page.
          builder: (context, child) => NotifyCenterPopups(child: child!),
          home: const HomePage(),
        ),
      ),
    );

class HomePage extends StatelessWidget {
  const HomePage({super.key});

  @override
  Widget build(BuildContext context) => Scaffold(
        appBar: AppBar(title: const Text('Shop'), actions: const [NotificationBell()]),
      );
}
```

`NotifyCenterScope` starts the client, and pauses polling and the stream while the app is in the background. Put it above `MaterialApp` so that pages and sheets can reach it.

### Widgets

| Widget | |
|---|---|
| `NotifyCenterPopups` | Banners (they push the app down, or sit at the bottom), toasts and modals. Options: `banners`, `toasts`, `modals`, `toastDuration`, `toastPosition`, `maxToasts`. Each notification's `appearance` (position, size, duration, delay, set in the admin panel) wins over these |
| `NotificationBell` | Icon button with the unread count; opens the inbox sheet unless you pass `onPressed` |
| `NotificationInbox` | The inbox list with a header and "mark all as read". Use it in a page or drawer |
| `showNotificationInbox(context)` | Opens the inbox as a bottom sheet |
| `NotificationTile`, `NotificationBody`, `NotificationActions` | Building blocks for your own layout |

Tap an inbox row to mark it read, long-press to toggle read, and swipe to dismiss.

### Buttons and links

Pressing a button records a click. Then `onAction` on the scope runs. Return `true` to handle the button yourself, for example to route a path:

```dart
NotifyCenterScope(
  client: notifications,
  onAction: (context, action, item) {
    if (action.url?.startsWith('/') ?? false) {
      Navigator.of(context).pushNamed(action.url!);
      return true;
    }
    return false; // https://… and deep links open with url_launcher
  },
  child: …,
)
```

Tapping a notification that has a link (`item.url`) records a click and opens the link. `onOpen` on the scope can handle it instead, for example to route `/orders/7` inside the app:

```dart
NotifyCenterScope(
  client: notifications,
  onOpen: (context, item) {
    if (item.url!.startsWith('/')) {
      Navigator.of(context).pushNamed(item.url!);
      return true;
    }
    return false;
  },
  child: …,
)
```

For opening links, the default needs [url_launcher](https://pub.dev/packages/url_launcher) set up as its docs describe. On Android 11 and later and on iOS, that means declaring the `https` scheme in your manifest or Info.plist.

### Without the widgets

`NotifyCenterClient` is a `ChangeNotifier`:

```dart
notifications.addListener(() => print('${notifications.unread} unread'));
notifications.onNotification.listen((item) => print('new: ${item.title}'));

notifications.markRead(id);
notifications.markUnread(id);
notifications.click(id);
notifications.dismiss(id);
await notifications.markAllRead();

await notifications.setUser(newUserId);  // after sign-in
notifications.setLocale('ckb');
```

The snapshot has views for each display type: `snapshot.inbox`, `snapshot.unread`, `snapshot.banners`, `snapshot.pendingToasts` and `snapshot.pendingModals`. Each `NotifyItem` carries `title`, `html`, `text`, `direction`, `level`, `url`, `actions`, `imageUrl`, your `data` and the user's `state`.

### Signed users

When the app requires signed users (a switch in the admin panel under Settings → Advanced), your backend computes `userHash = HMAC-SHA256(signing secret, user ID)` in hex and sends it to the app, for example in the sign-in response. Pass it next to the user ID:

```dart
final notifications = NotifyCenterClient(
  server: Uri.parse('https://notify.example.com'),
  publicKey: 'pk_…',
  user: session.userId,
  userHash: session.notifyHash,
);

await notifications.setUser(newUserId, userHash: newHash); // after sign-in
```

Without it, anyone who has the public key could read another user's inbox.

### Push notifications (FCM)

Notifications published with `"push": true` (a switch in the composer) are also sent as push notifications, so they reach the phone while the app is closed. Set it up once:

1. In the admin panel, open **Settings → Push → Android and iOS** and add the service account JSON of your Firebase project (Project settings → Service accounts → Generate new private key).
2. Add [firebase_messaging](https://pub.dev/packages/firebase_messaging) to your app as its docs describe.
3. Register the device token with NotifyCenter:

```dart
final messaging = FirebaseMessaging.instance;
await messaging.requestPermission();
final token = await messaging.getToken();
if (token != null) await notifications.registerPushToken(token);
messaging.onTokenRefresh.listen(notifications.registerPushToken);

// The push carries the notification's link and ID in its data.
FirebaseMessaging.onMessageOpenedApp.listen((message) {
  notifications.trackPushOpen(message.data); // counts the open in the report
  final url = message.data['nc_url'];
  if (url != null && url.isNotEmpty) openLink(url);
});
```

The data of each push has `nc_id`, `nc_app`, `nc_level`, `nc_display`, `nc_url`, `nc_data` (your `data` as JSON) and `nc_delivery`, which `trackPushOpen` sends back so the admin panel's delivery report shows how many pushes were opened. The client registers the token again by itself when you call `setUser`, `setLocale`, `setTags`, `setVersion` or `setPlatform`, so targeting keeps working. Call `unregisterPushToken()` when the user signs out.

### Telegram

When the server has a Telegram bot (Settings in the admin panel), users can get their notifications in Telegram too:

```dart
final link = await notifications.telegramLink(); // valid for a few minutes
await launchUrl(link.url, mode: LaunchMode.externalApplication);
```

Telegram opens the bot, the user taps **Start**, and the chat is connected. `/stop` in the chat disconnects it. `pushConfig()` tells you whether the server has a bot (`telegram`, `telegramBot`) and whether this app has Firebase credentials (`fcm`).

### Languages

The widget labels come in English, Persian, Sorani and Kurmanji Kurdish, Arabic, Swedish, German, Turkish, French, Spanish, Russian, Ukrainian and Chinese (simplified). Persian, Sorani and Arabic use their own digits. Pass `strings:` to the scope to use your own labels.

## Statistics

When the app has statistics on in the admin panel, record screens and events:

```dart
client.trackScreen('/settings');
client.trackEvent('purchase', props: {'plan': 'pro'}, value: 29.5);

// What you know about the user, for {{name}} placeholders and segments.
await client.identify({'name': 'Sara', 'plan': 'pro'});
```

They show on the panel's analytics page, and an event counts as a conversion of the notification the user tapped last. Pass `analytics: false` to the client to never send them, and `trackAnonymous: true` only when a signed-out user agreed to be counted by their anonymous ID.

## Example

[`example/lib/main.dart`](example/lib/main.dart) is a complete app. Create the platform folders with `flutter create .` inside `example/`, then run:

```bash
flutter run --dart-define=NC_SERVER=https://notify.example.com --dart-define=NC_KEY=pk_… --dart-define=NC_USER=42
```

## License

MIT © Hemin Chawroka Yekshava
