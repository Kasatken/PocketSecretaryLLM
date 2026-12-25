import 'dart:convert';
import 'dart:io';

import 'package:flutter_test/flutter_test.dart';
import 'package:pocketsecret/features/pocket/slot.dart';
import 'package:pocketsecret/models/draft.dart';
import 'package:pocketsecret/models/parsed_phrase.dart';

/// Ответы в fixtures/phrases.json записаны с настоящего разбора (backend/quickadd) на 25 декабря 2026, 12:00.
void main() {
  final rows = jsonDecode(File('test/fixtures/phrases.json').readAsStringSync()) as List;
  final answers = {
    for (final row in rows.cast<Map<String, dynamic>>()) row['text'] as String: row['answer'] as Map<String, dynamic>,
  };
  final now = DateTime(2026, 12, 25, 12);
  ParsedPhrase parsed(String text) => ParsedPhrase.fromJson(answers[text]!);

  test('каждый ответ сервера читается, а дело возвращается на сервер без потерь', () {
    for (final MapEntry(key: text, value: answer) in answers.entries) {
      final tasks = (answer['tasks'] as List).cast<Map<String, dynamic>>();
      expect(ParsedPhrase.fromJson(answer).tasks.map((task) => task.toJson()), tasks, reason: text);
    }
  });

  test('подписи на бирках', () {
    Draft draft(String text) => parsed(text).tasks.single;
    final call = draft('завтра в 15 созвон с Аней на полчаса');
    expect([call.dayLabel(now), call.timeLabel, call.minutes], ['завтра', '15:00–15:30', 30]);
    expect(draft('купить молоко вечером').timeLabel, 'вечером');
    expect(draft('сдать отчёт до среды').dayLabel(now), 'до среды, 30 декабря');
    expect(draft('срочно позвонить в банк после 18').timeLabel, 'после 18:00');
    expect(draft('28 декабря день рождения Димы весь день').timeLabel, 'весь день');
  });

  test('подчёркнутые куски попадают в свои слова, даже если во фразе есть эмодзи', () {
    const text = '🎂 завтра в 10 торт';
    expect(parsed(text).spans.map((span) => text.substring(span.from, span.to)), ['завтра', 'в 10']);
  });

  test('причина сомнений известна приложению, а незнакомая не ломает его', () {
    expect(parsed('каждый вторник йога').reason, PhraseReason.recurring);
    expect(parsed('ужин 19').question?.date, '2027-01-19');
    expect(PhraseReason.fromCode('новая причина'), PhraseReason.unclear);
  });

  group('заготовка из календаря', () {
    const slot = Slot(date: '2026-12-30', time: '09:00', minutes: 45);

    test('подставляет день и время, если их не назвали', () {
      final draft = slot.applyTo(const Draft(title: 'Йога', date: '2026-12-25', isDayGuess: true, guess: 60));
      expect([draft.date, draft.time, draft.minutes], ['2026-12-30', '09:00', 45]);
      expect(draft.isDayKnown, isTrue);
    });

    test('не спорит со сказанным', () {
      final call = parsed('завтра в 15 созвон с Аней на полчаса').tasks.single;
      expect(slot.applyTo(call).toJson(), call.toJson());
      final milk = slot.applyTo(parsed('купить молоко вечером').tasks.single);
      expect([milk.date, milk.time, milk.part], ['2026-12-30', null, 'evening']);
    });
  });

  test('правка времени отменяет «вечером» и «весь день»', () {
    const draft = Draft(title: 'Кино', part: 'evening', isAllDay: true);
    expect(draft.withTime('19:30').toJson(), {'title': 'Кино', 'time': '19:30'});
  });
}
