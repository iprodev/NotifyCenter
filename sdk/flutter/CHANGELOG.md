## 1.10.0

- Widget labels in French, Spanish, Russian, Ukrainian and Chinese (simplified).

## 1.7.0

- `identify({...})` tells the server about the user (name, plan and so on), for `{{placeholders}}` in notifications and for segments.

## 1.5.0

- Site statistics: `trackScreen(name)` and `trackEvent(name, props:, value:)`.
  They are sent only when the app has statistics on (`statsEnabled`), and
  never with `analytics: false`. `trackAnonymous: true` counts a signed-out
  user by their anonymous ID; set it only with their consent. Events count
  as conversions of the notification the user tapped last.

## 1.4.0

- Display settings: `NotifyItem.appearance` (`NotifyAppearance` with
  `position`, `size`, `duration` and `delay`). `NotifyCenterPopups` uses
  them: toasts at the top or bottom, aligned to the start, center or end
  and sized; banners at the top or bottom; modals as a top or bottom sheet
  or in the middle, in three widths; popups that wait before appearing;
  banners and modals that close by themselves and then show only once.

## 1.2.0

- `trackPushOpen()` counts opened pushes in the delivery report.

## 1.1.0

- Signed users: pass `userHash` to `NotifyCenterClient` and `setUser`.
- Links: `NotifyItem.url`. Tapping a notification with a link opens it;
  `onOpen` on the scope can handle it instead.
- Push notifications: `registerPushToken` and `unregisterPushToken` for
  Firebase Cloud Messaging tokens, `pushConfig`, and `telegramLink` to
  connect a Telegram account.

## 1.0.0

- First stable release, matching NotifyCenter 1.0.0.
- Fixed: the live stream parser now accepts byte streams typed as
  `Stream<Uint8List>`.

## 0.1.0

- First release: `NotifyCenterClient` with ETag polling, a live Server-Sent
  Events stream and batched events; `NotifyCenterScope`,
  `NotifyCenterPopups`, `NotificationBell` and `NotificationInbox` widgets;
  UI labels in eight languages with right-to-left support.
