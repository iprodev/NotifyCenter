import 'package:flutter/gestures.dart';
// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:notifycenter/notifycenter.dart';

import 'helpers.dart';

NotifyCenterClient newClient(FakeServer server, {String locale = 'en'}) => NotifyCenterClient(
      server: Uri.parse('https://nc.test'),
      publicKey: 'pk_test',
      user: 'u1',
      platform: 'android',
      locale: locale,
      realtime: false,
      httpClient: server.client,
      flushDelay: const Duration(milliseconds: 10),
    );

Widget app(NotifyCenterClient client, {NotifyActionHandler? onAction}) => NotifyCenterScope(
      client: client,
      onAction: onAction,
      child: MaterialApp(
        builder: (context, child) => NotifyCenterPopups(child: child!),
        home: Scaffold(
          appBar: AppBar(title: const Text('Home'), actions: const [NotificationBell()]),
          body: const Center(child: Text('page')),
        ),
      ),
    );

/// Disposes everything and lets pending timers finish, so no timer is
/// left running when the test ends.
Future<void> cleanup(WidgetTester tester, NotifyCenterClient client) async {
  await tester.pumpWidget(const SizedBox());
  client.dispose();
  await tester.pump(const Duration(seconds: 1));
}

void main() {
  testWidgets('shows banners, toasts and modals and records what happened', (tester) async {
    final server = FakeServer()
      ..items = [
        itemJson('ban', display: 'banner', level: 'warning', title: 'Maintenance tonight', inbox: false),
        itemJson('toast', display: 'toast', title: 'Backup finished', data: {'duration': 2000}),
        itemJson('modal', display: 'modal', level: 'success', title: 'Version 2 is here', inbox: false,
            html: '<p>It is <strong>faster</strong>.</p>', text: 'It is faster.',
            actions: [
              {'id': 'later', 'label': 'Later'},
            ]),
        itemJson('in1', title: 'Order received'),
      ];
    final client = newClient(server);
    await tester.pumpWidget(app(client));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text('Maintenance tonight'), findsOneWidget);
    expect(find.text('Backup finished'), findsOneWidget);
    expect(find.text('Version 2 is here'), findsOneWidget);
    expect(find.text('It is faster.'), findsOneWidget);
    expect(find.text('page'), findsOneWidget);

    // The modal's button closes it and counts as a click.
    await tester.tap(find.text('Later'));
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('Version 2 is here'), findsNothing);

    // The toast closes by itself.
    await tester.pump(const Duration(seconds: 3));
    expect(find.text('Backup finished'), findsNothing);

    final types = {for (final e in server.events) '${e['id']}:${e['type']}'};
    expect(types, containsAll(['ban:seen', 'toast:seen', 'modal:seen', 'modal:click']));

    await cleanup(tester, client);
  });

  testWidgets('each notification brings its own position, duration and delay', (tester) async {
    final server = FakeServer()
      ..items = [
        itemJson('t1', display: 'toast', title: 'Low toast', appearance: {'position': 'bottom-start', 'size': 'small', 'duration': 1}),
        itemJson('t2', display: 'toast', title: 'Sticky toast', appearance: {'duration': 0}),
        itemJson('t3', display: 'toast', title: 'Late toast', appearance: {'delay': 2}),
        itemJson('b1', display: 'banner', title: 'Footer banner', inbox: false, appearance: {'position': 'bottom', 'duration': 2}),
        itemJson('m1', display: 'modal', title: 'Big modal', inbox: false, appearance: {'size': 'large', 'position': 'top'}),
      ];
    final client = newClient(server);
    await tester.pumpWidget(app(client));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    expect(find.text('Low toast'), findsOneWidget);
    expect(find.text('Sticky toast'), findsOneWidget);
    expect(find.text('Late toast'), findsNothing);
    expect(find.text('Footer banner'), findsOneWidget);
    expect(find.text('Big modal'), findsOneWidget);
    // Bottom toasts and banners sit below the page; the top toast above it.
    final page = tester.getCenter(find.text('page')).dy;
    expect(tester.getCenter(find.text('Low toast')).dy, greaterThan(page));
    expect(tester.getCenter(find.text('Footer banner')).dy, greaterThan(page));
    expect(tester.getCenter(find.text('Sticky toast')).dy, lessThan(page));

    await tester.pump(const Duration(milliseconds: 1200));
    expect(find.text('Low toast'), findsNothing); // its own one second
    expect(find.text('Late toast'), findsNothing); // still waiting
    expect(find.text('Footer banner'), findsOneWidget);
    await tester.pump(const Duration(seconds: 1));
    expect(find.text('Late toast'), findsOneWidget); // after its two seconds
    expect(find.text('Footer banner'), findsNothing); // closed after two seconds
    await tester.pump(const Duration(seconds: 8));
    expect(find.text('Sticky toast'), findsOneWidget); // duration 0 stays

    // Closing the banner by time is not a dismissal.
    final types = {for (final e in server.events) '${e['id']}:${e['type']}'};
    expect(types, contains('b1:seen'));
    expect(types, isNot(contains('b1:dismiss')));

    await cleanup(tester, client);
  });

  test('appearance is parsed from JSON', () {
    final item = NotifyItem.fromJson(itemJson('x', display: 'toast', appearance: {'position': 'top-center', 'size': 'large', 'duration': 0, 'delay': 1.5}));
    expect(item.appearance.position, 'top-center');
    expect(item.appearance.size, 'large');
    expect(item.appearance.duration, Duration.zero);
    expect(item.appearance.timed, isFalse);
    expect(item.appearance.delay, const Duration(milliseconds: 1500));
    expect(NotifyItem.fromJson(itemJson('y')).appearance, const NotifyAppearance());
  });

  testWidgets('closing a banner dismisses it', (tester) async {
    final server = FakeServer()..items = [itemJson('ban', display: 'banner', title: 'Heads up', inbox: false)];
    final client = newClient(server);
    await tester.pumpWidget(app(client));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('Heads up'), findsOneWidget);

    await tester.tap(find.byIcon(Icons.close_rounded));
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('Heads up'), findsNothing);
    expect(server.events.map((e) => '${e['id']}:${e['type']}'), contains('ban:dismiss'));
    expect(client.snapshot.find('ban')!.state.dismissed, isTrue);

    await cleanup(tester, client);
  });

  testWidgets('modals that cannot be dismissed have no close button', (tester) async {
    final server = FakeServer()
      ..items = [itemJson('force', display: 'modal', title: 'Update required', inbox: false, dismissible: false)];
    final client = newClient(server);
    await tester.pumpWidget(app(client));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));
    expect(find.text('Update required'), findsOneWidget);
    expect(find.byIcon(Icons.close_rounded), findsNothing);

    // Tapping the backdrop does not close it either.
    await tester.tapAt(const Offset(5, 5));
    await tester.pump(const Duration(milliseconds: 100));
    expect(find.text('Update required'), findsOneWidget);

    await cleanup(tester, client);
  });

  testWidgets('the bell shows the unread count and opens the inbox', (tester) async {
    final server = FakeServer()
      ..items = [
        itemJson('a', title: 'Order received', createdAt: DateTime.now().toUtc().toIso8601String()),
        itemJson('b', title: 'Payment failed', level: 'error'),
        itemJson('c', title: 'Old news', state: {'read': true, 'seen': true}),
      ];
    final client = newClient(server);
    await tester.pumpWidget(app(client));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('2'), findsOneWidget);

    await tester.tap(find.byType(NotificationBell));
    await tester.pumpAndSettle();
    expect(find.text('Notifications'), findsOneWidget);
    expect(find.text('Order received'), findsOneWidget);
    expect(find.text('Payment failed'), findsOneWidget);
    expect(find.text('Old news'), findsOneWidget);
    expect(find.text('2 unread'), findsOneWidget);

    // Opening the inbox marks the items as seen; tapping one reads it.
    await tester.tap(find.text('Order received'));
    await tester.pump(const Duration(milliseconds: 50));
    expect(client.unread, 1);

    await tester.tap(find.byTooltip('Mark all as read'));
    await tester.pump(const Duration(milliseconds: 50));
    expect(client.unread, 0);
    expect(server.requestsTo('/v1/inbox/read-all'), hasLength(1));
    expect(server.events.map((e) => '${e['id']}:${e['type']}'), containsAll(['a:seen', 'b:seen', 'a:read']));

    await cleanup(tester, client);
  });

  testWidgets('the inbox speaks Persian right to left', (tester) async {
    final server = FakeServer()..items = [itemJson('a', title: 'سفارش جدید', dir: 'rtl')];
    final client = newClient(server, locale: 'fa');
    await tester.pumpWidget(NotifyCenterScope(
      client: client,
      child: const MaterialApp(home: Scaffold(body: NotificationInbox())),
    ));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 100));

    expect(find.text('اعلان‌ها'), findsOneWidget);
    expect(find.text('۱ خوانده‌نشده'), findsOneWidget);
    final title = tester.element(find.text('سفارش جدید'));
    expect(Directionality.of(title), TextDirection.rtl);

    await cleanup(tester, client);
  });

  testWidgets('buttons go to onAction first', (tester) async {
    final server = FakeServer()
      ..items = [
        itemJson('t', display: 'toast', title: 'Try it', data: {'duration': 0}, actions: [
          {'id': 'open', 'label': 'Open', 'url': '/settings'},
        ]),
      ];
    final client = newClient(server);
    final handled = <String>[];
    await tester.pumpWidget(app(client, onAction: (context, action, item) {
      handled.add('${item.id}:${action.id}:${action.url}');
      return true;
    }));
    await tester.pump();
    await tester.pump(const Duration(milliseconds: 300));

    await tester.tap(find.text('Open'));
    await tester.pump(const Duration(milliseconds: 300));
    expect(handled, ['t:open:/settings']);
    expect(find.text('Try it'), findsNothing);

    await cleanup(tester, client);
  });

  testWidgets('bodies render lists, bold text and links', (tester) async {
    final item = NotifyItem(
      id: 'x',
      display: NotifyDisplay.inbox,
      level: NotifyLevel.info,
      title: 't',
      html: '<p>See <a href="https://e.com">docs</a> and <strong>this</strong></p><ol><li>one</li><li>two</li></ol>',
      text: 'See docs and this',
      createdAt: DateTime.utc(2026, 1, 1),
    );
    Uri? tapped;
    await tester.pumpWidget(MaterialApp(
      home: Scaffold(body: NotificationBody(item: item, onLink: (u) => tapped = u)),
    ));
    expect(find.text('See docs and this'), findsOneWidget);
    expect(find.text('1.'), findsOneWidget);
    expect(find.text('two'), findsOneWidget);

    // Find the link span and fire its recognizer.
    final rich = tester.widget<RichText>(find.descendant(of: find.byType(NotificationBody), matching: find.byType(RichText)).first);
    final span = rich.text as TextSpan;
    TextSpan? link;
    span.visitChildren((s) {
      if (s is TextSpan && s.recognizer != null) {
        link = s;
        return false;
      }
      return true;
    });
    expect(link, isNotNull);
    expect(link!.text, 'docs');
    (link!.recognizer! as TapGestureRecognizer).onTap!();
    expect(tapped, Uri.parse('https://e.com'));
  });
}
