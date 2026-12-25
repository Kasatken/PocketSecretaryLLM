import 'dart:async';

import 'package:fake_async/fake_async.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:pocketsecret/core/dates.dart';
import 'package:pocketsecret/core/messages.dart';
import 'package:pocketsecret/features/calendar/calendar_store.dart';
import 'package:pocketsecret/features/session/session_store.dart';
import 'package:pocketsecret/models/calendar_event.dart';

import 'support/fake_app.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late FakeApp app;
  late CalendarStore calendar;
  final today = startOfDay(DateTime.now());

  setUp(() async {
    app = await FakeApp.create();
    calendar = app.services.calendar;
    app.server.addEvent('Созвон', atMinute(today, 15 * 60), 30);
    await calendar.loadWeek(today);
  });
  tearDown(() => app.dispose());

  CalendarEvent? call() => calendar.eventsOn(today).where((event) => event.id == 'demo-1').firstOrNull;
  Iterable<String> sent(String method) => app.server.log.where((line) => line.startsWith(method));

  /// Следующий такой запрос ответит ошибкой.
  void failNext(String method, {int status = 500}) => app.server.intercept = (request) {
    if (request.method != method) return null;
    app.server.intercept = null;
    return jsonResponse({'error': 'x', 'detail': 'Сломалось'}, status);
  };

  test('отметка видна сразу, а опыт приходит с сервера', () async {
    final saving = calendar.setDone(call()!, true);
    expect(call()!.isDone, isTrue);
    await saving;
    expect(app.services.session.user!.experience, 365);
  });

  test('не сохранилось — возвращается как было', () async {
    failNext('PATCH');
    final isSaved = await calendar.update(call()!.copyWith(title: 'Другое'));
    expect([isSaved, call()!.title], [false, 'Созвон']);
  });

  test('ошибка старой правки не отменяет новую', () async {
    failNext('PATCH');
    final first = calendar.update(call()!.copyWith(title: 'Первое'));
    final second = calendar.update(call()!.copyWith(title: 'Второе'));
    expect(await Future.wait([first, second]), [false, true]);
    expect(call()!.title, 'Второе');
  });

  test('список, запрошенный до правки, её не затирает', () async {
    final loading = calendar.loadWeek(today, force: true);
    final saving = calendar.setDone(call()!, true);
    await loading;
    expect(call()!.isDone, isTrue);
    await saving;
    expect(call()!.isDone, isTrue);
  });

  test('правки одного дела доходят до сервера по порядку', () async {
    final done = calendar.setDone(call()!, true);
    final undone = calendar.setDone(call()!, false);
    await Future.wait([done, undone]);
    expect(app.server.log.where((line) => line.endsWith('/complete')), [
      'POST /calendar/events/demo-1/complete',
      'DELETE /calendar/events/demo-1/complete',
    ]);
    expect(call()!.isDone, isFalse);
  });

  test('дело, удалённое в другом приложении, исчезает и здесь', () async {
    failNext('PATCH', status: 404);
    await calendar.update(call()!.copyWith(title: 'Другое'));
    expect(call(), isNull);
  });

  test('удаление уходит на сервер, только когда пропала кнопка «Вернуть»', () {
    fakeAsync((time) {
      calendar.removeWithUndo([call()!], message: '');
      expect(call(), isNull);
      time.elapse(messageDuration - const Duration(seconds: 1));
      expect(sent('DELETE'), isEmpty);
      time.elapse(const Duration(seconds: 2));
      expect(sent('DELETE'), hasLength(1));
    });
  });

  test('приложение свернули — удаление отправляется немедленно и один раз', () async {
    calendar.removeWithUndo([call()!], message: '');
    await calendar.flushDeletes();
    await calendar.flushDeletes();
    expect(sent('DELETE'), hasLength(1));
  });

  test('удалить не вышло — дело возвращается', () async {
    failNext('DELETE');
    calendar.removeWithUndo([call()!], message: '');
    await calendar.flushDeletes();
    expect(call()?.title, 'Созвон');
  });

  test('обновление списка не воскрешает удалённое, пока его можно вернуть', () async {
    calendar.removeWithUndo([call()!], message: '');
    await calendar.loadWeek(today, force: true);
    expect(call(), isNull);
    await calendar.flushDeletes();
  });

  test('свежая неделя второй раз не запрашивается, а одновременные запросы сливаются в один', () async {
    app.server.log.clear();
    await calendar.loadWeek(today);
    expect(app.server.log, isEmpty);
    await Future.wait([calendar.loadWeek(today, force: true), calendar.loadWeek(today, force: true)]);
    expect(app.server.log, hasLength(1));
  });

  test('ответ, приехавший после выхода, не возвращает человека в аккаунт', () async {
    final isSent = Completer<void>();
    final answer = Completer<http.Response>();
    app.server.intercept = (request) {
      isSent.complete();
      return answer.future;
    };
    final saving = calendar.setDone(call()!, true);
    await isSent.future;
    await app.services.session.signOut();
    answer.complete(
      jsonResponse({
        'user': {'id': 1, 'email': 'alina@example.com'},
      }),
    );
    await saving;
    expect(app.services.session.status, SessionStatus.guest);
  });

  test('после выхода чужих дел в памяти не остаётся', () async {
    unawaited(calendar.loadWeek(today, force: true)); // ответ приедет уже после выхода
    await app.services.signOut();
    await Future<void>.delayed(const Duration(milliseconds: 20));
    expect(calendar.eventsOn(today), isEmpty);
    expect(calendar.isLoaded(today), isFalse);
  });
}
