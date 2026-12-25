/// Даты и русские подписи к ним. Неделя начинается с понедельника.
///
/// Сутки прибавляем через конструктор DateTime, а не через Duration(days: 1):
/// в день перевода часов они длятся 23 или 25 часов.
library;

DateTime startOfDay(DateTime d) => DateTime(d.year, d.month, d.day);

DateTime addDays(DateTime d, int days) => DateTime(d.year, d.month, d.day + days, d.hour, d.minute);

DateTime startOfWeek(DateTime d) => DateTime(d.year, d.month, d.day - (d.weekday - 1));

/// Момент дня по минутам от полуночи: 90 → 01:30.
DateTime atMinute(DateTime day, int minute) => DateTime(day.year, day.month, day.day, 0, minute);

int minutesOf(DateTime d) => d.hour * 60 + d.minute;

/// Сколько календарных дней от [from] до [to].
int daysBetween(DateTime from, DateTime to) {
  final a = DateTime.utc(from.year, from.month, from.day);
  final b = DateTime.utc(to.year, to.month, to.day);
  return b.difference(a).inDays;
}

bool isSameDay(DateTime a, DateTime b) => a.year == b.year && a.month == b.month && a.day == b.day;

// ─── Формат сервера ────────────────────────────────────────────────────────

/// «2026-12-25» — так дни записаны в API.
String dayKey(DateTime d) => '${d.year}-${_twoDigits(d.month)}-${_twoDigits(d.day)}';

DateTime dayFromKey(String key) {
  final [year, month, day] = key.split('-').map(int.parse).toList();
  return DateTime(year, month, day);
}

/// «15:30» → 930.
int minutesFromClock(String clock) {
  final [hours, minutes] = clock.split(':').map(int.parse).toList();
  return hours * 60 + minutes;
}

// ─── Подписи ───────────────────────────────────────────────────────────────

const _weekdays = ['понедельник', 'вторник', 'среда', 'четверг', 'пятница', 'суббота', 'воскресенье'];
const _weekdaysShort = ['пн', 'вт', 'ср', 'чт', 'пт', 'сб', 'вс'];
const _ofWeekday = ['понедельника', 'вторника', 'среды', 'четверга', 'пятницы', 'субботы', 'воскресенья'];
const _months = [
  'январь',
  'февраль',
  'март',
  'апрель',
  'май',
  'июнь',
  'июль',
  'август',
  'сентябрь',
  'октябрь',
  'ноябрь',
  'декабрь',
];
const _ofMonth = [
  'января',
  'февраля',
  'марта',
  'апреля',
  'мая',
  'июня',
  'июля',
  'августа',
  'сентября',
  'октября',
  'ноября',
  'декабря',
];

/// «пятница»
String weekdayName(DateTime d) => _weekdays[d.weekday - 1];

/// «пт»
String weekdayShort(DateTime d) => _weekdaysShort[d.weekday - 1];

/// «25 декабря»
String dayMonth(DateTime d) => '${d.day} ${_ofMonth[d.month - 1]}';

/// «Декабрь 2026»
String monthTitle(DateTime d) => '${capitalize(_months[d.month - 1])} ${d.year}';

/// «15:30»
String clock(DateTime d) => clockOfMinutes(minutesOf(d));

String clockOfMinutes(int minutes) => '${_twoDigits(minutes ~/ 60 % 24)}:${_twoDigits(minutes % 60)}';

/// «сегодня», «завтра», «ср, 30 декабря» (ближайшая неделя) или «3 января».
///
/// Число при дне недели обязательно: человек сказал «30 декабря» и должен увидеть, что поняли именно его.
String relativeDay(DateTime d, DateTime now) {
  return switch (daysBetween(now, d)) {
    -1 => 'вчера',
    0 => 'сегодня',
    1 => 'завтра',
    2 => 'послезавтра',
    > 2 && < 7 => '${weekdayShort(d)}, ${dayMonth(d)}',
    _ => dayMonth(d),
  };
}

/// Для «до …»: «сегодня», «завтра», «среды, 30 декабря», «3 января».
String untilDay(DateTime d, DateTime now) {
  final days = daysBetween(now, d);
  return days > 2 && days < 7 ? '${_ofWeekday[d.weekday - 1]}, ${dayMonth(d)}' : relativeDay(d, now);
}

/// «1 ч 30 мин», «45 мин»
String durationText(int minutes) {
  final hours = minutes ~/ 60;
  final rest = minutes % 60;
  if (hours == 0) return '$rest мин';
  return rest == 0 ? '$hours ч' : '$hours ч $rest мин';
}

/// plural(5, 'дело', 'дела', 'дел') → «5 дел»
String plural(int n, String one, String few, String many) {
  final lastTwo = n.abs() % 100;
  final last = n.abs() % 10;
  if (lastTwo >= 11 && lastTwo <= 14) return '$n $many';
  if (last == 1) return '$n $one';
  if (last >= 2 && last <= 4) return '$n $few';
  return '$n $many';
}

String capitalize(String s) => s.isEmpty ? s : s[0].toUpperCase() + s.substring(1);

/// Обрезает длинное название для уведомлений: «Созвон с заказчиком по ред…».
String shorten(String title, [int max = 40]) =>
    title.length > max ? '${title.substring(0, max - 1).trimRight()}…' : title;

String _twoDigits(int n) => n.toString().padLeft(2, '0');
