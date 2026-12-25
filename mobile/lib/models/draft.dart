import '../core/dates.dart';

/// Дело, как сервер понял его из фразы. Любое поле можно поправить и отправить обратно.
///
/// Дни и время хранятся строками из API («2026-12-26», «15:00»): черновик возвращается на сервер в том же виде.
class Draft {
  const Draft({
    required this.title,
    this.date,
    this.until,
    this.isFlexible = false,
    this.isDayGuess = false,
    this.time,
    this.after,
    this.deadline,
    this.duration,
    this.guess,
    this.part,
    this.isAllDay = false,
    this.isImportant = false,
    this.followsPrevious = false,
    this.colorId,
  });

  factory Draft.fromJson(Map<String, dynamic> json) => Draft(
    title: json['title'] as String? ?? '',
    date: json['date'] as String?,
    until: json['until'] as String?,
    isFlexible: json['flexible'] == true,
    isDayGuess: json['day_guess'] == true,
    time: json['time'] as String?,
    after: json['after'] as String?,
    deadline: json['deadline'] as String?,
    duration: json['duration'] as int?,
    guess: json['guess'] as int?,
    part: json['part'] as String?,
    isAllDay: json['all_day'] == true,
    isImportant: json['high'] == true,
    followsPrevious: json['follows'] == true,
    colorId: json['color_id'] as String?,
  );

  final String title;
  final String? date;

  /// «до пятницы»
  final String? until;

  /// «на следующей неделе»: день можно двигать вперёд.
  final bool isFlexible;

  /// День не назван, [date] — догадка сервера.
  final bool isDayGuess;
  final String? time;

  /// «после 18:00»
  final String? after;

  /// «до 18:00»
  final String? deadline;

  /// Минуты, если человек их назвал.
  final int? duration;

  /// Прикидка длительности, если не назвал.
  final int? guess;

  /// Часть дня: morning, lunch, day, afternoon, evening, late, night.
  final String? part;
  final bool isAllDay;
  final bool isImportant;
  final bool followsPrevious;
  final String? colorId;

  int get minutes => duration ?? guess ?? 60;

  /// Назвал ли человек день и время сам. Остальное — догадки, на экране они обведены пунктиром.
  bool get isDayKnown => until != null || (date != null && !isDayGuess);
  bool get isTimeKnown => time != null || part != null || deadline != null || after != null || isAllDay;

  Map<String, dynamic> toJson() => {
    'title': title,
    'date': ?date,
    'until': ?until,
    if (isFlexible) 'flexible': true,
    if (isDayGuess) 'day_guess': true,
    'time': ?time,
    'after': ?after,
    'deadline': ?deadline,
    'duration': ?duration,
    'guess': ?guess,
    'part': ?part,
    if (isAllDay) 'all_day': true,
    if (isImportant) 'high': true,
    if (followsPrevious) 'follows': true,
    'color_id': ?colorId,
  };

  // ─── Правки человека ───

  /// Выбранный день отменяет все прежние догадки о дне.
  Draft withDay(String day) => _copy(date: day, until: null, isFlexible: false, isDayGuess: false);

  /// Выбранное время отменяет «вечером», «после 18:00» и «весь день».
  Draft withTime(String clock) => _copy(time: clock, part: null, after: null, deadline: null, isAllDay: false);

  Draft withDuration(int minutes) => _copy(duration: minutes);

  /// Копия, в которой названные поля заменены. Метка [_same] отличает «не трогать» от «стереть» (null).
  Draft _copy({
    Object? date = _same,
    Object? until = _same,
    bool? isFlexible,
    bool? isDayGuess,
    Object? time = _same,
    Object? part = _same,
    Object? after = _same,
    Object? deadline = _same,
    int? duration,
    bool? isAllDay,
  }) => Draft(
    title: title,
    date: identical(date, _same) ? this.date : date as String?,
    until: identical(until, _same) ? this.until : until as String?,
    isFlexible: isFlexible ?? this.isFlexible,
    isDayGuess: isDayGuess ?? this.isDayGuess,
    time: identical(time, _same) ? this.time : time as String?,
    after: identical(after, _same) ? this.after : after as String?,
    deadline: identical(deadline, _same) ? this.deadline : deadline as String?,
    duration: duration ?? this.duration,
    guess: guess,
    part: identical(part, _same) ? this.part : part as String?,
    isAllDay: isAllDay ?? this.isAllDay,
    isImportant: isImportant,
    followsPrevious: followsPrevious,
    colorId: colorId,
  );

  static const _same = Object();

  // ─── Подписи на бирках ───

  String dayLabel(DateTime now) {
    if (until case final until?) return 'до ${untilDay(dayFromKey(until), now)}';
    if (date case final date?) {
      final day = relativeDay(dayFromKey(date), now);
      return isFlexible ? '$day или позже' : day;
    }
    return 'ближайший день';
  }

  String get timeLabel {
    if (isAllDay) return 'весь день';
    if (time case final time?) return '$time–${clockOfMinutes(minutesFromClock(time) + minutes)}';
    if (deadline != null) return 'до $deadline';
    if (after != null) return 'после $after';
    return _partNames[part] ?? 'подберу время';
  }

  static const _partNames = {
    'morning': 'утром',
    'lunch': 'в обед',
    'day': 'днём',
    'afternoon': 'после обеда',
    'evening': 'вечером',
    'late': 'перед сном',
    'night': 'ночью',
  };
}
