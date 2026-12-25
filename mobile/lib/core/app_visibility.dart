import 'dart:async';

import 'package:flutter/widgets.dart';

/// Ждёт, пока приложение снова окажется на экране. Если оно и так видно, не ждёт.
///
/// Нужно всему, что спрашивает сервер в цикле: свёрнутое приложение не должно держать связь и тратить батарею.
Future<void> untilAppIsVisible() {
  final state = WidgetsBinding.instance.lifecycleState;
  final isHidden = state == AppLifecycleState.hidden || state == AppLifecycleState.paused;
  if (!isHidden) return Future.value();

  final shown = Completer<void>();
  late final AppLifecycleListener listener;
  listener = AppLifecycleListener(
    onShow: () {
      listener.dispose();
      shown.complete();
    },
  );
  return shown.future;
}
