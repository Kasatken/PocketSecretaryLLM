import 'dart:async';
import 'dart:convert';
import 'dart:io';

import 'package:http/http.dart' as http;

import '../core/device_storage.dart';
import 'api_error.dart';

typedef Json = Map<String, dynamic>;

/// Единственная дверь в сеть. Здесь и только здесь: токены, их обновление, разбор ошибок.
/// Экраны и хранилища получают данные или [ApiError] с готовой фразой.
///
/// Токенов два. Access живёт 15 минут и лежит только в памяти. Refresh живёт две недели, лежит
/// в защищённом хранилище телефона и нужен, чтобы получить новый access. Сервер рассчитан на браузер, поэтому refresh приходит и уходит как cookie.
class ApiClient {
  ApiClient({required this.baseUrl, required this._http, required this._storage});

  final String baseUrl;
  final http.Client _http;
  final DeviceStorage _storage;

  /// Под этим именем refresh-токен лежит в хранилище телефона.
  static const refreshTokenKey = 'refresh_token';

  /// Сервер отказал в продлении: человека пора вернуть на экран входа.
  void Function()? onSessionEnded;

  String? _accessToken;
  Future<Json>? _refreshing;

  Future<Json> get(String path, {Map<String, String> query = const {}, Duration timeout = _defaultTimeout}) =>
      _authorized('GET', path, query: query, timeout: timeout);

  Future<Json> post(String path, {Object? body, Duration timeout = _defaultTimeout}) =>
      _authorized('POST', path, body: body, timeout: timeout);

  Future<Json> patch(String path, {Object? body}) => _authorized('PATCH', path, body: body);

  Future<Json> delete(String path) => _authorized('DELETE', path);

  // ─── Сессия ───

  Future<bool> get hasSavedSession async => await _storage.read(refreshTokenKey) != null;

  /// Вход и регистрация. Ответ — как у [refresh].
  Future<Json> signIn(String path, Json body) async => _openSession(await _send('POST', path, body: body));

  /// Получает новый access-токен. Сколько бы запросов ни попросили об этом одновременно, обновление одно на всех.
  Future<Json> refresh() => _refreshing ??= _refresh().whenComplete(() => _refreshing = null);

  /// Забывает токены. Сервер о выходе сообщать незачем: он лишь попросил бы удалить cookie.
  Future<void> signOut() async {
    _accessToken = null;
    await _storage.delete(refreshTokenKey);
  }

  Future<Json> _refresh() async {
    final refreshToken = await _storage.read(refreshTokenKey);
    if (refreshToken == null) throw const ApiError.sessionEnded();
    try {
      final response = await _send('POST', '/auth/refresh', headers: {'Cookie': 'refresh_token=$refreshToken'});
      // Пока ответ ехал, человек вышел: чужой уже токен сохранять нельзя.
      if (await _storage.read(refreshTokenKey) == null) throw const ApiError.sessionEnded();
      return await _openSession(response);
    } on ApiError catch (error) {
      // Выход — это только отказ в доступе. Пропала сеть — человек остаётся на месте.
      if (error.isAccessDenied) {
        await signOut();
        onSessionEnded?.call();
      }
      rethrow;
    }
  }

  Future<Json> _openSession(http.Response response) async {
    final body = _read(response);
    _accessToken = body['access_token'] as String;
    final cookie = _refreshCookie.firstMatch(response.headers['set-cookie'] ?? '');
    if (cookie != null) await _storage.write(refreshTokenKey, cookie.group(1)!);
    return body;
  }

  // ─── Запросы ───

  Future<Json> _authorized(
    String method,
    String path, {
    Object? body,
    Map<String, String> query = const {},
    Duration timeout = _defaultTimeout,
  }) async {
    Future<http.Response> attempt() => _send(
      method,
      path,
      body: body,
      query: query,
      timeout: timeout,
      headers: {'Authorization': 'Bearer $_accessToken'},
    );

    if (_accessToken == null) await refresh();
    final response = await attempt();
    if (response.statusCode != 401) return _read(response);
    await refresh(); // access-токен истёк: продлеваем и повторяем один раз
    return _read(await attempt());
  }

  Future<http.Response> _send(
    String method,
    String path, {
    Object? body,
    Map<String, String> query = const {},
    Map<String, String> headers = const {},
    Duration timeout = _defaultTimeout,
  }) async {
    final url = Uri.parse('$baseUrl$path').replace(queryParameters: query.isEmpty ? null : query);
    final request = http.Request(method, url)..headers.addAll(headers);
    if (body != null) {
      request.headers['Content-Type'] = 'application/json; charset=utf-8';
      request.body = jsonEncode(body);
    }
    try {
      return await _http.send(request).then(http.Response.fromStream).timeout(timeout);
    } on TimeoutException {
      throw const ApiError.offline();
    } on http.ClientException {
      throw const ApiError.offline();
    } on IOException {
      throw const ApiError.offline();
    }
  }

  static Json _read(http.Response response) {
    final text = utf8.decode(response.bodyBytes, allowMalformed: true);
    Json body = {};
    try {
      if (jsonDecode(text) case final Json json) body = json;
    } on FormatException {
      // Не JSON: вход и регистрация отвечают на ошибку простым текстом.
    }
    if (response.statusCode >= 200 && response.statusCode < 300) return body;
    throw ApiError(
      response.statusCode,
      body['error'] as String? ?? 'http_${response.statusCode}',
      body['detail'] as String? ??
          _plainErrors[text.trim()] ??
          _errorsByStatus[response.statusCode] ??
          'Сервер не ответил как надо. Попробуйте ещё раз.',
      body: body,
    );
  }

  static const _defaultTimeout = Duration(seconds: 30);
  static final _refreshCookie = RegExp('refresh_token=([^;]+)');

  static const _errorsByStatus = {
    401: 'Войдите в аккаунт.',
    413: 'Текст слишком длинный.',
    429: 'Слишком много попыток. Подождите минуту.',
    502: 'Сервер перезапускается. Попробуйте через минуту.',
    503: 'Сервер временно недоступен.',
    504: 'Сервер не успел ответить. Попробуйте ещё раз.',
  };

  static const _plainErrors = {
    'invalid credentials': 'Неверная почта или пароль.',
    'email already exists': 'Аккаунт с такой почтой уже есть. Войдите в него.',
    'invalid email': 'Проверьте адрес почты.',
    'password must contain at least 8 characters': 'Пароль должен быть не короче 8 символов.',
    'display name must be at least 2 characters': 'Имя должно быть не короче 2 символов.',
    'display name must be at most 80 characters': 'Имя должно быть не длиннее 80 символов.',
  };
}
