import 'dart:convert';

import 'package:fake_async/fake_async.dart';
import 'package:flutter/widgets.dart';
import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:pocketsecret/core/dates.dart';
import 'package:pocketsecret/features/pocket/pocket_controller.dart';
import 'package:pocketsecret/features/pocket/slot.dart';

import 'support/fake_app.dart';

void main() {
  TestWidgetsFlutterBinding.ensureInitialized();

  late FakeApp app;
  late PocketController pocket;
  final today = startOfDay(DateTime.now());
  final tomorrow = addDays(today, 1);

  setUp(() async {
    app = await FakeApp.create();
    pocket = app.services.pocket;
  });
  tearDown(() => app.dispose());

  /// Набрать фразу и дождаться разбора.
  Future<void> type(String text) async {
    pocket.field.text = text;
    await Future<void>.delayed(PocketController.typingPause + const Duration(milliseconds: 50));
  }

  List<String> titlesOn(DateTime day) => [for (final e in app.services.calendar.eventsOn(day)) e.title];
  int countOf(String line) => app.server.log.where((entry) => entry == line).length;

  test('фраза разбирается после паузы, а не на каждой букве', () async {
    for (final text in ['з', 'за', 'завтра в 15 созвон']) {
      pocket.field.text = text;
    }
    await Future<void>.delayed(PocketController.typingPause + const Duration(milliseconds: 50));
    expect(countOf('POST /calendar/parse'), 1);
    expect(pocket.isReady, isTrue);
    expect(pocket.drafts.single.draft.time, '15:00');
  });

  test('на фразу уходит примерно по запросу на слово, а не на букву', () {
    const phrase = 'завтра в 15 созвон с Аней на полчаса';
    fakeAsync((time) {
      for (var i = 1; i <= phrase.length; i++) {
        pocket.field.text = phrase.substring(0, i);
        time.elapse(const Duration(milliseconds: 200)); // обычная скорость набора на телефоне
      }
      time.elapse(const Duration(seconds: 1));
    });
    expect(countOf('POST /calendar/parse'), phrase.split(' ').length);
    expect(pocket.drafts.single.draft.title, 'Созвон с Аней');
  });

  test('добавленное дело встаёт в свой день, а карман закрывается пустым', () async {
    pocket.open();
    await type('завтра в 15 созвон');
    await pocket.submit();
    expect(titlesOn(tomorrow), ['Созвон']);
    expect([pocket.text, pocket.isOpen, pocket.work], ['', false, PocketWork.idle]);
  });

  test('«Добавить» сразу после последней буквы ждёт разбора', () async {
    pocket.field.text = 'завтра в 15 созвон';
    await pocket.submit();
    expect(titlesOn(tomorrow), ['Созвон']);
  });

  test('правка руками живёт, пока фраза значит то же самое', () async {
    await type('завтра в 15 созвон');
    pocket.editTime(0, '17:00');
    await type('завтра в 15 созвон с Аней');
    expect(pocket.drafts.single.draft.time, '17:00');
    await type('завтра в 18 созвон с Аней');
    expect(pocket.drafts.single.draft.time, '18:00');
  });

  test('свободный час из календаря становится днём и временем дела', () async {
    pocket.open(
      slot: Slot(date: dayKey(tomorrow), time: '09:00', minutes: 30),
    );
    await type('йога');
    await pocket.submit();
    final yoga = app.services.calendar.eventsOn(tomorrow).single;
    expect([clock(yoga.start), yoga.minutes], ['09:00', 30]);
  });

  test('повтор после обрыва связи идёт с той же меткой, поэтому дубля не будет', () async {
    final ids = <String>[];
    app.server.intercept = (request) {
      if (request.url.path != '/api/calendar/events') return null;
      ids.add((jsonDecode((request as http.Request).body) as Map)['request_id'] as String);
      if (ids.length == 1) throw http.ClientException('связь оборвалась');
      return null;
    };
    pocket.open();
    await type('завтра в 15 созвон');
    await pocket.submit();
    expect(pocket.error, 'Нет связи с сервером. Проверьте интернет.');
    expect(pocket.text, 'завтра в 15 созвон');
    await pocket.submit();
    expect(ids, hasLength(2));
    expect(ids.toSet(), hasLength(1));
  });

  group('через ИИ', () {
    /// Сервер, который не понял фразу сам и отвечает на вопросы об ИИ по очереди.
    void answerWith(List<Map<String, dynamic>> news) => app.server.intercept = (request) {
      final path = request.url.path;
      if (path.endsWith('/parse')) return jsonResponse({'ready': false, 'reason': 'planning', 'tasks': <Object>[]});
      if (!path.endsWith('/smart-task')) return null;
      return request.method == 'POST' ? jsonResponse({'job_id': 'job'}, 202) : jsonResponse(news.removeAt(0));
    };

    test('сложная фраза уходит ИИ и возвращается делами', () async {
      answerWith([
        {'status': 'running', 'stage': 'thinking'},
        {
          'status': 'done',
          'smart_tasks_today': {'used': 2, 'limit': 3},
          'tasks': <Object>[],
          'events': [
            {
              'id': 'ai-1',
              'title': 'Подготовка',
              'start': atMinute(tomorrow, 600).toUtc().toIso8601String(),
              'end': atMinute(tomorrow, 660).toUtc().toIso8601String(),
            },
          ],
        },
      ]);
      await type('разложи подготовку на неделю');
      expect(pocket.needsAi, isTrue);
      await pocket.submit();
      expect(titlesOn(tomorrow), ['Подготовка']);
      expect(app.services.session.user!.aiQuota!.left, 1);
    });

    test('приложение свернули — сервер не опрашивается, развернули — ответ забран', () async {
      final binding = TestWidgetsFlutterBinding.instance;
      answerWith([
        {'status': 'done', 'tasks': <Object>[], 'events': <Object>[]},
      ]);
      await type('разложи подготовку на неделю');
      binding
        ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
        ..handleAppLifecycleStateChanged(AppLifecycleState.hidden);
      final planning = pocket.submit();
      await Future<void>.delayed(const Duration(milliseconds: 50));
      expect(countOf('GET /calendar/smart-task'), 0);
      binding
        ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
        ..handleAppLifecycleStateChanged(AppLifecycleState.resumed);
      await planning;
      expect(countOf('GET /calendar/smart-task'), 1);
    });

    test('лимит кончился: текст остаётся в поле, причина видна', () async {
      answerWith([
        {'status': 'error', 'http_status': 403, 'error': 'daily_limit', 'detail': 'Лимит исчерпан.'},
      ]);
      pocket.open();
      await type('разложи подготовку на неделю');
      await pocket.submit();
      expect([pocket.error, pocket.text], ['Лимит исчерпан.', 'разложи подготовку на неделю']);
    });
  });

  test('вышли, пока дело добавлялось: следующему человеку оно не достанется', () async {
    await type('завтра в 15 созвон');
    final adding = pocket.submit();
    await app.services.signOut();
    await adding;
    expect(titlesOn(tomorrow), isEmpty);
    expect(pocket.work, PocketWork.idle);
  });

  test('уточнение дописывается в саму фразу', () async {
    app.server.intercept = (request) => request.url.path.endsWith('/parse')
        ? http.Response('{"ready":false,"reason":"number","tasks":[],"ask":{"from":5,"to":7,"date":"2027-01-19"}}', 200)
        : null;
    await type('ужин 19');
    pocket.answerNumber(pocket.parsed!.question!, isHour: true);
    expect(pocket.field.text, 'ужин в 19');
  });
}
