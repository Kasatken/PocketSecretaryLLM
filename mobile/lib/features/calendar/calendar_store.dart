import 'dart:async';

import 'package:flutter/foundation.dart';

import '../../api/api_client.dart';
import '../../api/api_error.dart';
import '../../core/dates.dart';
import '../../core/messages.dart';
import '../../models/app_user.dart';
import '../../models/calendar_event.dart';
import '../session/session_store.dart';

/// Подключён ли Google Календарь.
enum CalendarLink { unknown, linked, notLinked, accessLost }

/// Дела всех экранов лежат здесь один раз: «Сегодня» и календарь — разные взгляды на одни данные.
///
/// Изменения оптимистичны: экран меняется сразу, сервер догоняет, а при ошибке всё возвращается.
class CalendarStore extends ChangeNotifier {
  CalendarStore({required this._api, required this._session, required this.timezone});

  final ApiClient _api;
  final SessionStore _session;

  /// Часовой пояс телефона, например «Europe/Moscow»: «завтра в 15» — это 15:00 на часах человека.
  final String timezone;

  CalendarLink link = CalendarLink.unknown;

  /// Почему последняя загрузка не удалась. null — всё в порядке.
  String? loadError;

  final _events = <String, CalendarEvent>{};

  /// Готовые списки по дням: пока дела не менялись, экран получает тот же самый список.
  final _dayCache = <String, List<CalendarEvent>>{};
  final _loadedRanges = <_LoadedRange>[];

  /// Недели, которые загружаются прямо сейчас: второй такой же запрос не нужен.
  final _loading = <DateTime, Future<void>>{};

  bool get isLinkMissing => link == CalendarLink.notLinked || link == CalendarLink.accessLost;

  // ─── Чтение ────────────────────────────────────────────────────────────────

  List<CalendarEvent> eventsOn(DateTime day) => _dayCache.putIfAbsent(
    dayKey(day),
    () => _events.values.where((event) => event.isOn(day)).toList()..sort(CalendarEvent.byTime),
  );

  bool isLoaded(DateTime day) => _loadedRanges.any((range) => range.covers(day, addDays(day, 1)));

  /// С чем пересечётся дело, если поставить его на это время.
  CalendarEvent? clashWith(DateTime start, DateTime end) =>
      eventsOn(start)
          .where((event) => !event.isAllDay && !event.isBreak && !event.isDone && event.overlaps(start, end))
          .firstOrNull;

  // ─── Загрузка ──────────────────────────────────────────────────────────────

  /// Загружает неделю, в которую попадает [day]. Свежую (моложе минуты) не перезапрашивает, если не [force].
  Future<void> loadWeek(DateTime day, {bool force = false}) async {
    final from = startOfWeek(day);
    final known = _loadedRanges.where((range) => range.from == from).firstOrNull;
    if (!force && known != null && known.isFresh) return;
    // Фигурные скобки важны: верни мы результат remove, загрузка ждала бы саму себя.
    await (_loading[from] ??= _fetchWeek(from).whenComplete(() {
      unawaited(_loading.remove(from));
    }));
  }

  Future<void> _fetchWeek(DateTime from) async {
    // День с запасом: в воскресенье вечером сразу виден понедельник.
    final to = addDays(from, 8);
    final askedAt = ++_changeClock;
    final owner = _session.user?.id;
    try {
      final json = await _api.get(
        '/calendar/events',
        query: {'timeMin': from.toUtc().toIso8601String(), 'timeMax': to.toUtc().toIso8601String()},
      );
      if (_session.user?.id != owner) return; // пока ответ ехал, человек вышел
      loadError = null;
      link = _linkOf(json);
      if (link == CalendarLink.linked) {
        final events = [for (final e in json['events'] as List) CalendarEvent.fromJson(e as Json)];
        _replaceRange(from, to, events, askedAt);
        _loadedRanges
          ..removeWhere((range) => range.from == from)
          ..add(_LoadedRange(from, to));
      }
    } on ApiError catch (error) {
      loadError = error.message;
    }
    notifyListeners();
  }

  static CalendarLink _linkOf(Json json) {
    if (json['linked'] == true) return CalendarLink.linked;
    return json['access_lost'] == true ? CalendarLink.accessLost : CalendarLink.notLinked;
  }

  void _replaceRange(DateTime from, DateTime to, List<CalendarEvent> fresh, int askedAt) {
    _events.removeWhere((id, event) => event.overlaps(from, to) && !_isNewerThanServer(id, askedAt));
    for (final event in fresh) {
      if (!_isNewerThanServer(event.id, askedAt)) _events[event.id] = event;
    }
    _dayCache.clear();
  }

  // ─── Защита своих правок от устаревших ответов ─────────────────────────────
  //
  // Человек отметил дело, а в это время приехал список, запрошенный секундой раньше. В нём дело ещё не отмечено,
  // и без проверки галочка бы мигнула. Поэтому каждая правка и каждый запрос получают порядковый номер,
  // и список не трогает дела, которые изменились после его запроса.

  int _changeClock = 0;
  final _changedAt = <String, int>{};

  /// Правки одного дела уходят на сервер по очереди: «отметил и сразу снял» не должны обогнать друг друга.
  final _queues = <String, Future<void>>{};

  /// Удалённые на экране, но ещё не на сервере: пока видна кнопка «Вернуть».
  final _pendingDeletes = <String, _PendingDelete>{};

  bool _isNewerThanServer(String id, int askedAt) =>
      _queues.containsKey(id) || _pendingDeletes.containsKey(id) || (_changedAt[id] ?? 0) > askedAt;

  void _put(CalendarEvent event) {
    _events[event.id] = event;
    _markChanged(event.id);
  }

  void _remove(String id) {
    _events.remove(id);
    _markChanged(id);
  }

  void _markChanged(String id) {
    _changedAt[id] = ++_changeClock;
    _dayCache.clear();
    notifyListeners();
  }

  // ─── Изменения ─────────────────────────────────────────────────────────────

  /// Сервер создал дела — показываем их сразу, без повторной загрузки.
  void insert(List<CalendarEvent> events) => events.forEach(_put);

  Future<void> setDone(CalendarEvent event, bool isDone) => _optimistic(
    event.copyWith(isDone: isDone),
    failure: 'Отметка не сохранилась.',
    send: () async {
      final path = '${_path(event.id)}/complete';
      final json = isDone ? await _api.post(path) : await _api.delete(path);
      _session.updateUser(AppUser.fromJson(json['user'] as Json));
    },
  );

  Future<bool> update(CalendarEvent changed) => _optimistic(
    changed,
    failure: 'Изменение не сохранилось.',
    send: () async {
      await _api.patch(
        _path(changed.id),
        body: {
          'title': changed.title,
          if (changed.colorId > 0) 'color_id': '${changed.colorId}',
          if (changed.isAllDay) ...{
            'day': dayKey(changed.start),
            'end_day': dayKey(changed.end),
          } else ...{
            'start': changed.start.toUtc().toIso8601String(),
            'end': changed.end.toUtc().toIso8601String(),
          },
          'tz': timezone,
        },
      );
    },
  );

  /// Переносит дело на другой день, время остаётся прежним.
  Future<void> moveToDay(CalendarEvent event, DateTime day) async {
    final start = atMinute(day, minutesOf(event.start));
    final moved = event.copyWith(start: start, end: start.add(event.end.difference(event.start)));
    if (!await update(moved)) return;
    showMessage(
      '«${shorten(event.title)}» — ${relativeDay(start, DateTime.now())}, ${clock(start)}',
      actionLabel: 'Вернуть',
      onAction: () => update(event),
    );
  }

  /// Меняет дело на экране, затем на сервере. Не получилось — возвращает как было и объясняет почему.
  Future<bool> _optimistic(
    CalendarEvent changed, {
    required String failure,
    required Future<void> Function() send,
  }) async {
    final id = changed.id;
    final before = _events[id];
    _put(changed);

    final turn = (_queues[id] ?? Future.value()).then((_) => send());
    // В очереди следующему важно лишь, что предыдущий закончил, — чем именно, неважно.
    final settled = turn.then<void>((_) {}, onError: (_) {});
    _queues[id] = settled;
    try {
      await turn;
      return true;
    } on ApiError catch (error) {
      if (error.status == 404) {
        _remove(id); // дело уже удалили в другом приложении
      } else if (before != null && identical(_events[id], changed)) {
        _put(before); // если дело успели изменить снова, откатывать нечего
      }
      showMessage(errorText(error, failure));
      return false;
    } finally {
      _changedAt[id] = ++_changeClock;
      if (identical(_queues[id], settled)) unawaited(_queues.remove(id));
    }
  }

  // ─── Удаление ──────────────────────────────────────────────────────────────

  /// Вместо вопроса «вы уверены?» — кнопка «Вернуть». На сервере дело удалится, когда она исчезнет.
  void removeWithUndo(List<CalendarEvent> events, {required String message}) {
    for (final event in events) {
      _pendingDeletes[event.id] = _PendingDelete(event, Timer(messageDuration, () => _sendDelete(event.id)));
      _remove(event.id);
    }
    showMessage(
      message,
      actionLabel: 'Вернуть',
      onAction: () {
        for (final event in events) {
          final pending = _pendingDeletes.remove(event.id);
          if (pending == null) continue; // уже ушло на сервер
          pending.timer.cancel();
          _put(event);
        }
      },
    );
  }

  /// Приложение сворачивают: система может его закрыть, поэтому отложенные удаления отправляем сейчас.
  Future<void> flushDeletes() => Future.wait(_pendingDeletes.keys.toList().map(_sendDelete));

  Future<void> _sendDelete(String id) async {
    final pending = _pendingDeletes.remove(id);
    if (pending == null) return;
    pending.timer.cancel();
    _changedAt[id] = ++_changeClock;
    try {
      await _api.delete(_path(id));
    } on ApiError catch (error) {
      if (error.status == 404) return; // удалено раньше нас — цель достигнута
      _put(pending.event);
      showMessage(errorText(error, 'Дело не удалилось.'));
    } finally {
      _changedAt[id] = ++_changeClock;
    }
  }

  /// Человек вышел: следующему его дела достаться не должны.
  void clear() {
    for (final pending in _pendingDeletes.values) {
      pending.timer.cancel();
    }
    _pendingDeletes.clear();
    _events.clear();
    _dayCache.clear();
    _loadedRanges.clear();
    _changedAt.clear();
    link = CalendarLink.unknown;
    loadError = null;
    notifyListeners();
  }

  static String _path(String id) => '/calendar/events/${Uri.encodeComponent(id)}';
}

class _LoadedRange {
  _LoadedRange(this.from, this.to) : _loadedAt = DateTime.now();

  final DateTime from;
  final DateTime to;
  final DateTime _loadedAt;

  bool get isFresh => DateTime.now().difference(_loadedAt) < const Duration(minutes: 1);

  bool covers(DateTime from, DateTime to) => !this.from.isAfter(from) && !this.to.isBefore(to);
}

class _PendingDelete {
  const _PendingDelete(this.event, this.timer);

  final CalendarEvent event;
  final Timer timer;
}
