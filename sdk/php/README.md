# NotifyCenter for PHP

A single-file PHP client for [NotifyCenter](https://github.com/iprodev/NotifyCenter). Use it from your backends to publish and manage in-app notifications. It needs PHP 8.1 or newer and has no dependencies. It uses curl when available and plain PHP streams otherwise.

## Install

Copy [`NotifyCenter.php`](NotifyCenter.php) into your project:

```php
require __DIR__ . '/NotifyCenter.php';
```

Or with Composer, from this repository:

```json
{
    "repositories": [{ "type": "vcs", "url": "https://github.com/iprodev/NotifyCenter" }],
    "require": { "iprodev/notifycenter-php": "dev-main" }
}
```

## Use

```php
use NotifyCenter\Client;
use NotifyCenter\ApiException;

$nc = new Client('https://notify.example.com', getenv('NOTIFYCENTER_SECRET'));

// To one or more of your users
$nc->send($userId, 'سفارش جدید', "سفارش شماره $orderId ثبت شد.", [
    'display' => 'toast',
    'level'   => 'success',
    'ttl'     => 86400,
], idempotencyKey: "order-$orderId");

// To everyone using the app
$nc->broadcast('Maintenance tonight', 'Back at **23:00**.', [
    'display'      => 'banner',
    'level'        => 'warning',
    'format'       => 'markdown',
    'translations' => ['fa' => ['title' => 'تعمیرات امشب', 'body' => 'ساعت **۲۳** برمی‌گردیم.']],
    'startsAt'     => new DateTimeImmutable('today 21:00'),
    'endsAt'       => new DateTimeImmutable('today 23:30'),
]);

// Any field of the API
$n = $nc->publish([
    'display' => 'modal',
    'title'   => 'Update required',
    'dismissible' => false,
    'actions' => [['label' => 'Update', 'url' => 'https://play.google.com/store/apps/details?id=…']],
    'target'  => ['platforms' => ['android'], 'maxVersion' => '1.9.9'],
]);
```

`publish()`, `send()` and `broadcast()` return the stored notification as an array.

| Method | |
|---|---|
| `publish(array $notification, ?string $idempotencyKey = null)` | Create a notification; the same key never creates a second one |
| `send($users, $title, $body = '', $extra = [], $idempotencyKey = null)` | Shortcut that targets user IDs |
| `broadcast($title, $body = '', $extra = [], $idempotencyKey = null)` | Shortcut for everyone |
| `get($id)`, `update($id, $changes)`, `delete($id)` | Read, partly change or delete one |
| `archive($id)`, `unarchive($id)` | Stop or resume delivering |
| `list(['status' => 'active', 'q' => '…', 'limit' => 30, 'cursor' => …])` | One page, newest first |
| `all(['status' => 'scheduled'])` | Generator over every page |
| `preview($notification, 'fa')` | See how a client would receive it |

`DateTimeInterface` values for `startsAt` and `endsAt` are converted for you. Empty `data` and `translations` arrays are sent as JSON objects.

## Links and push

`url` opens when the notification is clicked. With `push`, it is also sent as a push notification to the browsers, phones and Telegram chats that subscribed to the app:

```php
$nc->send($userId, 'Your order shipped', 'It arrives on Friday.', [
    'url'  => "https://shop.example/orders/$orderId",
    'push' => true,
]);
```

## One user

`sendToUser()` reaches one user's inbox and, unless `'push' => false`, every browser, phone and Telegram chat they registered. `devices()` lists them, and `deleteDevices()` removes them, for example when the account is deleted:

```php
$nc->sendToUser($userId, 'Your order shipped', 'It arrives on Friday.', ['url' => $orderUrl]);
$nc->devices($userId);        // [['kind' => 'webpush', 'platform' => 'web', …], …]
$nc->deleteDevices($userId);  // number removed
```

## Delivery report

```php
$report = $nc->deliveries($notificationId);
// $report['summary'] = ['total' => 3, 'delivered' => 2, 'failed' => 1, 'pending' => 0, 'opened' => 1]
// $report['byKind']['fcm'], …; $report['items'] lists each device with its status and error
$failed = $nc->deliveries($notificationId, ['status' => 'failed']);
```

## Several apps

With the admin token instead of an app's secret key, one call publishes to several apps, or to all of them with `'*'`:

```php
$admin = new NotifyCenter\Client('https://notify.example.com', getenv('NOTIFYCENTER_ADMIN_TOKEN'));
$admin->broadcastApps('*', ['display' => 'banner', 'title' => 'Maintenance tonight at 23:00']);
$admin->broadcastApps(['shop', 'blog'], ['title' => 'New terms of service']);
```

## Signed users

When the app requires signed users, give the browser or app a hash next to the user ID, so nobody can read another user's inbox with the public key:

```php
$hash = NotifyCenter\Client::userHash(getenv('NOTIFYCENTER_SIGNING_SECRET'), $user->id);
```

```html
<script>
  NotifyCenter.init({ key: 'pk_…', user: '<?= $user->id ?>', userHash: '<?= $hash ?>' });
</script>
```

## Errors

Every failure throws `NotifyCenter\ApiException`:

```php
try {
    $nc->publish(['title' => '']);
} catch (ApiException $e) {
    $e->status;        // 422; 0 for network errors
    $e->errorCode;     // "invalid_input", "unauthorized", "network", …
    $e->fieldErrors(); // ['title' => 'is required']
}
```

Safe requests (reads, updates, deletes and publishes with an idempotency key) are retried twice on network errors, 429 and 502–504. Options: `new Client($url, $key, ['timeout' => 10, 'retries' => 2])`.

## Tests

`tests/run.php` runs against a live server:

```bash
NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_SECRET=sk_… NC_E2E_KEY=pk_… php tests/run.php
```

## License

MIT © Hemin Chawroka Yekshava
