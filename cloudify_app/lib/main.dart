import 'package:flutter/material.dart';

import 'core/api_client.dart';
import 'core/prefs.dart';
import 'modules/library/library_screen.dart';
import 'modules/receive/receive_screen.dart';
import 'modules/settings/settings_screen.dart';
import 'modules/upload/upload_screen.dart';

void main() async {
  WidgetsFlutterBinding.ensureInitialized();
  final baseUrl = await Prefs.getBaseUrl();
  final apiKey = await Prefs.getApiKey();
  ApiClient.configure(baseUrl: baseUrl, apiKey: apiKey);
  runApp(const CloudifyApp());
}

class CloudifyApp extends StatelessWidget {
  const CloudifyApp({super.key});

  @override
  Widget build(BuildContext context) {
    return MaterialApp(
      title: 'Cloudify',
      theme: ThemeData(
        colorScheme: ColorScheme.fromSeed(seedColor: const Color(0xFF5C7AFF)),
        useMaterial3: true,
      ),
      home: const MainShell(),
    );
  }
}

class MainShell extends StatefulWidget {
  const MainShell({super.key});

  @override
  State<MainShell> createState() => _MainShellState();
}

class _MainShellState extends State<MainShell> {
  int _tab = 0;

  static const _screens = [
    UploadScreen(),
    ReceiveScreen(),
    LibraryScreen(),
    SettingsScreen(),
  ];

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      body: IndexedStack(index: _tab, children: _screens),
      bottomNavigationBar: NavigationBar(
        selectedIndex: _tab,
        onDestinationSelected: (i) => setState(() => _tab = i),
        destinations: const [
          NavigationDestination(icon: Icon(Icons.upload), label: 'Upload'),
          NavigationDestination(icon: Icon(Icons.download), label: 'Receive'),
          NavigationDestination(icon: Icon(Icons.photo_library), label: 'Library'),
          NavigationDestination(icon: Icon(Icons.settings), label: 'Settings'),
        ],
      ),
    );
  }
}
