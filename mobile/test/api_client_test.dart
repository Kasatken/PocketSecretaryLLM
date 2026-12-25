import 'dart:async';
import 'dart:convert';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:http/testing.dart';
import 'package:pocketsecret/api/api_client.dart';
import 'package:pocketsecret/api/api_error.dart';
import 'package:pocketsecret/core/device_storage.dart';

const _session = '{"access_token":"fresh","user":{"id":1}}';

void main() {
  late MemoryDeviceStorage storage;
  late List<String> log;
  late int endedCount;

  setUp(() {
    storage = MemoryDeviceStorage({ApiClient.refreshTokenKey: 'saved'});
    log = [];
    endedCount = 0;
  });

  ApiClient client(FutureOr<http.Response> Function(http.Request) answer) => ApiClient(
    baseUrl: 'https://test.invalid/api',
    storage: storage,
    http: MockClient((request) async {
      log.add('${request.method} ${request.url.path}');
      return answer(request);
    }),
  )..onSessionEnded = () => endedCount++;

  http.Response session({String cookie = 'refresh_token=next; Path=/; HttpOnly'}) =>
      http.Response(_session, 200, headers: {'set-cookie': cookie});

  test('много запросов сразу — одно обновление токена на всех', () async {
    final api = client((request) async {
      if (request.url.path.endsWith('/refresh')) {
        expect(request.headers['Cookie'], 'refresh_token=saved');
        await Future<void>.delayed(const Duration(milliseconds: 10));
        return session();
      }
      expect(request.headers['Authorization'], 'Bearer fresh');
      return http.Response('{}', 200);
    });
    await Future.wait([api.get('/a'), api.get('/b'), api.get('/c')]);
    expect(log.where((line) => line.endsWith('/refresh')), hasLength(1));
    expect(storage.values[ApiClient.refreshTokenKey], 'next');
  });

  test('истёкший токен обновляется, и запрос повторяется один раз', () async {
    var isExpired = true;
    final api = client((request) {
      if (request.url.path.endsWith('/refresh')) return session();
      if (!isExpired) return http.Response('{"ok":true}', 200);
      isExpired = false;
      return http.Response('invalid token', 401);
    });
    expect(await api.get('/auth/me'), {'ok': true});
    expect(log, ['POST /api/auth/refresh', 'GET /api/auth/me', 'POST /api/auth/refresh', 'GET /api/auth/me']);
  });

  test('отказ в продлении завершает сессию', () async {
    final api = client((_) => http.Response('invalid refresh token', 401));
    await expectLater(api.get('/auth/me'), throwsA(isA<ApiError>()));
    expect(endedCount, 1);
    expect(storage.values, isEmpty);
  });

  test('без связи человек остаётся в аккаунте', () async {
    final api = client((_) => throw http.ClientException('нет сети'));
    await expectLater(api.get('/auth/me'), throwsA(isA<ApiError>().having((e) => e.code, 'code', 'offline')));
    expect(endedCount, 0);
    expect(storage.values[ApiClient.refreshTokenKey], 'saved');
  });

  test('вышли, пока продлевался вход: токен не возвращается', () async {
    final answer = Completer<http.Response>();
    final api = client((_) => answer.future);
    final refresh = expectLater(api.refresh(), throwsA(isA<ApiError>()));
    await Future<void>.delayed(Duration.zero);
    await api.signOut();
    answer.complete(session());
    await refresh;
    expect(storage.values, isEmpty);
  });

  test('ошибки приходят готовыми фразами — и из JSON, и из простого текста', () async {
    Future<String> messageFor(http.Response response) async {
      try {
        await client((_) => response).signIn('/auth/login', {});
      } on ApiError catch (error) {
        return error.message;
      }
      return 'ошибки не было';
    }

    expect(await messageFor(http.Response('invalid credentials\n', 401)), 'Неверная почта или пароль.');
    expect(await messageFor(http.Response('<html>', 502)), 'Сервер перезапускается. Попробуйте через минуту.');
    // Сервер не указывает кодировку: русский текст обязан читаться как UTF-8.
    final json = http.Response.bytes(utf8.encode('{"error":"x","detail":"Готовая фраза."}'), 400);
    expect(await messageFor(json), 'Готовая фраза.');
  });
}
