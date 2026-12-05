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
| `NotifyCenterPopups` | Banners (they push the app down), toasts and modals. Options: `banners`, `toasts`, `modals`, `toastDuration`, `toastPosition`, `maxToasts` |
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

The snapshot has views for each display type: `snapshot.inbox`, `snapshot.unread`, `snapshot.banners`, `snapshot.pendingToasts` and `snapshot.pendingModals`. Each `NotifyItem` carries `title`, `html`, `text`, `direction`, `level`, `actions`, `imageUrl`, your `data` and the user's `state`.

### Languages

The widget labels come in English, Persian, Sorani and Kurmanji Kurdish, Arabic, Swedish, German and Turkish. Persian, Sorani and Arabic use their own digits. Pass `strings:` to the scope to use your own labels.

## Example

[`example/lib/main.dart`](example/lib/main.dart) is a complete app. Create the platform folders with `flutter create .` inside `example/`, then run:

```bash
flutter run --dart-define=NC_SERVER=https://notify.example.com --dart-define=NC_KEY=pk_… --dart-define=NC_USER=42
```

## License

MIT © Hemin Chawroka Yekshava
