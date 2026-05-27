import 'dart:io';
import 'package:archive/archive_io.dart';
import 'package:dio/dio.dart';
import 'package:file_picker/file_picker.dart';
import 'package:flutter/material.dart';
import 'package:photo_manager/photo_manager.dart';
import 'package:photo_manager_image_provider/photo_manager_image_provider.dart';
import 'package:share_plus/share_plus.dart';
import '../../core/api_client.dart';

enum UploadType { gallery, directory, file }

class UploadScreen extends StatefulWidget {
  const UploadScreen({super.key});

  @override
  State<UploadScreen> createState() => _UploadScreenState();
}

class _UploadScreenState extends State<UploadScreen> {
  double _progress = 0;
  String _status = '';
  String? _shareUrl;
  bool _uploading = false;

  @override
  Widget build(BuildContext context) {
    return Scaffold(
      appBar: AppBar(title: const Text('Upload')),
      body: Padding(
        padding: const EdgeInsets.all(20),
        child: Column(
          children: [
            if (!_uploading && _shareUrl == null) ...[
              const Text('Choose what to upload',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.bold)),
              const SizedBox(height: 24),
              _uploadTile(
                icon: Icons.photo_library,
                label: 'Gallery',
                subtitle: 'Select photos from camera roll',
                onTap: () => _startUpload(UploadType.gallery),
              ),
              const SizedBox(height: 12),
              _uploadTile(
                icon: Icons.folder,
                label: 'Directory',
                subtitle: 'Upload an entire folder',
                onTap: () => _startUpload(UploadType.directory),
              ),
              const SizedBox(height: 12),
              _uploadTile(
                icon: Icons.insert_drive_file,
                label: 'Single File',
                subtitle: 'Upload any large file',
                onTap: () => _startUpload(UploadType.file),
              ),
            ],
            if (_uploading) ...[
              const SizedBox(height: 40),
              Text(_status, textAlign: TextAlign.center),
              const SizedBox(height: 20),
              LinearProgressIndicator(value: _progress > 0 ? _progress : null),
              const SizedBox(height: 8),
              if (_progress > 0) Text('${(_progress * 100).toStringAsFixed(0)}%'),
            ],
            if (_shareUrl != null) ...[
              const SizedBox(height: 20),
              const Icon(Icons.check_circle, color: Colors.green, size: 56),
              const SizedBox(height: 16),
              const Text('Upload complete!',
                  style: TextStyle(fontSize: 18, fontWeight: FontWeight.bold)),
              const SizedBox(height: 12),
              SelectableText(_shareUrl!, textAlign: TextAlign.center,
                  style: const TextStyle(fontSize: 13, color: Colors.blue)),
              const SizedBox(height: 20),
              Row(
                mainAxisAlignment: MainAxisAlignment.center,
                children: [
                  FilledButton.icon(
                    icon: const Icon(Icons.share),
                    label: const Text('Share Link'),
                    onPressed: () => Share.share(_shareUrl!),
                  ),
                  const SizedBox(width: 12),
                  OutlinedButton(
                    onPressed: () => setState(() {
                      _shareUrl = null;
                      _progress = 0;
                      _status = '';
                    }),
                    child: const Text('New Upload'),
                  ),
                ],
              ),
            ],
          ],
        ),
      ),
    );
  }

  Widget _uploadTile({
    required IconData icon,
    required String label,
    required String subtitle,
    required VoidCallback onTap,
  }) {
    return Card(
      child: ListTile(
        leading: Icon(icon, size: 32),
        title: Text(label, style: const TextStyle(fontWeight: FontWeight.bold)),
        subtitle: Text(subtitle),
        trailing: const Icon(Icons.arrow_forward_ios, size: 16),
        onTap: onTap,
        contentPadding: const EdgeInsets.symmetric(horizontal: 16, vertical: 8),
      ),
    );
  }

  Future<void> _startUpload(UploadType type) async {
    File? uploadFile;
    String filename = '';

    try {
      switch (type) {
        case UploadType.gallery:
          uploadFile = await _pickAndZipGallery();
          if (uploadFile == null) return;
          filename = 'gallery.zip';
          break;
        case UploadType.directory:
          uploadFile = await _pickAndZipDirectory();
          if (uploadFile == null) return;
          filename = 'directory.zip';
          break;
        case UploadType.file:
          final result = await FilePicker.platform.pickFiles(allowMultiple: false);
          if (result == null || result.files.isEmpty) return;
          uploadFile = File(result.files.first.path!);
          filename = result.files.first.name;
          break;
      }
    } catch (e) {
      _showError('Failed to pick files: $e');
      return;
    }

    final endpoint = switch (type) {
      UploadType.gallery => '/upload/gallery',
      UploadType.directory => '/upload/directory',
      UploadType.file => '/upload/file',
    };

    setState(() {
      _uploading = true;
      _status = 'Uploading $filename to vault...';
      _progress = 0;
    });

    try {
      final formData = FormData.fromMap({
        'file': await MultipartFile.fromFile(uploadFile.path, filename: filename),
      });

      final resp = await ApiClient.instance.dio.post(
        endpoint,
        data: formData,
        onSendProgress: (sent, total) {
          if (total > 0) setState(() => _progress = sent / total * 0.5);
        },
      );

      final jobId = resp.data['job_id'] as String;
      setState(() {
        _status = 'Uploading to UseNet...';
        _progress = 0.5;
      });

      await _pollJobStatus(jobId);
    } catch (e) {
      setState(() {
        _uploading = false;
        _status = '';
      });
      _showError('Upload failed: $e');
    } finally {
      if (uploadFile.path.contains('cloudify_tmp_')) {
        uploadFile.deleteSync();
      }
    }
  }

  Future<File?> _pickAndZipGallery() async {
    final perm = await PhotoManager.requestPermissionExtend();
    if (!perm.isAuth) {
      _showError('Photo library access denied');
      return null;
    }

    // Show photo picker via photo_manager.
    final albums = await PhotoManager.getAssetPathList(type: RequestType.image);
    if (albums.isEmpty) return null;
    final assets = await albums.first.getAssetListPaged(page: 0, size: 200);

    if (!mounted) return null;
    final selected = await showDialog<List<AssetEntity>>(
      context: context,
      builder: (_) => _GalleryPickerDialog(assets: assets),
    );
    if (selected == null || selected.isEmpty) return null;

    setState(() => _status = 'Creating ZIP...');

    final tmpPath = '${Directory.systemTemp.path}/cloudify_tmp_gallery.zip';
    final archive = Archive();
    for (final asset in selected) {
      final file = await asset.originFile;
      if (file == null) continue;
      final bytes = await file.readAsBytes();
      archive.addFile(ArchiveFile(asset.title ?? file.uri.pathSegments.last, bytes.length, bytes));
    }
    final zipBytes = ZipEncoder().encode(archive);
    final out = File(tmpPath);
    await out.writeAsBytes(zipBytes!);
    return out;
  }

  Future<File?> _pickAndZipDirectory() async {
    final result = await FilePicker.platform.getDirectoryPath();
    if (result == null) return null;

    setState(() => _status = 'Creating ZIP...');

    final dir = Directory(result);
    final tmpPath = '${Directory.systemTemp.path}/cloudify_tmp_directory.zip';
    final encoder = ZipFileEncoder();
    encoder.create(tmpPath);
    await encoder.addDirectory(dir);
    encoder.close();
    return File(tmpPath);
  }

  Future<void> _pollJobStatus(String jobId) async {
    final baseUrl = ApiClient.instance.dio.options.baseUrl;
    final uri = Uri.parse('$baseUrl/upload/$jobId/status');
    final client = HttpClient();

    try {
      final req = await client.getUrl(uri);
      req.headers.set('X-Vault-Key', ApiClient.instance.dio.options.headers['X-Vault-Key'] ?? '');
      req.headers.set('Accept', 'text/event-stream');
      final res = await req.close();

      await for (final chunk in res.transform(const SystemEncoding().decoder)) {
        for (final line in chunk.split('\n')) {
          if (!line.startsWith('data:')) continue;
          final json = line.substring(5).trim();
          _handleJobEvent(json);
          if (_shareUrl != null) return;
        }
      }
    } finally {
      client.close();
    }
  }

  void _handleJobEvent(String json) {
    // Simple parse without full JSON library to keep widget logic minimal.
    if (json.contains('"status":"done"')) {
      final match = RegExp(r'"share_url":"([^"]+)"').firstMatch(json);
      if (match != null) {
        final url = match.group(1)!.replaceAll(r'\/', '/');
        setState(() {
          _uploading = false;
          _shareUrl = url;
          _progress = 1.0;
        });
      }
    } else if (json.contains('"status":"failed"')) {
      final match = RegExp(r'"error":"([^"]+)"').firstMatch(json);
      setState(() {
        _uploading = false;
        _status = '';
      });
      _showError(match?.group(1) ?? 'Upload failed');
    } else if (json.contains('"progress"')) {
      final match = RegExp(r'"progress":(\d+)').firstMatch(json);
      if (match != null) {
        final pct = int.tryParse(match.group(1)!) ?? 0;
        setState(() => _progress = 0.5 + pct / 200.0);
      }
    }
  }

  void _showError(String msg) {
    if (!mounted) return;
    ScaffoldMessenger.of(context).showSnackBar(
      SnackBar(content: Text(msg), backgroundColor: Colors.red),
    );
  }
}

class _GalleryPickerDialog extends StatefulWidget {
  final List<AssetEntity> assets;
  const _GalleryPickerDialog({required this.assets});

  @override
  State<_GalleryPickerDialog> createState() => _GalleryPickerDialogState();
}

class _GalleryPickerDialogState extends State<_GalleryPickerDialog> {
  final Set<int> _selected = {};

  @override
  Widget build(BuildContext context) {
    return AlertDialog(
      title: Text('Select Photos (${_selected.length} selected)'),
      content: SizedBox(
        width: double.maxFinite,
        height: 400,
        child: GridView.builder(
          gridDelegate: const SliverGridDelegateWithFixedCrossAxisCount(
            crossAxisCount: 3, mainAxisSpacing: 4, crossAxisSpacing: 4,
          ),
          itemCount: widget.assets.length,
          itemBuilder: (ctx, i) {
            final selected = _selected.contains(i);
            return GestureDetector(
              onTap: () => setState(() {
                if (selected) { _selected.remove(i); } else { _selected.add(i); }
              }),
              child: Stack(
                fit: StackFit.expand,
                children: [
                  AssetEntityImage(widget.assets[i], isOriginal: false, fit: BoxFit.cover),
                  if (selected)
                    const ColoredBox(
                      color: Color(0x88000000),
                      child: Center(child: Icon(Icons.check_circle, color: Colors.white, size: 32)),
                    ),
                ],
              ),
            );
          },
        ),
      ),
      actions: [
        TextButton(onPressed: () => Navigator.pop(context), child: const Text('Cancel')),
        FilledButton(
          onPressed: _selected.isEmpty ? null : () {
            Navigator.pop(context, _selected.map((i) => widget.assets[i]).toList());
          },
          child: Text('Upload ${_selected.length}'),
        ),
      ],
    );
  }
}
