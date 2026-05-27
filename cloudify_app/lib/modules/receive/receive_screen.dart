import 'dart:io';
import 'package:dio/dio.dart';
import 'package:flutter/material.dart';
import 'package:mobile_scanner/mobile_scanner.dart';
import 'package:path_provider/path_provider.dart';
import '../../core/api_client.dart';

class ReceiveScreen extends StatefulWidget {
  const ReceiveScreen({super.key});

  @override
  State<ReceiveScreen> createState() => _ReceiveScreenState();
}

class _ReceiveScreenState extends State<ReceiveScreen> {
  final _urlCtrl = TextEditingController();
  bool _scanning = false;
  bool _loading = false;
  bool _downloading = false;
  double _progress = 0;
  Map<String, dynamic>? _info;
  String? _localPath;

  String? _extractToken(String url) {
    final uri = Uri.tryParse(url.trim());
    if (uri == null) return null;
    final segments = uri.pathSegments;
    final idx = segments.indexOf('share');
    if (idx >= 0 && idx + 1 < segments.length) return segments[idx + 1];
    return null;
  }

  Future<void> _fetchInfo(String url) async {
    final token = _extractToken(url);
    if (token == null) {
      _showError('Invalid Cloudify link');
      return;
    }
    setState(() => _loading = true);
    try {
      final resp = await ApiClient.instance.dio.get('/share/$token');
      setState(() {
        _info = resp.data as Map<String, dynamic>;
        _info!['_token'] = token;
      });
    } on DioException catch (e) {
      _showError('Failed to fetch info: ${e.message}');
    } finally {
      setState(() => _loading = false);
    }
  }

  Future<void> _download() async {
    final token = _info!['_token'] as String;
    final filename = _info!['filename'] as String;

    setState(() {
      _downloading = true;
      _progress = 0;
    });

    try {
      // Start download job.
      final resp = await ApiClient.instance.dio.post('/share/$token/download');
      final jobId = resp.data['job_id'] as String;

      // Poll SSE for download URL.
      final downloadUrl = await _pollDownloadJob(jobId);
      if (downloadUrl == null) return;

      // Download the file.
      final dir = await getApplicationDocumentsDirectory();
      final savePath = '${dir.path}/$filename';
      await ApiClient.instance.dio.download(
        downloadUrl,
        savePath,
        onReceiveProgress: (recv, total) {
          if (total > 0) setState(() => _progress = recv / total);
        },
      );

      setState(() {
        _localPath = savePath;
        _downloading = false;
      });
    } catch (e) {
      setState(() => _downloading = false);
      _showError('Download failed: $e');
    }
  }

  Future<String?> _pollDownloadJob(String jobId) async {
    final baseUrl = ApiClient.instance.dio.options.baseUrl;
    final uri = Uri.parse('$baseUrl/job/$jobId/status');
    final client = HttpClient();

    try {
      final req = await client.getUrl(uri);
      req.headers.set('Accept', 'text/event-stream');
      final res = await req.close();

      await for (final chunk in res.transform(const SystemEncoding().decoder)) {
        for (final line in chunk.split('\n')) {
          if (!line.startsWith('data:')) continue;
          final data = line.substring(5).trim();
          if (data.contains('"status":"done"')) {
            final match = RegExp(r'"download_url":"([^"]+)"').firstMatch(data);
            if (match != null) {
              return match.group(1)!.replaceAll(r'\/', '/');
            }
          } else if (data.contains('"status":"failed"')) {
            final match = RegExp(r'"error":"([^"]+)"').firstMatch(data);
            _showError(match?.group(1) ?? 'Download job failed');
            return null;
          } else if (data.contains('"progress"')) {
            final match = RegExp(r'"progress":(\d+)').firstMatch(data);
            if (match != null) {
              setState(() => _progress = int.parse(match.group(1)!) / 200.0);
            }
          }
        }
      }
    } finally {
      client.close();
    }
    return null;
  }

  void _showError(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg), backgroundColor: Colors.red),
    );
  }

  @override
  Widget build(BuildContext context) {
    if (_scanning) {
      return Scaffold(
        appBar: AppBar(title: const Text('Scan QR Code')),
        body: MobileScanner(
          onDetect: (capture) {
            final code = capture.barcodes.firstOrNull?.rawValue;
            if (code != null) {
              setState(() => _scanning = false);
              _urlCtrl.text = code;
              _fetchInfo(code);
            }
          },
        ),
      );
    }

    return Scaffold(
      appBar: AppBar(title: const Text('Receive')),
      body: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            Row(
              children: [
                Expanded(
                  child: TextField(
                    controller: _urlCtrl,
                    decoration: const InputDecoration(
                      labelText: 'Cloudify share link',
                      hintText: 'https://...',
                      border: OutlineInputBorder(),
                    ),
                    keyboardType: TextInputType.url,
                    onSubmitted: _fetchInfo,
                  ),
                ),
                const SizedBox(width: 8),
                IconButton.filled(
                  icon: const Icon(Icons.qr_code_scanner),
                  onPressed: () => setState(() => _scanning = true),
                  tooltip: 'Scan QR',
                ),
              ],
            ),
            const SizedBox(height: 12),
            if (!_loading)
              SizedBox(
                width: double.infinity,
                child: FilledButton(
                  onPressed: () => _fetchInfo(_urlCtrl.text),
                  child: const Text('Fetch Info'),
                ),
              ),
            if (_loading) const Center(child: CircularProgressIndicator()),
            if (_info != null && _localPath == null) ...[
              const SizedBox(height: 24),
              _infoCard(),
              const SizedBox(height: 16),
              if (!_downloading)
                SizedBox(
                  width: double.infinity,
                  child: FilledButton.icon(
                    icon: const Icon(Icons.download),
                    label: const Text('Download from UseNet'),
                    onPressed: _download,
                  ),
                ),
              if (_downloading) ...[
                LinearProgressIndicator(value: _progress > 0 ? _progress : null),
                const SizedBox(height: 8),
                Text('${(_progress * 100).toStringAsFixed(0)}% — reconstructing from UseNet...'),
              ],
            ],
            if (_localPath != null) ...[
              const SizedBox(height: 24),
              const Icon(Icons.check_circle, color: Colors.green, size: 56),
              const SizedBox(height: 12),
              const Text('Downloaded!', style: TextStyle(fontSize: 18, fontWeight: FontWeight.bold)),
              const SizedBox(height: 8),
              SelectableText(_localPath!, style: const TextStyle(fontSize: 12, color: Colors.grey)),
              const SizedBox(height: 16),
              OutlinedButton(
                onPressed: () => setState(() {
                  _info = null;
                  _localPath = null;
                  _urlCtrl.clear();
                }),
                child: const Text('Receive Another'),
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _infoCard() {
    final typeIcon = switch (_info!['artifact_type'] as String?) {
      'gallery' => Icons.photo_library,
      'directory' => Icons.folder,
      _ => Icons.insert_drive_file,
    };
    final size = _info!['size_bytes'] as int? ?? 0;
    final sizeMB = (size / 1024 / 1024).toStringAsFixed(1);
    return Card(
      child: ListTile(
        leading: Icon(typeIcon, size: 36),
        title: Text(_info!['filename'] as String? ?? 'Unknown'),
        subtitle: Text('${_info!['artifact_type']} · $sizeMB MB'),
      ),
    );
  }

  @override
  void dispose() {
    _urlCtrl.dispose();
    super.dispose();
  }
}
