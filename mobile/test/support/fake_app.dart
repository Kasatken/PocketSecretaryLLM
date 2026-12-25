import 'dart:convert';

import 'package:http/http.dart' as http;
import 'package:pocketsecret/api/api_client.dart';
import 'package:pocketsecret/app_scope.dart';
import 'package:pocketsecret/core/device_storage.dart';
import 'package:pocketsecret/demo/demo_server.dart';
import 'package:pocketsecret/features/profile/fabric_store.dart';

/// Приложение целиком, но с сервером и хранилищем в памяти.
class FakeApp {
  FakeApp._(this.server, this.storage, this.services);

  final DemoServer server;
  final MemoryDeviceStorage storage;
  final AppServices services;

  static Future<FakeApp> create({bool isSignedIn = true}) async {
    final server = DemoServer();
    final storage = MemoryDeviceStorage({if (isSignedIn) ApiClient.refreshTokenKey: 'saved'});
    final services = AppServices(
      apiUrl: 'https://test.invalid/api',
      httpClient: server,
      storage: storage,
      timezone: 'Europe/Moscow',
      fabric: await FabricStore.load(storage),
    );
    await services.session.restore();
    return FakeApp._(server, storage, services);
  }

  /// Часы просыпаются каждую минуту: без остановки тест не закончится.
  void dispose() => services.clock.stop();
}

/// Ответ, как у настоящего сервера: UTF-8 без указания кодировки.
http.Response jsonResponse(Object body, [int status = 200]) =>
    http.Response.bytes(utf8.encode(jsonEncode(body)), status);
