import 'package:flutter/material.dart';

// Local library screen — shows uploads stored in SharedPreferences.
// For Stage 1, this is a placeholder with an informational message.
class LibraryScreen extends StatelessWidget {
  const LibraryScreen({super.key});

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('My Uploads')),
      body: const Center(
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Icon(Icons.cloud_upload_outlined, size: 64, color: Colors.grey),
            SizedBox(height: 16),
            Text(
              'Your uploads appear here after\na successful upload completes.',
              textAlign: TextAlign.center,
              style: TextStyle(color: Colors.grey),
            ),
          ],
        ),
      ),
    );
  }
}
