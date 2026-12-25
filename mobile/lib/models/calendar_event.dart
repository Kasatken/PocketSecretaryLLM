import '../core/dates.dart';

/// Дело в календаре. Объект не меняется: правка — это новая копия (copyWith).
class CalendarEvent {
  const CalendarEvent({
    required this.id,
    required this.title,
    required this.start,
    required this.end,
    this.isAllDay = false,
    this.colorId = 0,
    this.isDone = false,
    this.isBreak = false,
  });

  factory CalendarEvent.fromJson(Map<String, dynamic> json) {
    final isAllDay = json['all_day'] as bool? ?? false;
    final rawTitle = json['title'] as String? ?? '';
    final isBreak = json['is_break'] == true || _coffeeCup.hasMatch(rawTitle);
    final title = isBreak ? rawTitle.replaceFirst(_coffeeCup, '') : rawTitle;
    final colorId = int.tryParse(json['color_id'] as String? ?? '') ?? 0;

    // Для события на весь день важны даты, а не моменты: полночь UTC в Москве — это 03:00.
    DateTime moment(String momentKey, String dayKeyName) {
      final day = json[dayKeyName] as String?;
      return isAllDay && day != null ? dayFromKey(day) : DateTime.parse(json[momentKey] as String).toLocal();
    }

    return CalendarEvent(
      id: json['id'] as String,
      title: title.isNotEmpty ? title : (isBreak ? 'Перерыв' : 'Без названия'),
      start: moment('start', 'day'),
      end: moment('end', 'end_day'),
      isAllDay: isAllDay,
      colorId: colorId >= 1 && colorId <= 11 ? colorId : 0,
      isDone: json['completed'] == true,
      isBreak: isBreak,
    );
  }

  final String id;
  final String title;
  final DateTime start;

  /// Не включается: дело «до 16:00» в 16:00 уже закончилось.
  final DateTime end;
  final bool isAllDay;

  /// Номер цвета в Google Календаре, от 1 до 11. Ноль — цвет не выбран.
  final int colorId;
  final bool isDone;
  final bool isBreak;

  int get minutes => end.difference(start).inMinutes;

  /// Касается ли событие этого дня. Закончилось ровно в полночь — следующий день не задет.
  bool isOn(DateTime day) => overlaps(startOfDay(day), addDays(startOfDay(day), 1));

  bool overlaps(DateTime from, DateTime to) => start.isBefore(to) && end.isAfter(from);

  CalendarEvent copyWith({String? title, DateTime? start, DateTime? end, int? colorId, bool? isDone}) => CalendarEvent(
    id: id,
    title: title ?? this.title,
    start: start ?? this.start,
    end: end ?? this.end,
    isAllDay: isAllDay,
    colorId: colorId ?? this.colorId,
    isDone: isDone ?? this.isDone,
    isBreak: isBreak,
  );

  /// Сначала дела на весь день, затем по времени; при равенстве длинные раньше.
  static int byTime(CalendarEvent a, CalendarEvent b) {
    if (a.isAllDay != b.isAllDay) return a.isAllDay ? -1 : 1;
    final byStart = a.start.compareTo(b.start);
    if (byStart != 0) return byStart;
    final byEnd = b.end.compareTo(a.end);
    return byEnd != 0 ? byEnd : a.id.compareTo(b.id);
  }

  static final _coffeeCup = RegExp(r'^\s*☕\uFE0F?\s*');
}
