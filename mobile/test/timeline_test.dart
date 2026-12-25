import 'package:flutter_test/flutter_test.dart';
import 'package:pocketsecret/core/dates.dart';
import 'package:pocketsecret/features/calendar/timeline.dart';
import 'package:pocketsecret/models/calendar_event.dart';

void main() {
  final day = DateTime(2026, 12, 25);
  final now = atMinute(day, 12 * 60 + 5);

  CalendarEvent event(String title, String from, String to, {bool isDone = false, bool isBreak = false}) =>
      CalendarEvent(
        id: title,
        title: title,
        start: atMinute(day, minutesFromClock(from)),
        end: atMinute(day, minutesFromClock(to)),
        isDone: isDone,
        isBreak: isBreak,
      );

  /// День одной строкой: так видно и порядок, и состояния.
  List<String> rowsOf(List<CalendarEvent> events, {DateTime? on}) => [
    for (final row in Timeline.of(events, day: on ?? day, now: now).rows)
      switch (row) {
        EventRow(:final event, :final state) => '${event.title}: ${state.name}',
        FreeRow(:final from, :final to) => 'свободно ${clock(from)}–${clock(to)}',
        NowRow() => 'сейчас',
      },
  ];

  test('пропущенное, идущее, свободное время и предстоящее стоят по порядку', () {
    expect(
      rowsOf([event('Почта', '09:00', '10:00'), event('Макеты', '11:30', '13:00'), event('Созвон', '15:00', '16:00')]),
      [
        'Почта: missed',
        'Макеты: current',
        'сейчас',
        'свободно 13:00–15:00',
        'Созвон: upcoming',
        'свободно 16:00–22:00',
      ],
    );
  });

  test('сделанное уходит из списка в карман, но его время остаётся занятым', () {
    final events = [event('Пробежка', '08:00', '09:00', isDone: true), event('Обед', '12:30', '14:00', isDone: true)];
    expect(rowsOf(events), ['сейчас', 'свободно 14:00–22:00']);
    expect(Timeline.of(events, day: day, now: now).done, hasLength(2));
  });

  test('свободное время начинается с ближайшей четверти часа, а короткие окна не показываются', () {
    expect(rowsOf([event('Созвон', '12:40', '21:45')]), ['сейчас', 'Созвон: upcoming']);
    expect(rowsOf([]), ['сейчас', 'свободно 12:15–22:00']);
  });

  test('прошедший перерыв исчезает, предстоящий виден', () {
    expect(rowsOf([event('Кофе', '10:00', '10:15', isBreak: true), event('Чай', '12:15', '12:30', isBreak: true)]), [
      'сейчас',
      'Чай: upcoming',
      'свободно 12:30–22:00',
    ]);
  });

  test('пересекающиеся дела не дают отрицательных окон', () {
    expect(rowsOf([event('Долгое', '13:00', '18:00'), event('Внутри', '14:00', '15:00')]), [
      'сейчас',
      'свободно 12:15–13:00',
      'Долгое: upcoming',
      'Внутри: upcoming',
      'свободно 18:00–22:00',
    ]);
  });

  test('в другой день нет ни «сейчас», ни окон, а сделанное остаётся на месте', () {
    final tomorrow = addDays(day, 1);
    CalendarEvent shifted(CalendarEvent e, int days) =>
        e.copyWith(start: addDays(e.start, days), end: addDays(e.end, days));
    expect(rowsOf([shifted(event('Йога', '09:00', '10:00'), 1)], on: tomorrow), ['Йога: upcoming']);
    expect(
      rowsOf([
        shifted(event('Почта', '09:00', '10:00'), -1),
        shifted(event('Кино', '19:00', '21:00', isDone: true), -1),
      ], on: addDays(day, -1)),
      ['Почта: missed', 'Кино: done'],
    );
  });

  test('ближайшее дело не называется, пока идёт другое', () {
    final current = event('Макеты', '11:30', '13:00');
    final later = event('Созвон', '15:00', '16:00');
    expect(Timeline.of([current, later], day: day, now: now).next, isNull);
    expect(Timeline.of([later], day: day, now: now).next, later);
  });
}
