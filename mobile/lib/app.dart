import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import 'app_scope.dart';
import 'core/messages.dart';
import 'design/app_theme.dart';
import 'design/brand.dart';
import 'design/fabric.dart';
import 'design/fabric_background.dart';
import 'features/home/home_screen.dart';
import 'features/session/session_store.dart';
import 'features/session/sign_in_screen.dart';

/// Корень приложения: тема выбранной ткани и решение, что показать — вход или дела.
class App extends StatelessWidget {
  const App({super.key, required this.services});

  final AppServices services;

  @override
  Widget build(BuildContext context) => AppScope(
    services: services,
    child: ValueListenableBuilder<Fabric>(
      valueListenable: services.fabric,
      builder: (context, fabric, home) => AnnotatedRegion<SystemUiOverlayStyle>(
        value: _systemBars(fabric),
        child: MaterialApp(
          title: 'Карманный секретарь',
          debugShowCheckedModeBanner: false,
          scaffoldMessengerKey: messengerKey,
          theme: buildTheme(fabric),
          locale: const Locale('ru'),
          supportedLocales: const [Locale('ru')],
          localizationsDelegates: GlobalMaterialLocalizations.delegates,
          home: home,
        ),
      ),
      child: ListenableBuilder(
        listenable: services.session,
        builder: (context, _) => switch (services.session.status) {
          SessionStatus.signedIn => const HomeScreen(),
          SessionStatus.guest => const SignInScreen(),
          SessionStatus.restoring => const _Opening(),
          SessionStatus.offline => _Opening(onRetry: services.session.restore),
        },
      ),
    ),
  );
}

/// Полосы системы прозрачны: ткань доходит до самых краёв экрана. Карман внизу тёмный на любой ткани.
SystemUiOverlayStyle _systemBars(Fabric fabric) => SystemUiOverlayStyle(
  statusBarColor: Colors.transparent,
  statusBarIconBrightness: fabric.isLight ? Brightness.dark : Brightness.light, // Android
  statusBarBrightness: fabric.isLight ? Brightness.light : Brightness.dark, // iPhone
  systemStatusBarContrastEnforced: false,
  systemNavigationBarColor: Colors.transparent,
  systemNavigationBarIconBrightness: Brightness.light,
  systemNavigationBarContrastEnforced: false,
);

/// Пока вход проверяется — ткань с логотипом. Нет связи — предлагаем повторить.
class _Opening extends StatelessWidget {
  const _Opening({this.onRetry});

  final VoidCallback? onRetry;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    return Scaffold(
      body: FabricBackground(
        child: Center(
          child: Column(
            mainAxisSize: MainAxisSize.min,
            spacing: 20,
            children: [
              const Brand(),
              if (onRetry != null) ...[
                Text('Сервер не отвечает. Проверьте интернет.', style: TextStyle(color: fabric.ink2)),
                FilledButton(
                  onPressed: onRetry,
                  style: FilledButton.styleFrom(backgroundColor: fabric.action, foregroundColor: fabric.onAccent),
                  child: const Text('Повторить'),
                ),
              ],
            ],
          ),
        ),
      ),
    );
  }
}
