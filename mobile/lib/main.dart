import 'package:flutter/services.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_timezone/flutter_timezone.dart';
import 'package:http/http.dart' as http;

import 'app.dart';
import 'app_scope.dart';
import 'config.dart';
import 'core/device_storage.dart';
import 'features/profile/fabric_store.dart';

/// Обычный запуск: настоящий сервер. Запуск с вымышленными данными — main_demo.dart.
Future<void> main() async {
  WidgetsFlutterBinding.ensureInitialized();
  await SystemChrome.setEnabledSystemUIMode(SystemUiMode.edgeToEdge);
  final storage = SecureDeviceStorage();
  final (fabric, timezone) = await (FabricStore.load(storage), FlutterTimezone.getLocalTimezone()).wait;

  final services = AppServices(
    apiUrl: apiUrl,
    httpClient: http.Client(),
    storage: storage,
    timezone: timezone.identifier,
    fabric: fabric,
  );
  runApp(App(services: services));
  await services.session.restore();
}
