// Run with your own server and app key:
//
//   flutter run \
//     --dart-define=NC_SERVER=https://notify.example.com \
//     --dart-define=NC_KEY=pk_... \
//     --dart-define=NC_USER=42 \
//     --dart-define=NC_LOCALE=fa
//
// Then publish a notification in the admin panel and watch it arrive.
// Kept for Flutter versions before 3.47, where material_ui does not exist.
// ignore: deprecated_member_use
import 'package:flutter/material.dart';
import 'package:notifycenter/notifycenter.dart';

const _server = String.fromEnvironment('NC_SERVER', defaultValue: 'http://10.0.2.2:8080');
const _key = String.fromEnvironment('NC_KEY', defaultValue: 'pk_replace_me');
const _user = String.fromEnvironment('NC_USER', defaultValue: 'demo-user');
const _locale = String.fromEnvironment('NC_LOCALE', defaultValue: 'en');

void main() {
  final client = NotifyCenterClient(
    server: Uri.parse(_server),
    publicKey: _key,
    user: _user,
    locale: _locale,
    version: '1.0.0',
  );
  runApp(ExampleApp(client: client));
}

class ExampleApp extends StatelessWidget {
  const ExampleApp({super.key, required this.client});

  final NotifyCenterClient client;

  @override
  Widget build(BuildContext context) {
    return NotifyCenterScope(
      client: client,
      // Buttons with paths such as "/orders/42" are yours to handle.
      onAction: (context, action, item) {
        final url = action.url;
        if (url != null && url.startsWith('/')) {
          ScaffoldMessenger.of(context).showSnackBar(SnackBar(content: Text('Open $url')));
          return true;
        }
        return false;
      },
      child: MaterialApp(
        title: 'NotifyCenter example',
        theme: ThemeData(colorSchemeSeed: const Color(0xFF5B5BD6), useMaterial3: true),
        darkTheme: ThemeData(colorSchemeSeed: const Color(0xFF5B5BD6), brightness: Brightness.dark, useMaterial3: true),
        builder: (context, child) => NotifyCenterPopups(child: child!),
        home: const HomePage(),
      ),
    );
  }
}

class HomePage extends StatelessWidget {
  const HomePage({super.key});

  @override
  Widget build(BuildContext context) {
    final client = NotifyCenterScope.of(context);
    return Scaffold(
      appBar: AppBar(
        title: const Text('My App'),
        actions: const [NotificationBell(), SizedBox(width: 8)],
      ),
      body: ListView(
        padding: const EdgeInsets.all(16),
        children: [
          Card(
            child: ListTile(
              leading: Icon(client.streaming ? Icons.wifi_rounded : Icons.sync_rounded),
              title: Text(client.loaded ? '${client.items.length} live, ${client.unread} unread' : 'Connecting…'),
              subtitle: Text(client.lastError?.toString() ?? 'Signed in as ${client.user}'),
              trailing: IconButton(icon: const Icon(Icons.refresh_rounded), onPressed: client.refresh),
            ),
          ),
          const SizedBox(height: 16),
          const Card(
            clipBehavior: Clip.antiAlias,
            child: SizedBox(height: 420, child: NotificationInbox()),
          ),
        ],
      ),
    );
  }
}
