<?php
/**
 * Plugin Name:       NotifyCenter
 * Plugin URI:        https://github.com/iprodev/NotifyCenter
 * Description:       Shows NotifyCenter notifications on your site: a bell with an inbox, toasts, banners, modals and push notifications. Can announce new posts.
 * Version:           1.2.0
 * Requires at least: 6.0
 * Requires PHP:      8.1
 * Author:            Hemin Chawroka Yekshava
 * Author URI:        https://github.com/iprodev
 * License:           MIT
 * License URI:       https://opensource.org/licenses/MIT
 * Text Domain:       notifycenter
 */

declare(strict_types=1);

if (!defined('ABSPATH')) {
    exit;
}

const NOTIFYCENTER_PLUGIN_VERSION = '1.2.0';
const NOTIFYCENTER_OPTION = 'notifycenter_settings';

/**
 * The plugin settings with their defaults.
 *
 * @return array<string, mixed>
 */
function notifycenter_settings(): array
{
    $defaults = [
        'server'         => '',
        'public_key'     => '',
        'secret_key'     => '',
        'signing_secret' => '',
        'visitors'       => true,
        'bell'           => 'floating',
        'bell_position'  => 'bottom-end',
        'theme'          => 'auto',
        'accent'         => '',
        'push'           => false,
        'telegram'       => false,
        'dashboard'      => false,
        'announce_posts' => false,
        'announce_push'  => true,
    ];
    $saved = get_option(NOTIFYCENTER_OPTION, []);
    return array_merge($defaults, is_array($saved) ? $saved : []);
}

/** The server URL without a trailing slash, or '' when not set. */
function notifycenter_server(): string
{
    return rtrim((string) notifycenter_settings()['server'], '/');
}

/** "fa_IR" → "fa-IR". */
function notifycenter_locale(): string
{
    return str_replace('_', '-', determine_locale());
}

// ---------------------------------------------------------------------------
// Publishing from PHP

/**
 * Publishes a notification with the secret key set in the settings.
 *
 *     notifycenter_publish([
 *         'title'  => 'Your order shipped',
 *         'url'    => wc_get_endpoint_url('orders'),
 *         'push'   => true,
 *         'target' => ['users' => [(string) $user_id]],
 *     ], 'order-' . $order_id . '-shipped');
 *
 * @param array<string, mixed> $notification see the NotifyCenter API reference
 * @return array<string, mixed>|WP_Error the stored notification
 */
function notifycenter_publish(array $notification, ?string $idempotency_key = null)
{
    return notifycenter_request('POST', '/v1/notifications', $notification, $idempotency_key);
}

/**
 * Sends a notification to some WordPress users.
 *
 * @param int|int[] $user_ids
 * @param array<string, mixed> $extra other fields, e.g. ['url' => …, 'push' => true]
 * @return array<string, mixed>|WP_Error
 */
function notifycenter_send($user_ids, string $title, string $body = '', array $extra = [], ?string $idempotency_key = null)
{
    $users = array_map('strval', (array) $user_ids);
    $notification = ['title' => $title, 'body' => $body] + $extra;
    $notification['target'] = ($extra['target'] ?? []) + ['users' => array_values($users)];
    return notifycenter_publish($notification, $idempotency_key);
}

/**
 * Sends a notification to one WordPress user: their inbox and, unless
 * $extra['push'] is false, every browser, phone and Telegram chat they
 * registered.
 *
 * @param array<string, mixed> $extra
 * @return array<string, mixed>|WP_Error
 */
function notifycenter_send_to_user(int $user_id, string $title, string $body = '', array $extra = [], ?string $idempotency_key = null)
{
    $id = (string) apply_filters('notifycenter_user_id', (string) $user_id, get_userdata($user_id) ?: null);
    return notifycenter_request('POST', '/v1/users/' . rawurlencode($id) . '/notifications', ['title' => $title, 'body' => $body] + $extra, $idempotency_key);
}

/**
 * Calls the NotifyCenter API with the secret key.
 *
 * @param array<string, mixed>|null $body
 * @return array<string, mixed>|WP_Error
 */
function notifycenter_request(string $method, string $path, ?array $body = null, ?string $idempotency_key = null)
{
    $s = notifycenter_settings();
    if (notifycenter_server() === '' || $s['secret_key'] === '') {
        return new WP_Error('notifycenter_not_configured', __('Set the NotifyCenter server and secret key first.', 'notifycenter'));
    }
    $headers = [
        'Authorization' => 'Bearer ' . $s['secret_key'],
        'Content-Type'  => 'application/json',
        'User-Agent'    => 'notifycenter-wordpress/' . NOTIFYCENTER_PLUGIN_VERSION,
    ];
    if ($idempotency_key !== null && $idempotency_key !== '') {
        $headers['Idempotency-Key'] = $idempotency_key;
    }
    $args = ['method' => $method, 'headers' => $headers, 'timeout' => 10];
    if ($body !== null) {
        $args['body'] = wp_json_encode($body, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES);
    }
    $res = wp_remote_request(notifycenter_server() . $path, $args);
    if (is_wp_error($res)) {
        return $res;
    }
    $code = (int) wp_remote_retrieve_response_code($res);
    $data = json_decode((string) wp_remote_retrieve_body($res), true);
    if ($code >= 300) {
        $message = is_array($data) && isset($data['error']['message']) ? (string) $data['error']['message'] : 'HTTP ' . $code;
        return new WP_Error('notifycenter_' . ($data['error']['code'] ?? 'error'), $message, ['status' => $code, 'body' => $data]);
    }
    return is_array($data) ? $data : [];
}

// A deleted account takes its devices and chats with it.
add_action('delete_user', static function (int $user_id): void {
    if (notifycenter_settings()['secret_key'] === '') {
        return;
    }
    $id = (string) apply_filters('notifycenter_user_id', (string) $user_id, get_userdata($user_id) ?: null);
    $res = notifycenter_request('DELETE', '/v1/users/' . rawurlencode($id) . '/devices');
    if (is_wp_error($res)) {
        error_log('NotifyCenter: ' . $res->get_error_message());
    }
});

/** The userHash of a user, or '' when no signing secret is set. */
function notifycenter_user_hash(string $user_id): string
{
    $secret = (string) notifycenter_settings()['signing_secret'];
    return $secret === '' ? '' : hash_hmac('sha256', $user_id, $secret);
}

// ---------------------------------------------------------------------------
// The widget on the site

/** @return array<string, mixed>|null the options for NotifyCenter.init, or null to show nothing */
function notifycenter_init_options(bool $admin = false): ?array
{
    $s = notifycenter_settings();
    if (notifycenter_server() === '' || $s['public_key'] === '') {
        return null;
    }
    $opts = [
        'server' => notifycenter_server(),
        'key'    => $s['public_key'],
        'locale' => notifycenter_locale(),
        'theme'  => $s['theme'],
    ];
    if (is_user_logged_in()) {
        $id = (string) get_current_user_id();
        /** Filters the user ID sent to NotifyCenter, e.g. to use your own IDs. */
        $id = (string) apply_filters('notifycenter_user_id', $id, wp_get_current_user());
        $opts['user'] = $id;
        $hash = notifycenter_user_hash($id);
        if ($hash !== '') {
            $opts['userHash'] = $hash;
        }
    } elseif (!$s['visitors']) {
        return null;
    }
    if ($s['accent'] !== '') {
        $opts['accent'] = $s['accent'];
    }
    if ($admin) {
        $opts['bell'] = '#wp-admin-bar-notifycenter .ab-item';
    } elseif ($s['bell'] === 'none') {
        $opts['bell'] = false;
    } else {
        $opts['bellPosition'] = $s['bell_position'];
    }
    if ($s['push']) {
        $opts['serviceWorker'] = notifycenter_sw_path();
    }
    if ($s['telegram']) {
        $opts['telegram'] = true;
    }
    /** Filters the options passed to NotifyCenter.init(). */
    return apply_filters('notifycenter_init_options', $opts, $admin);
}

function notifycenter_enqueue(bool $admin = false): void
{
    $opts = notifycenter_init_options($admin);
    if ($opts === null) {
        return;
    }
    wp_enqueue_script('notifycenter', notifycenter_server() . '/sdk/notifycenter.js', [], NOTIFYCENTER_PLUGIN_VERSION, ['in_footer' => true]);
    $json = wp_json_encode($opts, JSON_UNESCAPED_UNICODE | JSON_UNESCAPED_SLASHES | JSON_HEX_TAG | JSON_HEX_AMP);
    // A bell placed with the shortcode wins over the floating one.
    $script = "(function(){var o={$json};var b=document.querySelector('[data-notifycenter-bell]');"
        . "if(b&&o.bell!==false&&typeof o.bell!=='string')o.bell=b;window.notifycenter=NotifyCenter.init(o);})();";
    wp_add_inline_script('notifycenter', $script);
}

add_action('wp_enqueue_scripts', static function (): void {
    notifycenter_enqueue(false);
});

add_action('admin_enqueue_scripts', static function (): void {
    if (notifycenter_settings()['dashboard']) {
        notifycenter_enqueue(true);
    }
});

add_action('admin_bar_menu', static function (WP_Admin_Bar $bar): void {
    if (is_admin() && notifycenter_settings()['dashboard'] && notifycenter_init_options(true) !== null) {
        $bar->add_node(['id' => 'notifycenter', 'title' => '', 'parent' => 'top-secondary', 'meta' => ['title' => __('Notifications', 'notifycenter')]]);
    }
}, 80);

/** [notifycenter_bell] puts the bell where the shortcode is. */
add_shortcode('notifycenter_bell', static function (): string {
    return '<span data-notifycenter-bell style="display:inline-block"></span>';
});

// ---------------------------------------------------------------------------
// Service worker for push notifications

/**
 * Address of the service worker on this site. It is served by WordPress
 * itself under the home page, so it works whatever the web server does with
 * .js files, and its scope is the whole site.
 */
function notifycenter_sw_path(): string
{
    $url = home_url('/?notifycenter-sw=1');
    return (string) wp_parse_url($url, PHP_URL_PATH) . '?notifycenter-sw=1';
}

add_action('init', static function (): void {
    if (!isset($_GET['notifycenter-sw']) || notifycenter_server() === '') {
        return;
    }
    header('Content-Type: application/javascript; charset=utf-8');
    header('Cache-Control: no-cache');
    header('Service-Worker-Allowed: /');
    header('X-Content-Type-Options: nosniff');
    $server = wp_json_encode(notifycenter_server(), JSON_UNESCAPED_SLASHES);
    $icon = get_site_icon_url(192);
    echo "self.NC_SERVER = {$server};\n";
    if ($icon !== '') {
        echo 'self.NC_ICON = ' . wp_json_encode($icon, JSON_UNESCAPED_SLASHES) . ";\n";
    }
    echo "importScripts(self.NC_SERVER + '/sdk/push-sw.js');\n";
    exit;
}, 0);

// ---------------------------------------------------------------------------
// Announcing new posts

add_action('transition_post_status', static function (string $new, string $old, WP_Post $post): void {
    $s = notifycenter_settings();
    if (!$s['announce_posts'] || $new !== 'publish' || $old === 'publish' || $post->post_type !== 'post' || $post->post_password !== '') {
        return;
    }
    $notification = [
        'display' => 'inbox',
        'level'   => 'info',
        'title'   => wp_strip_all_tags(get_the_title($post)),
        'body'    => wp_trim_words(wp_strip_all_tags((string) get_the_excerpt($post)), 30, '…'),
        'url'     => get_permalink($post),
        'push'    => (bool) $s['announce_push'],
        'ttl'     => 14 * DAY_IN_SECONDS,
    ];
    $image = get_the_post_thumbnail_url($post, 'medium_large');
    if (is_string($image) && str_starts_with($image, 'https://')) {
        $notification['imageUrl'] = $image;
    }
    /** Filters the notification for a new post; return null to skip it. */
    $notification = apply_filters('notifycenter_post_notification', $notification, $post);
    if (is_array($notification)) {
        $res = notifycenter_publish($notification, 'wp-post-' . $post->ID . '-' . get_current_blog_id());
        if (is_wp_error($res)) {
            error_log('NotifyCenter: ' . $res->get_error_message());
        }
    }
}, 10, 3);

// ---------------------------------------------------------------------------
// Settings page

add_action('admin_menu', static function (): void {
    add_options_page('NotifyCenter', 'NotifyCenter', 'manage_options', 'notifycenter', 'notifycenter_settings_page');
});

add_filter('plugin_action_links_' . plugin_basename(__FILE__), static function (array $links): array {
    array_unshift($links, '<a href="' . esc_url(admin_url('options-general.php?page=notifycenter')) . '">' . esc_html__('Settings', 'notifycenter') . '</a>');
    return $links;
});

add_action('admin_init', static function (): void {
    register_setting('notifycenter', NOTIFYCENTER_OPTION, [
        'type'              => 'array',
        'sanitize_callback' => 'notifycenter_sanitize',
        'default'           => [],
    ]);
});

/**
 * @param mixed $in
 * @return array<string, mixed>
 */
function notifycenter_sanitize($in): array
{
    $in = is_array($in) ? $in : [];
    $old = notifycenter_settings();
    $text = static fn(string $k): string => trim(sanitize_text_field((string) ($in[$k] ?? '')));
    $pick = static fn(string $k, array $allowed, string $default): string => in_array($in[$k] ?? '', $allowed, true) ? (string) $in[$k] : $default;
    $server = esc_url_raw(trim((string) ($in['server'] ?? '')), ['https', 'http']);
    $out = [
        'server'         => rtrim($server, '/'),
        'public_key'     => $text('public_key'),
        // Secrets are not shown again; an empty field keeps the saved value.
        'secret_key'     => $text('secret_key') !== '' ? $text('secret_key') : (string) $old['secret_key'],
        'signing_secret' => $text('signing_secret') !== '' ? $text('signing_secret') : (string) $old['signing_secret'],
        'visitors'       => !empty($in['visitors']),
        'bell'           => $pick('bell', ['floating', 'none'], 'floating'),
        'bell_position'  => $pick('bell_position', ['bottom-end', 'bottom-start', 'top-end', 'top-start'], 'bottom-end'),
        'theme'          => $pick('theme', ['auto', 'light', 'dark'], 'auto'),
        'accent'         => (string) (sanitize_hex_color((string) ($in['accent'] ?? '')) ?? ''),
        'push'           => !empty($in['push']),
        'telegram'       => !empty($in['telegram']),
        'dashboard'      => !empty($in['dashboard']),
        'announce_posts' => !empty($in['announce_posts']),
        'announce_push'  => !empty($in['announce_push']),
    ];
    if (!empty($in['clear_secret_key'])) {
        $out['secret_key'] = '';
    }
    if (!empty($in['clear_signing_secret'])) {
        $out['signing_secret'] = '';
    }
    if ($out['public_key'] !== '' && !str_starts_with($out['public_key'], 'pk_')) {
        add_settings_error('notifycenter', 'public_key', __('The public key starts with pk_.', 'notifycenter'));
    }
    if ($out['push'] && !str_starts_with(home_url(), 'https://')) {
        add_settings_error('notifycenter', 'push', __('Push notifications need a site served over HTTPS.', 'notifycenter'), 'warning');
    }
    return $out;
}

function notifycenter_settings_page(): void
{
    if (!current_user_can('manage_options')) {
        return;
    }
    $s = notifycenter_settings();
    $name = NOTIFYCENTER_OPTION;
    $check = static function (string $key, string $label) use ($s, $name): void {
        printf(
            '<label><input type="checkbox" name="%s[%s]" value="1" %s> %s</label><br>',
            esc_attr($name), esc_attr($key), checked((bool) ($s[$key] ?? false), true, false), esc_html($label)
        );
    };
    $select = static function (string $key, array $options) use ($s, $name): void {
        printf('<select name="%s[%s]">', esc_attr($name), esc_attr($key));
        foreach ($options as $value => $label) {
            printf('<option value="%s" %s>%s</option>', esc_attr($value), selected($s[$key], $value, false), esc_html($label));
        }
        echo '</select>';
    };
    $test = null;
    if (isset($_POST['notifycenter_test']) && check_admin_referer('notifycenter_test')) {
        $test = notifycenter_send(get_current_user_id(), __('NotifyCenter works', 'notifycenter'), __('This is a test from WordPress.', 'notifycenter'), [
            'display' => 'toast', 'level' => 'success', 'url' => admin_url('options-general.php?page=notifycenter'), 'push' => true,
        ]);
    }
    ?>
    <div class="wrap">
        <h1>NotifyCenter</h1>
        <?php if ($test !== null): ?>
            <div class="notice <?php echo is_wp_error($test) ? 'notice-error' : 'notice-success'; ?>"><p>
                <?php echo esc_html(is_wp_error($test) ? $test->get_error_message() : __('Sent. It shows up on the site for your account in a moment.', 'notifycenter')); ?>
            </p></div>
        <?php endif; ?>
        <form method="post" action="options.php">
            <?php settings_fields('notifycenter'); ?>
            <h2><?php esc_html_e('Connection', 'notifycenter'); ?></h2>
            <table class="form-table" role="presentation">
                <tr><th scope="row"><label for="nc-server"><?php esc_html_e('Server URL', 'notifycenter'); ?></label></th>
                    <td><input id="nc-server" class="regular-text code" type="url" name="<?php echo esc_attr($name); ?>[server]" value="<?php echo esc_attr($s['server']); ?>" placeholder="https://notify.example.com"></td></tr>
                <tr><th scope="row"><label for="nc-pk"><?php esc_html_e('Public key', 'notifycenter'); ?></label></th>
                    <td><input id="nc-pk" class="regular-text code" name="<?php echo esc_attr($name); ?>[public_key]" value="<?php echo esc_attr($s['public_key']); ?>" placeholder="pk_…">
                    <p class="description"><?php esc_html_e('From the app’s page in the NotifyCenter admin panel. Add this site to the app’s allowed websites.', 'notifycenter'); ?></p></td></tr>
                <tr><th scope="row"><label for="nc-sk"><?php esc_html_e('Secret key', 'notifycenter'); ?></label></th>
                    <td><input id="nc-sk" class="regular-text code" type="password" autocomplete="off" name="<?php echo esc_attr($name); ?>[secret_key]" placeholder="<?php echo $s['secret_key'] !== '' ? esc_attr__('Saved. Leave empty to keep it.', 'notifycenter') : 'sk_…'; ?>">
                    <?php if ($s['secret_key'] !== '') { $check('clear_secret_key', __('Remove the saved key', 'notifycenter')); } ?>
                    <p class="description"><?php esc_html_e('Optional. Needed to announce posts and for notifycenter_publish(). A scoped key that can only publish is best.', 'notifycenter'); ?></p></td></tr>
                <tr><th scope="row"><label for="nc-us"><?php esc_html_e('Signing secret', 'notifycenter'); ?></label></th>
                    <td><input id="nc-us" class="regular-text code" type="password" autocomplete="off" name="<?php echo esc_attr($name); ?>[signing_secret]" placeholder="<?php echo $s['signing_secret'] !== '' ? esc_attr__('Saved. Leave empty to keep it.', 'notifycenter') : 'us_…'; ?>">
                    <?php if ($s['signing_secret'] !== '') { $check('clear_signing_secret', __('Remove the saved secret', 'notifycenter')); } ?>
                    <p class="description"><?php esc_html_e('Needed when the app requires signed users. The plugin then signs the ID of every signed-in user.', 'notifycenter'); ?></p></td></tr>
            </table>

            <h2><?php esc_html_e('On the site', 'notifycenter'); ?></h2>
            <table class="form-table" role="presentation">
                <tr><th scope="row"><?php esc_html_e('Who', 'notifycenter'); ?></th>
                    <td><?php $check('visitors', __('Also show notifications for everyone to visitors who are not signed in', 'notifycenter')); ?></td></tr>
                <tr><th scope="row"><?php esc_html_e('Bell', 'notifycenter'); ?></th>
                    <td><?php $select('bell', ['floating' => __('Floating button', 'notifycenter'), 'none' => __('None (popups only)', 'notifycenter')]); ?>
                        <?php $select('bell_position', ['bottom-end' => __('Bottom, end', 'notifycenter'), 'bottom-start' => __('Bottom, start', 'notifycenter'), 'top-end' => __('Top, end', 'notifycenter'), 'top-start' => __('Top, start', 'notifycenter')]); ?>
                        <p class="description"><?php echo wp_kses(__('Or put <code>[notifycenter_bell]</code> in a menu, widget or template to place the bell there.', 'notifycenter'), ['code' => []]); ?></p></td></tr>
                <tr><th scope="row"><?php esc_html_e('Look', 'notifycenter'); ?></th>
                    <td><?php $select('theme', ['auto' => __('Follow the system', 'notifycenter'), 'light' => __('Light', 'notifycenter'), 'dark' => __('Dark', 'notifycenter')]); ?>
                        <input type="text" class="small-text code" name="<?php echo esc_attr($name); ?>[accent]" value="<?php echo esc_attr($s['accent']); ?>" placeholder="#5b5bd6" aria-label="<?php esc_attr_e('Accent colour', 'notifycenter'); ?>"></td></tr>
                <tr><th scope="row"><?php esc_html_e('Push', 'notifycenter'); ?></th>
                    <td><?php $check('push', __('Offer push notifications in the browser', 'notifycenter')); ?>
                        <?php $check('telegram', __('Offer Telegram when the server has a bot', 'notifycenter')); ?>
                        <p class="description"><?php
                            /* translators: %s: path of the service worker */
                            printf(esc_html__('The plugin serves the service worker at %s.', 'notifycenter'), '<code>' . esc_html(notifycenter_sw_path()) . '</code>');
                        ?></p></td></tr>
                <tr><th scope="row"><?php esc_html_e('Dashboard', 'notifycenter'); ?></th>
                    <td><?php $check('dashboard', __('Also show the bell in the WordPress dashboard', 'notifycenter')); ?></td></tr>
            </table>

            <h2><?php esc_html_e('New posts', 'notifycenter'); ?></h2>
            <table class="form-table" role="presentation">
                <tr><th scope="row"><?php esc_html_e('Announce', 'notifycenter'); ?></th>
                    <td><?php $check('announce_posts', __('Send a notification to everyone when a post is published', 'notifycenter')); ?>
                        <?php $check('announce_push', __('Also as a push notification', 'notifycenter')); ?></td></tr>
            </table>
            <?php submit_button(); ?>
        </form>

        <?php if ($s['secret_key'] !== ''): ?>
            <form method="post">
                <?php wp_nonce_field('notifycenter_test'); ?>
                <p><button class="button" name="notifycenter_test" value="1"><?php esc_html_e('Send me a test notification', 'notifycenter'); ?></button></p>
            </form>
        <?php endif; ?>
    </div>
    <?php
}
