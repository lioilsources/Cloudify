import 'package:dio/dio.dart';

class ApiClient {
  static ApiClient? _instance;
  late final Dio _dio;

  ApiClient._({required String baseUrl, required String apiKey}) {
    _dio = Dio(BaseOptions(
      baseUrl: baseUrl,
      connectTimeout: const Duration(seconds: 30),
      receiveTimeout: const Duration(minutes: 15),
    ));
    if (apiKey.isNotEmpty) {
      _dio.interceptors.add(InterceptorsWrapper(
        onRequest: (options, handler) {
          options.headers['X-Vault-Key'] = apiKey;
          handler.next(options);
        },
      ));
    }
  }

  static ApiClient get instance {
    _instance ??= ApiClient._(baseUrl: 'http://localhost:8090', apiKey: '');
    return _instance!;
  }

  static void configure({required String baseUrl, required String apiKey}) {
    _instance = ApiClient._(baseUrl: baseUrl, apiKey: apiKey);
  }

  Dio get dio => _dio;
}
