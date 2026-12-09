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
    check(is_array($root->call('GET', '/v1/apps', null, ['nothing' => null])['items'] ?? null), 'call() reaches the rest of the API');

    // Users, A/B tests, segments, automations, funnels and exports, with
    // statistics turned on for the app meanwhile.
    $appId = $sent['app'];
    $root->call('PATCH', '/v1/apps/' . $appId, ['analytics' => ['enabled' => true]]);
    try {
        $u = 'php-more-' . bin2hex(random_bytes(4));
        check($nc->setProperties($u, ['name' => 'سارا', 'seats' => 3, 'trial' => true, 'old' => 'x']) === ['name' => 'سارا', 'old' => 'x', 'seats' => 3, 'trial' => true], 'setProperties keeps numbers and booleans');
        check($nc->setProperties($u, ['old' => null, 'trial' => null]) === ['name' => 'سارا', 'seats' => 3], 'null removes a property');
        check($nc->setProperties($u, []) === $nc->properties($u), 'no properties changes nothing');
        check(($root->properties($u, $appId)['name'] ?? '') === 'سارا', 'properties with the admin token');

        $mail = $nc->setEmail($u, 'Sara@Example.com', ['locale' => 'fa']);
        check(($mail['subscribed'] ?? false) === true && $mail['email'] !== 'sara@example.com' && str_ends_with($mail['email'], '@example.com'), 'setEmail hides the address');
        check($nc->email($u)['email'] === $mail['email'], 'email');
        check($nc->deleteEmail($u) === 1 && $nc->email($u)['email'] === '', 'deleteEmail');

        $ab = $nc->publish(['title' => 'A title', 'urgent' => true, 'variants' => [['title' => 'B title']]]);
        $rep = $nc->variants($ab['id']);
        check(array_column($rep['items'], 'name') === ['A', 'B'] && $rep['leader'] === null, 'variants of an A/B test');
        $picked = $nc->pickVariant($ab['id'], 1);
        check($picked['title'] === 'B title' && ($picked['variants'] ?? []) === [], 'pickVariant ends the test');
        $nc->delete($ab['id']);

        check(($nc->track($u, 'purchase', [], 29.0)['accepted'] ?? 0) === 1, 'track while statistics are on');
        $rules = ['match' => 'all', 'conditions' => [['type' => 'did', 'event' => 'purchase', 'days' => 30]]];
        $seg = $nc->createSegment(['name' => "Buyers $u", 'rules' => $rules]);
        check(($nc->updateSegment($seg['id'], ['name' => "Customers $u"])['name'] ?? '') === "Customers $u", 'updateSegment');
        $got = $nc->segment($seg['id'], 5);
        check($got['segment']['id'] === $seg['id'] && is_array($got['users']), 'segment with its users');
        check(in_array($seg['id'], array_column($nc->segments(), 'id'), true) && isset($nc->segments()[0]['users']), 'segments with counts');
        $nc->deleteSegment($seg['id']);
        check(!in_array($seg['id'], array_column($nc->segments(), 'id'), true), 'deleteSegment');

        $auto = $nc->createAutomation(['name' => "Welcome $u", 'trigger' => ['type' => 'event', 'event' => 'signup', 'props' => ['plan' => 'pro']], 'delayMinutes' => 5,
            'unless' => 'purchase', 'unlessMatch' => 'prefix', 'unlessProps' => ['plan' => 'pro'],
            'notification' => ['title' => 'Welcome {{name|}}'], 'steps' => [['delayMinutes' => 1440, 'notification' => ['title' => 'A tip']]]]);
        check(count($auto['steps']) === 1 && $auto['enabled'] === true, 'createAutomation with a follow-up');
        check($auto['trigger']['props'] === ['plan' => 'pro'] && $auto['unlessMatch'] === 'prefix' && $auto['unlessProps'] === ['plan' => 'pro'], 'automations with event properties');
        check($nc->updateAutomation($auto['id'], ['enabled' => false])['enabled'] === false, 'updateAutomation');
        check($nc->automation($auto['id'])['name'] === "Welcome $u" && in_array($auto['id'], array_column($nc->automations(), 'id'), true), 'automation and automations');
        $nc->deleteAutomation($auto['id']);

        $steps = [['type' => 'page', 'path' => '/pricing'], ['type' => 'event', 'event' => 'purchase']];
        $funnel = $nc->createFunnel(['name' => "Buying $u", 'steps' => $steps]);
        check(count($nc->funnel($funnel['id'], 7)['result']['visitors']) === 2, 'funnel with its numbers');
        check($nc->updateFunnel($funnel['id'], ['name' => "Checkout $u", 'steps' => $steps])['name'] === "Checkout $u", 'updateFunnel');
        check(in_array($funnel['id'], array_column($nc->funnels(), 'id'), true), 'funnels');
        $nc->deleteFunnel($funnel['id']);

        $nc->track($u, 'practice', ['lang' => 'fa', 'level' => 2]);
        $nc->track($u, 'practice', ['lang' => 'ar', 'level' => 1]);
        $nc->track($u, 'practice: b_colours');
        usleep(1500000); // statistics are written every second
        $b = $nc->eventBreakdown('practice', ['by' => 'lang', 'where' => ['level' => 2.0], 'days' => 7]);
        check(array_map(static fn ($r) => [$r['value'], $r['hits']], $b['rows']) === [['fa', 1]] && count($b['days']) === 7, 'eventBreakdown by a property');
        check($nc->eventBreakdown('practice', ['match' => 'prefix'])['total']['hits'] === 3, 'eventBreakdown with a prefix');
        $keys = array_column($nc->eventProps('practice'), 'key');
        sort($keys);
        check($keys === ['lang', 'level'], 'eventProps');
        check(str_starts_with(ltrim($nc->exportCsv('event', ['event' => 'practice', 'by' => 'lang', 'where' => ['level' => 1]]), "\u{FEFF}"), 'lang,count,visitors,value'), 'exportCsv of an event by a property');
        $did = ['conditions' => [['type' => 'did', 'event' => 'practice', 'props' => ['lang' => 'fa'], 'days' => 7]]];
        check(($nc->call('POST', '/v1/segments/preview', ['rules' => $did])['users'] ?? 0) === 1, 'segments by event properties');

        check(($nc->analytics(['days' => 7])['app'] ?? '') === $appId, 'analytics');
        check(is_array($nc->retention(4)), 'retention');
        check(str_contains(strtolower($nc->exportCsv('days', ['days' => 7])), 'day,'), 'exportCsv returns the file');
        try {
            $nc->exportCsv('nope');
            check(false, 'exportCsv with an unknown list should fail');
        } catch (ApiException $e) {
            check($e->status >= 400 && $e->status < 500, 'exportCsv reports an error answer');
        }
        check($nc->deleteAnalytics($u) >= 1 && $nc->properties($u) === [], 'deleteAnalytics takes events and properties');
    } finally {
        $root->call('PATCH', '/v1/apps/' . $appId, ['analytics' => ['enabled' => false]]);
    }
}

echo "passed: $passed, failed: $failures\n";
exit($failures === 0 ? 0 : 1);
