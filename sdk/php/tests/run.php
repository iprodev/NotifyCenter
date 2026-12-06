<?php
// Integration tests for the PHP client against a running NotifyCenter.
//
//   NC_E2E_SERVER=http://127.0.0.1:8080 NC_E2E_SECRET=sk_… NC_E2E_KEY=pk_… php tests/run.php
//
// Runs every test with the curl transport and again with PHP streams.

declare(strict_types=1);

require __DIR__ . '/../NotifyCenter.php';

use NotifyCenter\ApiException;
use NotifyCenter\Client;

$server = getenv('NC_E2E_SERVER') ?: '';
$secret = getenv('NC_E2E_SECRET') ?: '';
$publicKey = getenv('NC_E2E_KEY') ?: '';
if ($server === '' || $secret === '' || $publicKey === '') {
    fwrite(STDERR, "Set NC_E2E_SERVER, NC_E2E_SECRET and NC_E2E_KEY.\n");
    exit(2);
}

$failures = 0;
$passed = 0;

function check(bool $ok, string $what): void
{
    global $failures, $passed;
    if ($ok) {
        $passed++;
        return;
    }
    $failures++;
    $trace = debug_backtrace()[0];
    fwrite(STDERR, "  FAIL: $what (line {$trace['line']})\n");
}

function inbox(string $server, string $key, string $user, string $query = ''): array
{
    $url = "$server/v1/inbox?key=" . rawurlencode($key) . '&user=' . rawurlencode($user) . $query;
    $raw = file_get_contents($url);
    return json_decode((string) $raw, true);
}

$transports = function_exists('curl_init') ? ['curl', 'stream'] : ['stream'];
foreach ($transports as $transport) {
    echo "transport: $transport\n";
    $nc = new Client($server, $secret, ['transport' => $transport, 'timeout' => 5]);
    $user = 'php-' . $transport . '-' . bin2hex(random_bytes(4));

    // send() targets users and handles unicode, markdown and translations.
    $n = $nc->send($user, 'سفارش جدید', 'سفارش **۱۰۴۲** ثبت شد.', [
        'display' => 'toast',
        'format' => 'markdown',
        'data' => [],
        'translations' => ['en' => ['title' => 'New order']],
        'endsAt' => new DateTimeImmutable('+1 day'),
    ]);
    check(str_starts_with($n['id'] ?? '', '0'), 'send returns the stored notification');
    check($n['target']['users'] === [$user], 'send targets the user');
    check($n['data'] === [], 'empty data is sent as an object');
    check($n['endsAt'] !== null, 'DateTime endsAt is accepted');

    $box = inbox($server, $publicKey, $user, '&locale=fa');
    $titles = array_column($box['items'], 'title');
    check(in_array('سفارش جدید', $titles, true), 'the user receives it');
    check(str_contains($box['items'][0]['html'] ?? '', '<strong>۱۰۴۲</strong>'), 'markdown is rendered');
    $box = inbox($server, $publicKey, $user, '&locale=en');
    check(in_array('New order', array_column($box['items'], 'title'), true), 'translations are used');
    $other = inbox($server, $publicKey, $user . '-other');
    check(!in_array('سفارش جدید', array_column($other['items'], 'title'), true), 'other users do not receive it');

    // Idempotency.
    $key = 'order-' . bin2hex(random_bytes(6));
    $a = $nc->broadcast('Once', '', [], $key);
    $b = $nc->broadcast('Twice', '', [], $key);
    check($a['id'] === $b['id'] && $b['title'] === 'Once', 'idempotency key returns the first notification');

    // get, update, archive, unarchive, list, all, delete.
    check($nc->get($n['id'])['title'] === 'سفارش جدید', 'get');
    $u = $nc->update($n['id'], ['title' => 'Updated', 'endsAt' => null]);
    check($u['title'] === 'Updated' && $u['endsAt'] === null && $u['body'] === 'سفارش **۱۰۴۲** ثبت شد.', 'update changes only given fields');
    check($nc->archive($n['id'])['status'] === 'archived', 'archive');
    check($nc->unarchive($n['id'])['status'] === 'active', 'unarchive');
    $page = $nc->list(['q' => 'Updated', 'limit' => 5]);
    check(count($page['items']) >= 1, 'list with search');
    $count = 0;
    foreach ($nc->all(['status' => 'active']) as $item) {
        $count++;
    }
    check($count >= 2, 'all iterates pages');
    $preview = $nc->preview(['title' => 'Hi', 'body' => '*x*', 'format' => 'markdown', 'translations' => ['fa' => ['title' => 'سلام']]], 'fa');
    check($preview['title'] === 'سلام' && $preview['html'] === '<p><em>x</em></p>' && $preview['dir'] === 'rtl', 'preview');
    $nc->delete($a['id']);
    try {
        $nc->get($a['id']);
        check(false, 'get after delete throws');
    } catch (ApiException $e) {
        check($e->status === 404 && $e->errorCode === 'not_found', 'get after delete is 404');
    }

    // Validation errors carry the fields.
    try {
        $nc->publish(['title' => '', 'display' => 'popup']);
        check(false, 'invalid input throws');
    } catch (ApiException $e) {
        $fields = $e->fieldErrors();
        check($e->status === 422 && isset($fields['title'], $fields['display']), 'validation errors list the fields');
    }

    // Wrong key and unreachable server.
    try {
        (new Client($server, 'sk_wrong', ['transport' => $transport]))->list();
        check(false, 'wrong key throws');
    } catch (ApiException $e) {
        check($e->status === 401 && $e->errorCode === 'unauthorized', 'wrong key is 401');
    }
    try {
        (new Client('http://127.0.0.1:1', $secret, ['transport' => $transport, 'timeout' => 2, 'retries' => 1]))->list();
        check(false, 'unreachable server throws');
    } catch (ApiException $e) {
        check($e->status === 0 && $e->errorCode === 'network', 'unreachable server is a network error');
    }
}

// Links, push and signed users.
$nc = new Client($server, $secret, ['timeout' => 5]);
$n = $nc->publish(['title' => 'With a link', 'url' => 'https://example.com/orders/7', 'push' => true]);
check($n['url'] === 'https://example.com/orders/7' && $n['push'] === true, 'publish keeps url and push');
check(Client::userHash('us_secret', 42) === hash_hmac('sha256', '42', 'us_secret'), 'userHash is HMAC-SHA256 in hex');
check(strlen(Client::userHash('s', 'u')) === 64, 'userHash is 64 hex characters');
try {
    $nc->broadcastApps('*', ['title' => 'x']);
    check(false, 'broadcastApps needs the admin token');
} catch (ApiException $e) {
    check($e->status === 403 || $e->status === 401, 'broadcastApps with an app key is refused');
}
// One user: their devices and the delivery report.
$who = 'php-user-' . bin2hex(random_bytes(3));
$sent = $nc->sendToUser($who, 'Only for you', 'Hello', ['url' => 'https://example.com/me']);
check($sent['push'] === true && $sent['target']['users'] === [$who], 'sendToUser targets the user and pushes');
$quiet = $nc->sendToUser($who, 'Inbox only', '', ['push' => false]);
check($quiet['push'] === false, 'sendToUser without push');
check($nc->devices($who) === [], 'a new user has no devices');
check($nc->deleteDevices($who) === 0, 'deleteDevices with nothing to delete');
$report = $nc->deliveries($sent['id']);
check(isset($report['summary']['total'], $report['byKind']) && is_array($report['items']), 'deliveries report');
check($nc->deliveries($sent['id'], ['status' => 'failed', 'limit' => 5])['items'] === [], 'deliveries filter');

// Statistics: off on the test app, so events are taken and ignored.
$tracked = $nc->track($who, 'purchase', ['plan' => 'pro'], 29.5);
check(($tracked['accepted'] ?? null) === 0, 'track while statistics are off');
$conv = $nc->conversions($sent['id']);
check(($conv['conversions'] ?? null) === 0 && ($conv['enabled'] ?? null) === false, 'conversions of a notification');

$admin = getenv('NC_E2E_ADMIN') ?: '';
if ($admin !== '') {
    $root = new Client($server, $admin, ['timeout' => 5]);
    $created = $root->broadcastApps('*', ['title' => 'Maintenance tonight', 'display' => 'banner'], 'maint-' . bin2hex(random_bytes(4)));
    check(count($created) >= 1 && $created[0]['title'] === 'Maintenance tonight', 'broadcastApps to every app');
    $apps = array_column($created, 'app');
    $one = $root->broadcastApps([$apps[0]], ['title' => 'Only one']);
    check(count($one) === 1 && $one[0]['app'] === $apps[0], 'broadcastApps to listed apps');
    $viaAdmin = $root->sendToUser('u1', 'From the admin', '', ['app' => $apps[0]]);
    check($viaAdmin['app'] === $apps[0], 'sendToUser with the admin token and an app');
    check($root->devices('u1', $apps[0]) === [], 'devices with the admin token');
}

echo "passed: $passed, failed: $failures\n";
exit($failures === 0 ? 0 : 1);
