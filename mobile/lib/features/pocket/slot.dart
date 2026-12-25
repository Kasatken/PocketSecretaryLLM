import '../../core/dates.dart';
import '../../models/draft.dart';

/// Заготовка из календаря: нажали на свободный час — день и время уже известны.
class Slot {
  const Slot({required this.date, this.time, this.minutes});

  /// «2026-12-26»
  final String date;

  /// «15:00»
  final String? time;

  /// Сколько минут свободно.
  final int? minutes;

  String label(DateTime now) {
    final day = relativeDay(dayFromKey(date), now);
    return time == null ? day : '$day, $time';
  }

  /// Дополняет дело заготовкой. Сказанное словами важнее: «ужин завтра» останется завтрашним.
  Draft applyTo(Draft draft) {
    if (draft.isDayKnown) return draft;
    var result = draft.withDay(date);
    if (time != null && !draft.isTimeKnown) {
      result = result.withTime(time!);
      // Окно короче дела — берём столько, сколько есть.
      if (draft.duration == null && minutes != null && minutes! < draft.minutes) {
        result = result.withDuration(minutes!);
      }
    }
    return result;
  }
}
