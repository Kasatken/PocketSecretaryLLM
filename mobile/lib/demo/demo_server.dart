import 'dart:async';
import 'dart:convert';

import 'package:http/http.dart' as http;

import '../api/api_client.dart' show Json;
import '../core/dates.dart';
import 'demo_parser.dart';

/// Вымышленный сервер в памяти: отвечает на те же запросы, что и настоящий, но никуда не ходит.
///
/// Нужен для демо-запуска и для тестов. В обычную сборку не попадает: main.dart на него не ссылается.
class DemoServer extends http.BaseClient {
  DemoServer({this._now = DateTime.now});

  /// Сервер с делами на сегодня, вчера и завтра.
  factory DemoServer.withSampleDay() => DemoServer().._addSampleDays();

  final DateTime Function() _now;
  final _events = <String, Json>{};
  var _nextId = 1;
  var _experience = 340;

  /// Запросы, которые пришли, — для проверок в тестах.
  final log = <String>[];

  /// Если задано, ответит вместо сервера: так тесты изображают сбои и медленную связь.
  FutureOr<http.Response?> Function(http.BaseRequest request)? intercept;

  @override
  Future<http.StreamedResponse> send(http.BaseRequest request) async {
    await Future<void>.delayed(Duration.zero);
    final path = request.url.path.replaceFirst('/api', '');
    log.add('${request.method} $path');
    final response = await intercept?.call(request) ?? _answer(request.method, path, request);
    return http.StreamedResponse(
      Stream.value(response.bodyBytes),
      response.statusCode,
      headers: response.headers,
      request: request,
    );
  }

  http.Response _answer(String method, String path, http.BaseRequest request) {
    final text = request is http.Request ? request.body : '';
    final body = text.isEmpty ? <String, dynamic>{} : jsonDecode(text) as Json;
    final segments = path.split('/').where((s) => s.isNotEmpty).map(Uri.decodeComponent).toList();
    return switch ((method, segments)) {
      ('POST', ['auth', 'login' || 'register' || 'refresh']) => _json(
        {'access_token': 'demo-access', 'user': _user},
        headers: {'set-cookie': 'refresh_token=demo-refresh; Path=/; HttpOnly'},
      ),
      ('POST', ['calendar', 'parse']) => _json(parseDemoPhrase(body['text'] as String, _now())),
      ('GET', ['calendar', 'events']) => _json({'linked': true, 'events': _events.values.toList()}),
      ('POST', ['calendar', 'events']) => _create(body),
      ('PATCH', ['calendar', 'events', final id]) => _update(id, body),
      ('DELETE', ['calendar', 'events', final id]) => _json({'ok': _events.remove(id) != null}),
      ('POST' || 'DELETE', ['calendar', 'events', final id, 'complete']) => _setDone(id, method == 'POST'),
      ('POST', ['calendar', 'smart-task']) => _error(503, 'demo', 'В демо нет ИИ: сложные фразы разбирает сервер.'),
      _ => _error(404, 'not_found', 'В демо этого нет.'),
    };
  }

  Json get _user => {
    'id': 1,
    'email': 'alina@example.com',
    'display_name': 'Алина',
    'experience_points': _experience,
    'level': _experience ~/ 100 + 1,
    'plan': 'free',
    'smart_tasks_today': {'used': 1, 'limit': 3},
  };

  http.Response _create(Json body) {
    final created = [for (final task in body['tasks'] as List) _place(task as Json)];
    return _json({
      'source': 'quick',
      'tasks': [
        for (final event in created) {'title': event['title'], 'event': event},
      ],
      'events': created,
    }, status: 201);
  }

  /// Время не названо — берём первое свободное: вечером — с шести, иначе с девяти утра.
  Json _place(Json task) {
    final day = task['date'] == null ? startOfDay(_now()) : dayFromKey(task['date'] as String);
    final minutes = task['duration'] as int? ?? task['guess'] as int? ?? 60;
    final time = task['time'] as String?;
    final start = time != null
        ? atMinute(day, minutesFromClock(time))
        : _firstFree(day, minutes, fromHour: task['part'] == 'evening' ? 18 : 9);
    return addEvent(
      task['title'] as String,
      start,
      minutes,
      colorId: task['color_id'] as String? ?? (task['high'] == true ? '11' : '5'),
    );
  }

  DateTime _firstFree(DateTime day, int minutes, {required int fromHour}) {
    for (var minute = fromHour * 60; minute + minutes <= 22 * 60; minute += 15) {
      final start = atMinute(day, minute);
      final end = start.add(Duration(minutes: minutes));
      if (start.isBefore(_now())) continue;
      final isBusy = _events.values.any(
        (e) => DateTime.parse(e['start'] as String).isBefore(end) && DateTime.parse(e['end'] as String).isAfter(start),
      );
      if (!isBusy) return start;
    }
    return atMinute(day, 21 * 60);
  }

  http.Response _update(String id, Json change) {
    final event = _events[id];
    if (event == null) return _error(404, 'not_found', 'Дела уже нет.');
    for (final key in ['title', 'start', 'end', 'color_id']) {
      if (change[key] != null) event[key] = change[key];
    }
    return _json({'event': event});
  }

  http.Response _setDone(String id, bool isDone) {
    final event = _events[id];
    if (event == null) return _error(404, 'not_found', 'Дела уже нет.');
    if (isDone && event['completed'] != true) _experience += 25;
    event['completed'] = isDone;
    return _json({'already_completed': false, 'user': _user});
  }

  Json addEvent(String title, DateTime start, int minutes, {String colorId = '5', bool isDone = false}) {
    final id = 'demo-${_nextId++}';
    return _events[id] = {
      'id': id,
      'title': title,
      'start': start.toUtc().toIso8601String(),
      'end': start.add(Duration(minutes: minutes)).toUtc().toIso8601String(),
      'all_day': false,
      'color_id': colorId,
      'completed': isDone,
    };
  }

  /// День собран вокруг текущего часа: в любое время суток видно и сделанное, и идущее, и будущее.
  void _addSampleDays() {
    final now = _now();
    final today = startOfDay(now);
    void around(int hoursFromNow, String title, int minutes, String colorId, {bool isDone = false}) {
      final hour = now.hour + hoursFromNow;
      if (hour < 0 || hour > 23) return;
      addEvent(title, atMinute(today, hour * 60), minutes, colorId: colorId, isDone: isDone);
    }

    around(-4, 'Утренняя пробежка', 40, '10', isDone: true);
    around(-3, 'Планёрка с командой', 30, '9', isDone: true);
    around(-2, 'Ответить бухгалтерии', 30, '4');
    around(0, 'Макеты онбординга', 60, '3');
    around(1, 'Созвон с заказчиком по редизайну', 45, '11');
    around(3, 'Забрать посылку', 30, '2');
    around(4, 'Английский', 60, '1');

    addEvent('Разобрать почту', atMinute(addDays(today, -1), 15 * 60), 45, colorId: '2');
    addEvent('Интервью с пользователем', atMinute(addDays(today, 1), 11 * 60), 60, colorId: '7');
    addEvent('Ужин с родителями', atMinute(addDays(today, 1), 19 * 60), 90);
  }

  static http.Response _json(Json body, {int status = 200, Map<String, String> headers = const {}}) =>
      http.Response.bytes(utf8.encode(jsonEncode(body)), status, headers: headers);

  static http.Response _error(int status, String code, String detail) =>
      _json({'error': code, 'detail': detail}, status: status);
}
