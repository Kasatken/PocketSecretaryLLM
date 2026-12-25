import 'dart:async';

import 'package:flutter/foundation.dart';

/// Текущее время с точностью до минуты.
///
/// Экраны слушают его, чтобы полоска «сейчас» двигалась сама. Чаще раза в минуту перерисовывать нечего,
/// поэтому часы просыпаются ровно на смене минуты. Запускает и останавливает их HomeScreen:
/// на экране входа и в свёрнутом приложении они стоят.
class MinuteClock extends ValueNotifier<DateTime> {
  MinuteClock({DateTime Function() now = DateTime.now}) : _now = now, super(now());

  final DateTime Function() _now;
  Timer? _timer;

  void start() {
    value = _now();
    _timer?.cancel();
    _timer = Timer(Duration(seconds: 60 - value.second), start);
  }

  void stop() {
    _timer?.cancel();
    _timer = null;
  }

  bool get isRunning => _timer != null;

  @override
  void dispose() {
    stop();
    super.dispose();
  }
}
