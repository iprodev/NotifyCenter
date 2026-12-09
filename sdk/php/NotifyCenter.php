<?php
/**
 * NotifyCenter PHP client: publish and manage in-app notifications.
 *
 *     require 'NotifyCenter.php';
 *     $nc = new NotifyCenter\Client('https://notify.example.com', getenv('NOTIFYCENTER_SECRET'));
 *     $nc->send($userId, 'New order', "Order #$orderId was placed", ['display' => 'toast']);
 *
 * https://github.com/iprodev/NotifyCenter · MIT License
 */

declare(strict_types=1);

namespace NotifyCenter;

/**
 * An error answered by the server (status 4xx/5xx) or a network failure
 * (status 0).
 */
final class ApiException extends \RuntimeException
{
    /**
     * @param array<int, array{field: string, message: string}> $fields invalid fields, for status 422
     */
    public function __construct(
        string $message,
        public readonly int $status = 0,
        public readonly string $errorCode = 'error',
        public readonly array $fields = [],
        ?\Throwable $previous = null,
    ) {
        parent::__construct($message, $status, $previous);
    }

    /** The messages of invalid fields, keyed by field name. */
    public function fieldErrors(): array
    {
        $out = [];
        foreach ($this->fields as $f) {
            $out[$f['field']] = $f['message'];
        }
        return $out;
    }
}

/**
 * Talks to the management API of one app with its secret key (sk_…), or of
 * every app with the admin token.
 */
final class Client
{
    public const VERSION = '1.10.0';

    private string $server;
    private float $timeout;
    private int $retries;
    private string $userAgent;
    private bool $useCurl;
    /** @var \CurlHandle|null */
    private $curl = null;

    /**
     * @param string $server    the NotifyCenter URL, e.g. https://notify.example.com
     * @param string $secretKey the app's secret key (sk_…) or the admin token
     * @param array{timeout?: float, retries?: int, userAgent?: string, transport?: string} $options
     *        timeout in seconds (default 10); retries for network errors,
     *        429 and 502–504 on safe requests (default 2); transport "curl"
     *        or "stream" (default: curl when the extension is loaded)
     */
    public function __construct(string $server, private string $secretKey, array $options = [])
    {
        if ($secretKey === '') {
            throw new \InvalidArgumentException('NotifyCenter: the secret key is empty');
        }
        $this->server = rtrim($server, '/');
        $this->timeout = (float) ($options['timeout'] ?? 10);
        $this->retries = max(0, (int) ($options['retries'] ?? 2));
        $this->userAgent = (string) ($options['userAgent'] ?? 'notifycenter-php/' . self::VERSION);
        $this->useCurl = ($options['transport'] ?? 'curl') === 'curl' && function_exists('curl_init');
    }

    /**
     * Creates a notification. See the API reference for every field.
     *
     * With an idempotency key, retrying the same call returns the notification
     * created the first time instead of a second one.
     *
     * @param array<string, mixed> $notification
     * @return array<string, mixed> the stored notification
     */
    public function publish(array $notification, ?string $idempotencyKey = null): array
    {
        $headers = $idempotencyKey !== null && $idempotencyKey !== '' ? ['Idempotency-Key: ' . $idempotencyKey] : [];
        return $this->request('POST', '/v1/notifications', $notification, $headers, $idempotencyKey !== null);
    }

    /**
     * Sends a notification to one or more of your users.
     *
     * @param string|int|array<int, string|int> $users
     * @param array<string, mixed> $extra other fields, e.g. ['display' => 'toast', 'ttl' => 86400]
     */
    public function send(string|int|array $users, string $title, string $body = '', array $extra = [], ?string $idempotencyKey = null): array
    {
        $list = array_values(array_map('strval', is_array($users) ? $users : [$users]));
        $notification = ['title' => $title, 'body' => $body] + $extra;
        $notification['target'] = ($extra['target'] ?? []) + ['users' => $list];
        return $this->publish($notification, $idempotencyKey);
    }

    /**
     * Sends a notification to every user of the app.
     *
     * @param array<string, mixed> $extra
     */
    public function broadcast(string $title, string $body = '', array $extra = [], ?string $idempotencyKey = null): array
    {
        return $this->publish(['title' => $title, 'body' => $body] + $extra, $idempotencyKey);
    }

    /**
     * Sends a notification to one user: their inbox and, unless
     * $extra['push'] is false, every browser, phone and Telegram chat they
     * registered.
     *
     * @param array<string, mixed> $extra other fields, e.g. ['url' => …]
     * @return array<string, mixed> the stored notification
     */
    public function sendToUser(string|int $user, string $title, string $body = '', array $extra = [], ?string $idempotencyKey = null): array
    {
        $headers = $idempotencyKey !== null && $idempotencyKey !== '' ? ['Idempotency-Key: ' . $idempotencyKey] : [];
        $app = isset($extra['app']) ? (string) $extra['app'] : null;
        unset($extra['app']);
        return $this->request('POST', '/v1/users/' . rawurlencode((string) $user) . '/notifications' . self::appQuery($app),
            ['title' => $title, 'body' => $body] + $extra, $headers, $idempotencyKey !== null);
    }

    /**
     * The browsers, app installs, Telegram chats and webhooks of one user.
     * With the admin token, pass the app ID.
     *
     * @return array<int, array<string, mixed>>
     */
    public function devices(string|int $user, ?string $app = null): array
    {
        $res = $this->request('GET', '/v1/users/' . rawurlencode((string) $user) . '/devices' . self::appQuery($app));
        return $res['items'] ?? [];
    }

    /**
     * Removes every device of a user, for example when the account is
     * deleted. Returns how many were removed.
     */
    public function deleteDevices(string|int $user, ?string $app = null): int
    {
        $res = $this->request('DELETE', '/v1/users/' . rawurlencode((string) $user) . '/devices' . self::appQuery($app));
        return (int) ($res['removed'] ?? 0);
    }

    /**
     * The delivery report of a notification: 'summary' and 'byKind' with
     * total, delivered, failed, pending and opened counts, and 'items', one
     * per device. Filters: status (pending, delivered, failed, opened),
     * kind, user, limit, cursor.
     *
     * @param array<string, string|int> $filters
     * @return array<string, mixed>
     */
    public function deliveries(string $id, array $filters = []): array
    {
        $query = $filters === [] ? '' : '?' . http_build_query($filters);
        return $this->request('GET', '/v1/notifications/' . rawurlencode($id) . '/deliveries' . $query);
    }

    /**
     * Records an event of a user from your server, such as a confirmed
     * purchase, for the app's statistics. It also counts as a conversion of
     * the notification the user clicked last. Returns 'accepted' (0 when
     * statistics are off) and 'notification', the one it was credited to.
     * $app is needed only with the admin token.
     *
     * @param array<string, mixed> $props
     * @return array<string, mixed>
     */
    public function track(string|int $user, string $name, array $props = [], ?float $value = null, ?string $app = null): array
    {
        $event = ['name' => $name];
        if ($props !== []) {
            $event['props'] = $props;
        }
        if ($value !== null) {
            $event['value'] = $value;
        }
        $body = ['user' => (string) $user, 'events' => [$event]];
        if ($app !== null && $app !== '') {
            $body['app'] = $app;
        }
        return $this->request('POST', '/v1/track', $body) ?? [];
    }

    /**
     * What a notification brought in: 'conversions', 'amount', 'rate' (of
     * clicks) and 'events' by name.
     *
     * @return array<string, mixed>
     */
    public function conversions(string $id): array
    {
        return $this->request('GET', '/v1/notifications/' . rawurlencode($id) . '/conversions') ?? [];
    }

    /**
     * What is known about a user, as it was given, such as
     * ['name' => 'Sara', 'seats' => 3, 'trial' => true].
     * With the admin token, pass the app ID.
     *
     * @return array<string, string|int|float|bool>
     */
    public function properties(string|int $user, ?string $app = null): array
    {
        $res = $this->request('GET', self::userPath($user, 'properties', $app));
        return $res['props'] ?? [];
    }

    /**
     * Sets properties of a user, for {{placeholders}} in notifications and
     * for segments. Values are text, numbers or booleans; null removes one.
     * The others stay. Returns them all.
     *
     * @param array<string, string|int|float|bool|null> $props
     * @return array<string, string|int|float|bool>
     */
    public function setProperties(string|int $user, array $props, ?string $app = null): array
    {
        if ($props === []) {
            return $this->properties($user, $app);
        }
        $res = $this->request('PUT', self::userPath($user, 'properties', $app), $props);
        return $res['props'] ?? [];
    }

    /**
     * The address a user's notifications are emailed to: 'email' (with most
     * of it hidden, '' when there is none) and 'subscribed'.
     *
     * @return array<string, mixed>
     */
    public function email(string|int $user, ?string $app = null): array
    {
        return $this->request('GET', self::userPath($user, 'email', $app)) ?? [];
    }

    /**
     * Sets the address pushed notifications are also emailed to. A user has
     * one; a new one replaces it. Options: locale, tags, resubscribe.
     *
     * @param array{locale?: string, tags?: string[], resubscribe?: bool} $options
     * @return array<string, mixed>
     */
    public function setEmail(string|int $user, string $email, array $options = [], ?string $app = null): array
    {
        return $this->request('PUT', self::userPath($user, 'email', $app), ['email' => $email] + $options) ?? [];
    }

    /** Removes the user's address. Returns how many were removed. */
    public function deleteEmail(string|int $user, ?string $app = null): int
    {
        $res = $this->request('DELETE', self::userPath($user, 'email', $app));
        return (int) ($res['removed'] ?? 0);
    }

    /**
     * Removes the user's page views, events and properties, for example
     * when the account is deleted. Returns how many page views and events.
     */
    public function deleteAnalytics(string|int $user, ?string $app = null): int
    {
        $res = $this->request('DELETE', self::userPath($user, 'analytics', $app));
        return (int) ($res['removed'] ?? 0);
    }

    /**
     * How each version of an A/B test did: 'items' (one per version, with
     * stats, clickRate, conversions and conversionRate), 'leader' (the
     * version that does best, or null while it is too early) and 'minSeen'.
     *
     * @return array<string, mixed>
     */
    public function variants(string $id): array
    {
        return $this->request('GET', '/v1/notifications/' . rawurlencode($id) . '/variants') ?? [];
    }

    /**
     * Ends an A/B test: that version (0 keeps A) becomes the notification
     * for everyone.
     *
     * @return array<string, mixed>
     */
    public function pickVariant(string $id, int $variant): array
    {
        return $this->request('POST', '/v1/notifications/' . rawurlencode($id) . '/variants/' . $variant . '/pick', null, [], true) ?? [];
    }

    // ---- Segments, automations and funnels ------------------------------

    /**
     * The app's segments, each with 'users', how many it has now.
     *
     * @return array<int, array<string, mixed>>
     */
    public function segments(?string $app = null): array
    {
        return $this->request('GET', '/v1/segments' . self::query(['app' => $app, 'count' => 1]))['items'] ?? [];
    }

    /**
     * Saves a group of users described by what they did:
     * ['name' => 'Buyers', 'rules' => ['match' => 'all', 'conditions' => [['type' => 'did', 'event' => 'purchase', 'days' => 30]]]].
     * To send to it, put its ID in a notification's target.segment.
     *
     * @param array<string, mixed> $segment
     * @return array<string, mixed>
     */
    public function createSegment(array $segment): array
    {
        return $this->request('POST', '/v1/segments', $segment) ?? [];
    }

    /**
     * A segment ('segment', with its number of users) and up to $users of
     * their IDs ('users').
     *
     * @return array<string, mixed>
     */
    public function segment(string $id, int $users = 0): array
    {
        return $this->request('GET', '/v1/segments/' . rawurlencode($id) . self::query(['users' => $users ?: null])) ?? [];
    }

    /**
     * @param array<string, mixed> $changes name, rules or both
     * @return array<string, mixed>
     */
    public function updateSegment(string $id, array $changes): array
    {
        return $this->request('PATCH', '/v1/segments/' . rawurlencode($id), $changes) ?? [];
    }

    public function deleteSegment(string $id): void
    {
        $this->request('DELETE', '/v1/segments/' . rawurlencode($id));
    }

    /** @return array<int, array<string, mixed>> */
    public function automations(?string $app = null): array
    {
        return $this->request('GET', '/v1/automations' . self::query(['app' => $app]))['items'] ?? [];
    }

    /**
     * Sends a notification to one user after something they did:
     * ['name' => 'Welcome', 'trigger' => ['type' => 'event', 'event' => 'signup'],
     *  'delayMinutes' => 5, 'notification' => ['title' => 'Welcome {{name|}}']].
     *
     * @param array<string, mixed> $automation
     * @return array<string, mixed>
     */
    public function createAutomation(array $automation): array
    {
        return $this->request('POST', '/v1/automations', $automation) ?? [];
    }

    /** @return array<string, mixed> */
    public function automation(string $id): array
    {
        return $this->request('GET', '/v1/automations/' . rawurlencode($id)) ?? [];
    }

    /**
     * @param array<string, mixed> $changes such as ['enabled' => false]
     * @return array<string, mixed>
     */
    public function updateAutomation(string $id, array $changes): array
    {
        return $this->request('PATCH', '/v1/automations/' . rawurlencode($id), $changes) ?? [];
    }

    public function deleteAutomation(string $id): void
    {
        $this->request('DELETE', '/v1/automations/' . rawurlencode($id));
    }

    /** @return array<int, array<string, mixed>> */
    public function funnels(?string $app = null): array
    {
        return $this->request('GET', '/v1/funnels' . self::query(['app' => $app]))['items'] ?? [];
    }

    /**
     * Saves the steps visitors take in order, two to six:
     * ['name' => 'Buying', 'steps' => [['type' => 'page', 'path' => '/pricing'], ['type' => 'event', 'event' => 'purchase']]].
     *
     * @param array<string, mixed> $funnel
     * @return array<string, mixed>
     */
    public function createFunnel(array $funnel): array
    {
        return $this->request('POST', '/v1/funnels', $funnel) ?? [];
    }

    /**
     * A funnel with its numbers for the last $days days: result.visitors[i]
     * took steps 1 to i+1 in order.
     *
     * @return array<string, mixed>
     */
    public function funnel(string $id, int $days = 30): array
    {
        return $this->request('GET', '/v1/funnels/' . rawurlencode($id) . self::query(['days' => $days])) ?? [];
    }

    /**
     * @param array<string, mixed> $changes name and steps
     * @return array<string, mixed>
     */
    public function updateFunnel(string $id, array $changes): array
    {
        return $this->request('PATCH', '/v1/funnels/' . rawurlencode($id), $changes) ?? [];
    }

    public function deleteFunnel(string $id): void
    {
        $this->request('DELETE', '/v1/funnels/' . rawurlencode($id));
    }

    // ---- Statistics ------------------------------------------------------

    /**
     * The statistics report. Query: days, or from and to (YYYY-MM-DD),
     * limit, and app with the admin token.
     *
     * @param array<string, string|int> $query
     * @return array<string, mixed>
     */
    public function analytics(array $query = []): array
    {
        return $this->request('GET', '/v1/analytics' . self::query($query)) ?? [];
    }

    /**
     * Weekly cohorts: of the users first seen in a week, how many came back
     * in each week after. Each has 'start', 'users' and 'returned'.
     *
     * @return array<int, array<string, mixed>>
     */
    public function retention(int $weeks = 8, ?string $app = null): array
    {
        return $this->request('GET', '/v1/analytics/retention' . self::query(['app' => $app, 'weeks' => $weeks]))['weeks'] ?? [];
    }

    /**
     * An event in total and per value of one of its properties:
     * eventBreakdown('practice', ['by' => 'lang', 'where' => ['collection' => 'b_colours'], 'days' => 30]).
     * Options: by, where (property => value), match ('prefix' counts every
     * event whose name starts with $event), days, or from and to, limit, and
     * app with the admin token. Has 'total', 'days' and 'rows' with 'value',
     * 'hits', 'visitors', 'amount' and 'daily'.
     *
     * @param array<string, mixed> $options
     * @return array<string, mixed>
     */
    public function eventBreakdown(string $event, array $options = []): array
    {
        $options['where'] = self::where($options['where'] ?? []);
        return $this->request('GET', '/v1/analytics/events/' . rawurlencode($event) . self::query($options)) ?? [];
    }

    /**
     * The properties an event was sent with, the most used first. Each has
     * 'key', 'events', 'values' and 'top'.
     *
     * @return array<int, array<string, mixed>>
     */
    public function eventProps(string $event, ?int $days = null, ?string $app = null): array
    {
        return $this->request('GET', '/v1/analytics/events/' . rawurlencode($event) . '/props' . self::query(['app' => $app, 'days' => $days]))['props'] ?? [];
    }

    /**
     * A CSV file as a string, for Excel or Google Sheets. $what is days,
     * notifications, or a list of the report: page, entry, source, medium,
     * campaign, device, browser, os, country, event, conversion. Query:
     * days, or from and to, and app with the admin token. With what=event,
     * event (and by and where, as in eventBreakdown) gives one event per
     * day or per value of a property.
     *
     * @param array<string, mixed> $query
     */
    public function exportCsv(string $what = 'days', array $query = []): string
    {
        if (isset($query['where'])) {
            $query['where'] = self::where($query['where']);
        }
        [$status, $raw] = $this->exchange('GET', '/v1/export' . self::query(['what' => $what] + $query), null, [], true);
        if ($status >= 400) {
            self::fail($status, $raw);
        }
        return $raw;
    }

    /**
     * Calls the API directly, for anything this client has no method for:
     * $nc->call('GET', '/v1/apps'). Returns the decoded answer, or null
     * when there is none.
     *
     * @param array<string, mixed>|null $body
     * @param array<string, string|int|bool|null> $query
     * @return array<string, mixed>|null
     */
    public function call(string $method, string $path, ?array $body = null, array $query = []): ?array
    {
        return $this->request(strtoupper($method), $path . self::query($query), $body);
    }

    private static function userPath(string|int $user, string $what, ?string $app): string
    {
        return '/v1/users/' . rawurlencode((string) $user) . '/' . $what . self::appQuery($app);
    }

    /** @param array<string, mixed> $query A list repeats the name. */
    private static function query(array $query): string
    {
        $pairs = [];
        foreach ($query as $name => $value) {
            foreach (is_array($value) ? $value : [$value] as $v) {
                if ($v === null || $v === '') {
                    continue;
                }
                $pairs[] = rawurlencode((string) $name) . '=' . rawurlencode(is_bool($v) ? ($v ? 'true' : 'false') : (string) $v);
            }
        }
        return $pairs === [] ? '' : '?' . implode('&', $pairs);
    }

    /**
     * @param array<string, mixed>|array<int, string> $where
     * @return array<int, string>
     */
    private static function where(array $where): array
    {
        $out = [];
        foreach ($where as $key => $value) {
            if (is_int($key)) {
                $out[] = (string) $value; // already "key:value"
                continue;
            }
            if (is_bool($value)) {
                $value = $value ? 'true' : 'false';
            } elseif (is_float($value) && floor($value) === $value && abs($value) < 1e15) {
                $value = (string) (int) $value;
            }
            $out[] = $key . ':' . $value;
        }
        return $out;
    }

    private static function appQuery(?string $app): string
    {
        return $app !== null && $app !== '' ? '?app=' . rawurlencode($app) : '';
    }

    /**
     * Publishes the same notification to several apps, or to every app with
     * $apps = '*'. Needs the admin token. Returns the created notifications,
     * one per app.
     *
     * @param array<int, string>|string $apps app IDs, or '*' for all apps
     * @param array<string, mixed> $notification
     * @return array<int, array<string, mixed>>
     */
    public function broadcastApps(array|string $apps, array $notification, ?string $idempotencyKey = null): array
    {
        if ($apps === '*') {
            $notification['allApps'] = true;
        } elseif (is_array($apps)) {
            $notification['apps'] = array_values(array_map('strval', $apps));
        } else {
            $notification['apps'] = [$apps];
        }
        unset($notification['app']);
        $headers = $idempotencyKey !== null && $idempotencyKey !== '' ? ['Idempotency-Key: ' . $idempotencyKey] : [];
        $res = $this->request('POST', '/v1/notifications/broadcast', $notification, $headers, $idempotencyKey !== null);
        return $res['notifications'] ?? [];
    }

    /**
     * The userHash of a user for apps that require signed users: give it to
     * the browser or app together with the user ID.
     *
     *     $hash = Client::userHash(getenv('NOTIFYCENTER_SIGNING_SECRET'), $user->id);
     */
    public static function userHash(string $signingSecret, string|int $userId): string
    {
        return hash_hmac('sha256', (string) $userId, $signingSecret);
    }

    /** @return array<string, mixed> */
    public function get(string $id): array
    {
        return $this->request('GET', '/v1/notifications/' . rawurlencode($id));
    }

    /**
     * One page of notifications, newest first.
     *
     * @param array{app?: string, status?: string, q?: string, limit?: int, cursor?: string} $filters
     * @return array{items: array<int, array<string, mixed>>, nextCursor: string}
     */
    public function list(array $filters = []): array
    {
        $query = http_build_query(array_filter($filters, fn ($v) => $v !== null && $v !== ''));
        return $this->request('GET', '/v1/notifications' . ($query !== '' ? '?' . $query : ''));
    }

    /**
     * Every notification that matches, fetched page by page.
     *
     * @param array{app?: string, status?: string, q?: string} $filters
     * @return \Generator<int, array<string, mixed>>
     */
    public function all(array $filters = []): \Generator
    {
        $cursor = '';
        do {
            $page = $this->list($filters + ['limit' => 100, 'cursor' => $cursor]);
            foreach ($page['items'] as $item) {
                yield $item;
            }
            $cursor = (string) ($page['nextCursor'] ?? '');
        } while ($cursor !== '');
    }

    /**
     * Changes some fields. Leaving a field out keeps it; send 'endsAt' => null
     * to remove the end time.
     *
     * @param array<string, mixed> $changes
     */
    public function update(string $id, array $changes): array
    {
        return $this->request('PATCH', '/v1/notifications/' . rawurlencode($id), $changes);
    }

    public function archive(string $id): array
    {
        return $this->request('POST', '/v1/notifications/' . rawurlencode($id) . '/archive', null, [], true);
    }

    public function unarchive(string $id): array
    {
        return $this->request('POST', '/v1/notifications/' . rawurlencode($id) . '/unarchive', null, [], true);
    }

    public function delete(string $id): void
    {
        $this->request('DELETE', '/v1/notifications/' . rawurlencode($id));
    }

    /**
     * Renders an unsaved notification the way a client in $locale receives it.
     *
     * @param array<string, mixed> $notification
     */
    public function preview(array $notification, string $locale = ''): array
    {
        $q = $locale !== '' ? '?locale=' . rawurlencode($locale) : '';
        return $this->request('POST', '/v1/preview' . $q, $notification, [], true);
    }

    // ---------------------------------------------------------------------

    /**
     * Makes the body JSON-safe: DateTime values become RFC 3339 strings and
     * empty PHP arrays that must be JSON objects become {}.
     */
    private static function prepare(array $body): array
    {
        foreach (['startsAt', 'endsAt'] as $k) {
            if (($body[$k] ?? null) instanceof \DateTimeInterface) {
                $body[$k] = $body[$k]->format(\DateTimeInterface::RFC3339);
            }
        }
        foreach (['data', 'translations'] as $k) {
            if (array_key_exists($k, $body) && $body[$k] === []) {
                $body[$k] = new \stdClass();
            }
        }
        if (isset($body['target']) && $body['target'] === []) {
            $body['target'] = new \stdClass();
        }
        return $body;
    }

    /**
     * Sends a request, trying again where that is safe.
     *
     * @return array{0: int, 1: string} status and body
     */
    private function exchange(string $method, string $path, ?array $body, array $headers, bool $retrySafe): array
    {
        $payload = null;
        if ($body !== null) {
            $payload = json_encode(self::prepare($body), JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_THROW_ON_ERROR);
        }
        $canRetry = $retrySafe || in_array($method, ['GET', 'DELETE', 'PATCH', 'PUT'], true);
        $attempt = 0;
        while (true) {
            try {
                [$status, $responseHeaders, $raw] = $this->transport($method, $this->server . $path, $payload, $headers);
            } catch (ApiException $e) {
                if ($canRetry && $attempt < $this->retries) {
                    usleep((int) (250000 * 2 ** $attempt++));
                    continue;
                }
                throw $e;
            }
            if ($canRetry && $attempt < $this->retries && in_array($status, [429, 502, 503, 504], true)) {
                $wait = isset($responseHeaders['retry-after']) ? min(10, (int) $responseHeaders['retry-after']) : 0.25 * 2 ** $attempt;
                usleep((int) ($wait * 1000000));
                $attempt++;
                continue;
            }
            break;
        }
        if ($status >= 300 && $status < 400) {
            // Following it would send the key somewhere else or turn a POST into a GET.
            $to = $responseHeaders['location'] ?? 'another address';
            throw new ApiException("The server redirects to $to; use the address it redirects to.", $status, 'redirect');
        }
        return [$status, $raw];
    }

    /** Throws what an error answer says. */
    private static function fail(int $status, string $raw): never
    {
        $data = json_decode($raw, true);
        $err = is_array($data) ? ($data['error'] ?? []) : [];
        throw new ApiException(
            (string) ($err['message'] ?? "HTTP $status"),
            $status,
            (string) ($err['code'] ?? 'error'),
            is_array($err['fields'] ?? null) ? $err['fields'] : [],
        );
    }

    /** @return array<string, mixed>|null */
    private function request(string $method, string $path, ?array $body = null, array $headers = [], bool $retrySafe = false): ?array
    {
        [$status, $raw] = $this->exchange($method, $path, $body, $headers, $retrySafe);
        if ($status === 204 || $raw === '') {
            if ($status >= 400) {
                throw new ApiException("HTTP $status", $status);
            }
            return null;
        }
        if ($status >= 400) {
            self::fail($status, $raw);
        }
        $data = json_decode($raw, true);
        if (!is_array($data)) {
            throw new ApiException('The server answered with something that is not JSON.', $status, 'bad_response');
        }
        return $data;
    }

    /**
     * @return array{0: int, 1: array<string, string>, 2: string}
     */
    private function transport(string $method, string $url, ?string $payload, array $extraHeaders): array
    {
        $headers = array_merge([
            'Authorization: Bearer ' . $this->secretKey,
            'Accept: application/json',
            'User-Agent: ' . $this->userAgent,
        ], $payload !== null ? ['Content-Type: application/json'] : [], $extraHeaders);

        if ($this->useCurl) {
            $this->curl ??= curl_init();
            $ch = $this->curl;
            curl_reset($ch);
            $responseHeaders = [];
            curl_setopt_array($ch, [
                CURLOPT_URL => $url,
                CURLOPT_CUSTOMREQUEST => $method,
                CURLOPT_HTTPHEADER => $headers,
                CURLOPT_RETURNTRANSFER => true,
                CURLOPT_TIMEOUT_MS => (int) ($this->timeout * 1000),
                CURLOPT_CONNECTTIMEOUT_MS => (int) (min($this->timeout, 5) * 1000),
                CURLOPT_FOLLOWLOCATION => false,
                CURLOPT_HEADERFUNCTION => static function ($ch, string $line) use (&$responseHeaders): int {
                    $parts = explode(':', $line, 2);
                    if (count($parts) === 2) {
                        $responseHeaders[strtolower(trim($parts[0]))] = trim($parts[1]);
                    }
                    return strlen($line);
                },
            ]);
            if ($payload !== null) {
                curl_setopt($ch, CURLOPT_POSTFIELDS, $payload);
            }
            $raw = curl_exec($ch);
            if ($raw === false) {
                throw new ApiException('Cannot reach NotifyCenter: ' . curl_error($ch), 0, 'network');
            }
            return [(int) curl_getinfo($ch, CURLINFO_RESPONSE_CODE), $responseHeaders, (string) $raw];
        }

        $context = stream_context_create(['http' => [
            'method' => $method,
            'header' => implode("\r\n", $headers),
            'content' => $payload ?? '',
            'timeout' => $this->timeout,
            'ignore_errors' => true,
            'follow_location' => 0,
        ]]);
        $raw = @file_get_contents($url, false, $context);
        $lines = function_exists('http_get_last_response_headers') ? (http_get_last_response_headers() ?? []) : ($http_response_header ?? []);
        if ($raw === false || $lines === []) {
            throw new ApiException('Cannot reach NotifyCenter: ' . (error_get_last()['message'] ?? 'unknown error'), 0, 'network');
        }
        $status = 0;
        $responseHeaders = [];
        foreach ($lines as $line) {
            if (preg_match('#^HTTP/\S+\s+(\d{3})#', $line, $m)) {
                $status = (int) $m[1];
                $responseHeaders = [];
            } elseif (str_contains($line, ':')) {
                [$k, $v] = explode(':', $line, 2);
                $responseHeaders[strtolower(trim($k))] = trim($v);
            }
        }
        return [$status, $responseHeaders, $raw];
    }
}
