<?php
// Checks the plugin with small stand-ins for the WordPress functions it
// calls:  php sdk/wordpress/tests/run.php
define('ABSPATH', '/');
define('DAY_IN_SECONDS', 86400);
$GLOBALS['opts'] = []; $GLOBALS['hooks'] = []; $GLOBALS['scripts'] = []; $GLOBALS['logged'] = true;
class WP_Error { public function __construct(public $code = '', public $msg = '', public $data = null) {} function get_error_message() { return $this->msg; } }
class WP_Post { public $ID = 5; public $post_type = 'post'; public $post_password = ''; }
class WP_Admin_Bar { function add_node($n) {} }
function get_option($k, $d = false) { return $GLOBALS['opts'][$k] ?? $d; }
function add_action($h, $f, $p = 10, $a = 1) { $GLOBALS['hooks'][$h][] = $f; }
function add_filter($h, $f, $p = 10, $a = 1) { $GLOBALS['hooks'][$h][] = $f; }
function apply_filters($h, $v, ...$a) { return $v; }
function add_shortcode($t, $f) { $GLOBALS['short'][$t] = $f; }
function plugin_basename($f) { return 'notifycenter/notifycenter.php'; }
function determine_locale() { return 'fa_IR'; }
function is_user_logged_in() { return $GLOBALS['logged']; }
function get_current_user_id() { return 7; }
function wp_get_current_user() { return null; }
function wp_json_encode($v, $f = 0) { return json_encode($v, $f); }
function wp_enqueue_script(...$a) { $GLOBALS['scripts'][] = $a; }
function wp_add_inline_script($h, $s) { $GLOBALS['inline'] = $s; }
function home_url($p = '') { return 'https://blog.example/sub' . $p; }
function wp_parse_url($u, $c = -1) { return parse_url($u, $c); }
function __($s, $d = null) { return $s; }
function add_settings_error(...$a) { $GLOBALS['errs'][] = $a; }
function sanitize_text_field($s) { return trim(strip_tags($s)); }
function esc_url_raw($u, $p = null) { return $u; }
function sanitize_hex_color($c) { return preg_match('/^#[0-9a-f]{3,6}$/i', $c) ? $c : null; }
function wp_remote_request($url, $args) { $GLOBALS['posted'] = [$url, $args]; return ['code' => $args['method'] === 'DELETE' ? 200 : 201, 'body' => $args['method'] === 'DELETE' ? '{"removed":2}' : '{"id":"n1"}']; }
function get_userdata($id) { return null; }
function is_wp_error($x) { return $x instanceof WP_Error; }
function wp_remote_retrieve_response_code($r) { return $r['code']; }
function wp_remote_retrieve_body($r) { return $r['body']; }
function get_the_title($p) { return 'Hello <b>world</b>'; }
function wp_strip_all_tags($s) { return strip_tags($s); }
function get_the_excerpt($p) { return 'An excerpt'; }
function wp_trim_words($s, $n, $m) { return $s; }
function get_permalink($p) { return 'https://blog.example/sub/hello'; }
function get_the_post_thumbnail_url($p, $s) { return 'https://blog.example/img.jpg'; }
function get_current_blog_id() { return 1; }
function is_admin() { return false; }

require __DIR__ . '/../notifycenter/notifycenter.php';

function check($ok, $what) { echo ($ok ? 'ok   ' : 'FAIL ') . $what . "\n"; if (!$ok) $GLOBALS['fail'] = 1; }

check(notifycenter_init_options() === null, 'nothing without settings');
$GLOBALS['opts'][NOTIFYCENTER_OPTION] = notifycenter_sanitize([
    'server' => 'https://nc.example/ ', 'public_key' => 'pk_abc', 'secret_key' => 'sk_x', 'signing_secret' => 'us_s',
    'visitors' => '1', 'push' => '1', 'telegram' => '1', 'accent' => '#ff0000', 'bell' => 'evil', 'announce_posts' => '1', 'announce_push' => '1',
]);
$s = notifycenter_settings();
check($s['server'] === 'https://nc.example' && $s['bell'] === 'floating' && $s['accent'] === '#ff0000', 'sanitize');
$o = notifycenter_init_options();
check($o['user'] === '7' && $o['userHash'] === hash_hmac('sha256', '7', 'us_s') && $o['locale'] === 'fa-IR', 'signed user');
check($o['serviceWorker'] === '/sub/?notifycenter-sw=1' && $o['telegram'] === true, 'push options');
notifycenter_enqueue();
check(str_contains($GLOBALS['inline'], 'NotifyCenter.init(') && $GLOBALS['scripts'][0][1] === 'https://nc.example/sdk/notifycenter.js', 'enqueue');
// keeps saved secrets when the field is empty
$GLOBALS['opts'][NOTIFYCENTER_OPTION] = notifycenter_sanitize(['server' => 'https://nc.example', 'public_key' => 'pk_abc']);
check(notifycenter_settings()['secret_key'] === 'sk_x', 'secret kept');
$GLOBALS['opts'][NOTIFYCENTER_OPTION]['announce_posts'] = true;
$GLOBALS['logged'] = false;
$GLOBALS['opts'][NOTIFYCENTER_OPTION]['visitors'] = false;
check(notifycenter_init_options() === null, 'visitors off');
foreach ($GLOBALS['hooks']['transition_post_status'] as $f) { $f('publish', 'draft', new WP_Post()); }
[$url, $args] = $GLOBALS['posted'];
$body = json_decode($args['body'], true);
check($url === 'https://nc.example/v1/notifications' && $args['headers']['Idempotency-Key'] === 'wp-post-5-1' && $body['title'] === 'Hello world' && $body['url'] === 'https://blog.example/sub/hello', 'announce post');
$r = notifycenter_send([3, 4], 'Hi', 'there', ['push' => true]);
$body = json_decode($GLOBALS['posted'][1]['body'], true);
check($r['id'] === 'n1' && $body['target']['users'] === ['3', '4'] && $body['push'] === true, 'send');
$r = notifycenter_send_to_user(9, 'Hi', '', ['url' => 'https://x.example']);
check($GLOBALS['posted'][0] === 'https://nc.example/v1/users/9/notifications' && $r['id'] === 'n1', 'send to user');
foreach ($GLOBALS['hooks']['delete_user'] as $f) { $f(9); }
check($GLOBALS['posted'][0] === 'https://nc.example/v1/users/9/devices' && $GLOBALS['posted'][1]['method'] === 'DELETE', 'deleted users lose their devices');
check(($GLOBALS['short']['notifycenter_bell'])() === '<span data-notifycenter-bell style="display:inline-block"></span>', 'shortcode');
exit($GLOBALS['fail'] ?? 0);
