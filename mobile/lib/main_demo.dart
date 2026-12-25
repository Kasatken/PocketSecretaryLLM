import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';

import 'api/api_client.dart';
import 'app.dart';
import 'app_scope.dart';
import 'core/device_storage.dart';
import 'demo/demo_server.dart';
import 'features/profile/fabric_store.dart';

/// Демо без сервера и аккаунта, всё живёт в памяти: `flutter run -t lib/main_demo.dart`.
Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  final storage = MemoryDeviceStorage({ApiClient.refreshTokenKey: 'demo'});
  final services = AppServices(
    apiUrl: 'https://demo.invalid/api',
    httpClient: DemoServer.withSampleDay(),
    storage: storage,
    timezone: 'Europe/Moscow',
    fabric: await FabricStore.load(storage),
  );
  runApp(App(services: services));
  await services.session.restore();
}
