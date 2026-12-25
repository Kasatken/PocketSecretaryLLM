import 'package:flutter/widgets.dart';
import 'package:http/http.dart' as http;

import 'api/api_client.dart';
import 'core/device_storage.dart';
import 'core/minute_clock.dart';
import 'features/calendar/calendar_store.dart';
import 'features/home/home_navigation.dart';
import 'features/pocket/capture_api.dart';
import 'features/pocket/pocket_controller.dart';
import 'features/profile/fabric_store.dart';
import 'features/session/session_store.dart';

/// Всё, что живёт дольше одного экрана. Создаётся один раз при запуске.
class AppServices {
  AppServices({
    required String apiUrl,
    required http.Client httpClient,
    required DeviceStorage storage,
    required this.timezone,
    required this.fabric,
  }) {
    final api = ApiClient(baseUrl: apiUrl, http: httpClient, storage: storage);
    session = SessionStore(api);
    calendar = CalendarStore(api: api, session: session, timezone: timezone);
    pocket = PocketController(
      api: CaptureApi(api, timezone: timezone),
      calendar: calendar,
      session: session,
      navigation: navigation,
    );
    session.addListener(_forgetPreviousUser);
  }

  /// Часовой пояс телефона, например «Europe/Moscow».
  final String timezone;
  final FabricStore fabric;
  final navigation = HomeNavigation();
  final clock = MinuteClock();
  late final SessionStore session;
  late final CalendarStore calendar;
  late final PocketController pocket;

  /// Выход: сначала доводим до конца отложенные удаления, потом забываем вход.
  Future<void> signOut() async {
    await calendar.flushDeletes();
    await session.signOut();
  }

  /// Вход закончился — чужие дела не должны достаться следующему человеку.
  void _forgetPreviousUser() {
    if (session.status != SessionStatus.guest) return;
    calendar.clear();
    pocket.clear();
    navigation.openTab(HomeTab.today);
  }
}

/// Раздаёт [AppServices] всем виджетам: `context.services.calendar`.
class AppScope extends InheritedWidget {
  const AppScope({super.key, required this.services, required super.child});

  final AppServices services;

  @override
  bool updateShouldNotify(AppScope old) => services != old.services;
}

extension AppScopeOfContext on BuildContext {
  AppServices get services => dependOnInheritedWidgetOfExactType<AppScope>()!.services;
}
