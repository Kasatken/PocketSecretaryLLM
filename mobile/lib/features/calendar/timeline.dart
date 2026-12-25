import '../../core/dates.dart';
import '../../models/calendar_event.dart';

/// Строка дня: дело, свободное окно или отметка «сейчас».
sealed class DayRow {
  const DayRow();
}

enum EventState { done, missed, current, upcoming }

class EventRow extends DayRow {
  const EventRow(this.event, this.state);

  final CalendarEvent event;
  final EventState state;
}

class FreeRow extends DayRow {
  const FreeRow(this.from, this.to);

  final DateTime from;
  final DateTime to;

  int get minutes => to.difference(from).inMinutes;
}

class NowRow extends DayRow {
  const NowRow();
}

/// День, разложенный по строкам. Чистая логика без виджетов — поэтому её легко проверить тестом.
class Timeline {
  const Timeline._({
    required this.allDay,
    required this.done,
    required this.rows,
    this.leftCount = 0,
    this.freeMinutes = 0,
    this.next,
  });

  /// Собирает день [day] из его дел, упорядоченных по времени.
  factory Timeline.of(List<CalendarEvent> events, {required DateTime day, required DateTime now}) =>
      isSameDay(day, now) ? _today(events, now) : _otherDay(events, now);

  final List<CalendarEvent> allDay;

  /// Сделанное сегодня: оно уже в кармане, а не в списке.
  final List<CalendarEvent> done;
  final List<DayRow> rows;

  /// Сколько дел ещё впереди, без перерывов.
  final int leftCount;

  /// Сколько свободных минут осталось до конца дня.
  final int freeMinutes;

  /// Ближайшее дело, которое ещё не началось. null, если какое-то уже идёт.
  final CalendarEvent? next;

  bool get hasEvents => rows.any((row) => row is EventRow);

  /// После этого часа свободное время уже не предлагаем.
  static const dayEndHour = 22;

  /// Окна короче получаса не показываем: в них всё равно ничего не поставить.
  static const _shortestFree = Duration(minutes: 30);

  static Timeline _today(List<CalendarEvent> events, DateTime now) {
    final rows = <DayRow>[];
    var isNowShown = false;
    var freeMinutes = 0;
    // До какого момента время занято. Свободное считаем только впереди.
    var busyUntil = _roundUpToQuarter(now);

    void showNow() {
      if (!isNowShown) rows.add(const NowRow());
      isNowShown = true;
    }

    void showFree(DateTime until) {
      final free = until.difference(busyUntil);
      if (free <= Duration.zero) return;
      freeMinutes += free.inMinutes;
      if (free >= _shortestFree) rows.add(FreeRow(busyUntil, until));
    }

    final timed = events.where((event) => !event.isAllDay);
    for (final event in timed) {
      final isOver = !event.end.isAfter(now);
      if (isOver) {
        // Прошедшие перерывы никого не интересуют, а сделанное уже в кармане.
        if (!event.isDone && !event.isBreak) rows.add(EventRow(event, EventState.missed));
        continue;
      }
      final isStarted = !event.start.isAfter(now);
      if (!isStarted) {
        showNow();
        showFree(event.start);
      }
      // Время сделанного раньше срока в календаре всё ещё занято, но самой карточки в дне уже нет.
      if (!event.isDone) rows.add(EventRow(event, isStarted ? EventState.current : EventState.upcoming));
      if (event.end.isAfter(busyUntil)) busyUntil = event.end;
    }
    showNow();
    showFree(DateTime(now.year, now.month, now.day, dayEndHour));

    final ahead = timed.where((event) => !event.isDone && !event.isBreak && event.end.isAfter(now)).toList();
    return Timeline._(
      allDay: events.where((event) => event.isAllDay).toList(),
      done: timed.where((event) => event.isDone && !event.isBreak).toList(),
      rows: rows,
      leftCount: ahead.length,
      freeMinutes: freeMinutes,
      next: ahead.isEmpty || !ahead.first.start.isAfter(now) ? null : ahead.first,
    );
  }

  /// Прошлый или будущий день: просто дела по порядку.
  static Timeline _otherDay(List<CalendarEvent> events, DateTime now) {
    EventState stateOf(CalendarEvent event) {
      if (event.isDone) return EventState.done;
      return event.end.isAfter(now) ? EventState.upcoming : EventState.missed;
    }

    return Timeline._(
      allDay: events.where((event) => event.isAllDay).toList(),
      done: const [],
      rows: [
        for (final event in events)
          if (!event.isAllDay) EventRow(event, stateOf(event)),
      ],
    );
  }

  static DateTime _roundUpToQuarter(DateTime d) => atMinute(d, (minutesOf(d) / 15).ceil() * 15);
}
