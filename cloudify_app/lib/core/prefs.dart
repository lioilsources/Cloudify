import 'package:shared_preferences/shared_preferences.dart';

class Prefs {
  static const _keyBaseUrl = 'vault_base_url';
  static const _keyApiKey = 'vault_api_key';

  static Future<String> getBaseUrl() async {
    final p = await SharedPreferences.getInstance();
    return p.getString(_keyBaseUrl) ?? 'http://localhost:8090';
  }

  static Future<String> getApiKey() async {
    final p = await SharedPreferences.getInstance();
    return p.getString(_keyApiKey) ?? '';
  }

  static Future<void> save({required String baseUrl, required String apiKey}) async {
    final p = await SharedPreferences.getInstance();
    await p.setString(_keyBaseUrl, baseUrl);
    await p.setString(_keyApiKey, apiKey);
  }
}
