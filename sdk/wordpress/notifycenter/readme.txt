=== NotifyCenter ===
Contributors: iprodev
Tags: notifications, push notifications, inbox, toast, telegram
Requires at least: 6.0
Tested up to: 6.9
Requires PHP: 8.1
Stable tag: 1.2.0
License: MIT
License URI: https://opensource.org/licenses/MIT

Shows notifications from your own NotifyCenter server: a bell with an inbox, toasts, banners, modals, browser push and Telegram.

== Description ==

[NotifyCenter](https://github.com/iprodev/NotifyCenter) is a self-hosted notification service. This plugin connects a WordPress site to it:

* A bell with an inbox, plus toasts, banners and modals, in the visitor's language, right to left for Persian, Kurdish and Arabic.
* Notifications for signed-in users are targeted by their WordPress user ID. With a signing secret, the plugin signs each ID so nobody can read someone else's inbox.
* Browser push notifications. The plugin serves the service worker for you.
* A "Get them on Telegram" button when the server has a Telegram bot.
* Optionally announces new posts to everyone, with a link and the featured image.
* `notifycenter_publish()`, `notifycenter_send()` and `notifycenter_send_to_user()` for your own code, for example in WooCommerce hooks.
* When a WordPress account is deleted, its devices and chats are removed from NotifyCenter too.

== Installation ==

1. Copy the `notifycenter` folder to `wp-content/plugins` and activate the plugin.
2. In the NotifyCenter admin panel, create an app and add your site to its allowed websites.
3. Under Settings → NotifyCenter, enter the server URL and the app's public key. Add a secret key (a scoped key that can only publish is enough) to announce posts or publish from PHP.

== Frequently Asked Questions ==

= How do I place the bell in my menu? =

Put the `[notifycenter_bell]` shortcode where the bell should be.

= How do I notify one user from PHP? =

`notifycenter_send_to_user( $user_id, 'Your order shipped', 'It arrives on Friday.', [ 'url' => $url ] );` reaches the user's inbox and every browser, phone and Telegram chat they registered.

= Which filters are there? =

`notifycenter_user_id` changes the ID sent for a user, `notifycenter_init_options` changes the options of the widget, and `notifycenter_post_notification` changes or skips (return null) the notification for a new post.

== Changelog ==

= 1.2.0 =
* `notifycenter_send_to_user()`; deleted accounts lose their devices.

= 1.1.0 =
* First release.
