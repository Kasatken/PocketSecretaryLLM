import '../core/dates.dart';

/// Маленькая замена серверному разбору фраз — только для демо и тестов.
///
/// Понимает «сегодня / завтра / послезавтра», «в пятницу», «в 15», «с 10 до 12», «вечером», «на полчаса», «на 2 часа».
/// Настоящий разбор живёт на сервере, в пакете backend/quickadd, и умеет намного больше.
Map<String, dynamic> parseDemoPhrase(String text, DateTime now) {
  final spans = <Map<String, dynamic>>[];

  RegExpMatch? take(RegExp pattern, String kind) {
    final match = pattern.firstMatch(text);
    if (match != null) spans.add({'from': match.start, 'to': match.end, 'kind': kind});
    return match;
  }

  RegExp phrase(String source) => RegExp(source, caseSensitive: false);
  final day = take(phrase('сегодня|послезавтра|завтра|во? (${_weekdays.join('|')})'), 'date');
  final range = take(phrase(r'с (\d{1,2}) до (\d{1,2})'), 'time');
  final time = range ?? take(phrase(r'(?<=^|\s)в (\d{1,2})(?::(\d{2}))?(?=\s|$)'), 'time');
  final length = take(phrase(r'на (полчаса|час|(\d+) (мин|час)[а-я]*)'), 'duration');
  final part = take(phrase('утром|днём|вечером'), 'part');
  spans.sort((a, b) => (a['from'] as int).compareTo(b['from'] as int));

  final title = _withoutSpans(text, spans);
  final weekday = _weekdays.indexOf(day?.group(1)?.toLowerCase() ?? '') + 1;
  final daysAhead = switch (day?.group(0)?.toLowerCase()) {
    'завтра' => 1,
    'послезавтра' => 2,
    _ => weekday == 0 ? 0 : (weekday - now.weekday) % 7,
  };
  final startHour = time == null ? 0 : int.parse(time.group(1)!);
  final startMinute = range != null ? 0 : int.parse(time?.group(2) ?? '0');
  return {
    'ready': title.isNotEmpty,
    'reason': title.isEmpty ? 'no_title' : '',
    'spans': spans,
    'tasks': [
      if (title.isNotEmpty)
        {
          'title': capitalize(title),
          'date': dayKey(addDays(now, daysAhead)),
          if (day == null) 'day_guess': true,
          if (time != null) 'time': clockOfMinutes(startHour * 60 + startMinute),
          'part': ?_parts[part?.group(0)?.toLowerCase()],
          if (range != null)
            'duration': (int.parse(range.group(2)!) - startHour) * 60
          else if (length != null)
            'duration': _minutesOf(length)
          else
            'guess': 60,
        },
    ],
  };
}

const _weekdays = ['понедельник', 'вторник', 'среду', 'четверг', 'пятницу', 'субботу', 'воскресенье'];
const _parts = {'утром': 'morning', 'днём': 'day', 'вечером': 'evening'};

String _withoutSpans(String text, List<Map<String, dynamic>> spans) {
  var rest = text;
  for (final span in spans.reversed) {
    rest = rest.replaceRange(span['from'] as int, span['to'] as int, ' ');
  }
  return rest.replaceAll(RegExp(r'\s+'), ' ').trim();
}

int _minutesOf(RegExpMatch length) => switch (length.group(1)!.toLowerCase()) {
  'полчаса' => 30,
  'час' => 60,
  _ => int.parse(length.group(2)!) * (length.group(3)!.toLowerCase() == 'мин' ? 1 : 60),
};
