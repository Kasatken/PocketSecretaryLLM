import 'package:flutter/foundation.dart';

import '../../core/dates.dart';

enum HomeTab { today, calendar, profile }

/// Какой раздел открыт и какой день выбран в календаре.
class HomeNavigation extends ChangeNotifier {
  HomeTab tab = HomeTab.today;
  DateTime calendarDay = startOfDay(DateTime.now());

  /// Достали ли сделанное сегодня из кармана посмотреть.
  bool isDoneShown = false;

  void openTab(HomeTab next) {
    if (tab == next) return;
    tab = next;
    isDoneShown = false;
    notifyListeners();
  }

  void toggleDone() {
    isDoneShown = !isDoneShown;
    notifyListeners();
  }

  void selectDay(DateTime day) {
    calendarDay = startOfDay(day);
    notifyListeners();
  }

  /// Показывает день там, где человек его ждёт: сегодняшний — на «Сегодня», остальные — в календаре.
  void showDay(DateTime day) {
    tab = isSameDay(day, DateTime.now()) ? HomeTab.today : HomeTab.calendar;
    selectDay(day);
  }
}
