## Unreleased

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
