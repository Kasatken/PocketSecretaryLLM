import 'dart:async';

import 'package:flutter_test/flutter_test.dart';
import 'package:http/http.dart' as http;
import 'package:material_ui/material_ui.dart';
import 'package:pocketsecret/app.dart';
import 'package:pocketsecret/core/dates.dart';
import 'package:pocketsecret/features/calendar/event_card.dart';
import 'package:pocketsecret/features/pocket/pocket_controller.dart';

import 'support/fake_app.dart';

/// Путь человека через приложение целиком: настоящие экраны, сервер в памяти.
void main() {
  final today = startOfDay(DateTime.now());
  final tomorrow = addDays(today, 1);

  Future<FakeApp> open(WidgetTester tester, {bool isSignedIn = true, double textScale = 1}) async {
    tester.view
      ..physicalSize = const Size(1080, 2400)
      ..devicePixelRatio = 3;
    tester.platformDispatcher.textScaleFactorTestValue = textScale;
    addTearDown(tester.view.reset);
    addTearDown(tester.platformDispatcher.clearTextScaleFactorTestValue);
    final app = (await tester.runAsync(() => FakeApp.create(isSignedIn: isSignedIn)))!;
    addTearDown(app.dispose);
    app.server
      ..addEvent('Созвон', atMinute(tomorrow, 11 * 60), 30)
      ..addEvent('Долгое дело', today, 24 * 60 - 1);
    await tester.pumpWidget(App(services: app.services));
    await tester.pumpAndSettle();
    return app;
  }

  testWidgets('гость входит и видит свой день', (tester) async {
    await open(tester, isSignedIn: false);
    await tester.enterText(find.byType(TextFormField).first, 'alina@example.com');
    await tester.enterText(find.byType(TextFormField).last, 'correct horse');
    await tester.tap(find.text('Войти'));
    await tester.pumpAndSettle();
    expect(find.text('Долгое дело'), findsOneWidget);
  });

  testWidgets('форма не отправляется с ошибками, а регистрация — без согласий', (tester) async {
    final app = await open(tester, isSignedIn: false);
    await tester.tap(find.text('Войти'));
    await tester.pumpAndSettle();
    expect(find.text('Проверьте адрес почты'), findsOneWidget);

    await tester.tap(find.text('Впервые здесь? Создать аккаунт'));
    await tester.pumpAndSettle();
    for (final (index, text) in ['Алина', 'alina@example.com', 'correct horse'].indexed) {
      await tester.enterText(find.byType(TextFormField).at(index), text);
    }
    await tester.ensureVisible(find.text('Создать аккаунт'));
    await tester.tap(find.text('Создать аккаунт'));
    await tester.pumpAndSettle();
    expect(find.text('Чтобы создать аккаунт, отметьте оба согласия.'), findsOneWidget);
    expect(app.server.log, isEmpty);
  });

  testWidgets('дело из кармана встаёт в календарь и отмечается сделанным', (tester) async {
    await open(tester);
    await tester.tap(find.bySemanticsLabel('Добавить дело'));
    await tester.pumpAndSettle();
    await tester.enterText(find.byType(TextField), 'завтра в 15 купить молоко на 20 минут');
    await tester.pump(PocketController.typingPause);
    await tester.pumpAndSettle();
    expect(find.text('Купить молоко'), findsOneWidget);
    expect(find.text('15:00–15:20'), findsOneWidget);

    await tester.tap(find.text('Добавить'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Показать'));
    await tester.pumpAndSettle();
    expect(find.widgetWithText(EventCard, 'Купить молоко'), findsOneWidget);

    await tester.tap(find.bySemanticsLabel('Сделано: Купить молоко'));
    await tester.pumpAndSettle();
    expect(find.bySemanticsLabel('Снять отметку: Купить молоко'), findsOneWidget);
  });

  testWidgets('сделанное сегодня ныряет в карман, и его можно достать', (tester) async {
    await open(tester);
    await tester.tap(find.bySemanticsLabel('Сделано: Долгое дело'));
    await tester.pumpAndSettle();
    expect(find.text('Долгое дело'), findsNothing);
    await tester.tap(find.bySemanticsLabel('Показать сделанное: 1 дело'));
    await tester.pumpAndSettle();
    expect(find.text('Долгое дело'), findsOneWidget);
  });

  testWidgets('в покое приложение не рисует кадры, а часы идут только на экране с делами', (tester) async {
    final app = await open(tester, isSignedIn: false);
    expect([tester.binding.hasScheduledFrame, app.services.clock.isRunning], [false, false]);

    await tester.runAsync(() => app.services.session.signIn(email: 'alina@example.com', password: 'correct horse'));
    await tester.pumpAndSettle();
    expect([tester.binding.hasScheduledFrame, app.services.clock.isRunning], [false, true]);

    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.hidden);
    expect(app.services.clock.isRunning, isFalse);
    tester.binding
      ..handleAppLifecycleStateChanged(AppLifecycleState.inactive)
      ..handleAppLifecycleStateChanged(AppLifecycleState.resumed);
    expect(app.services.clock.isRunning, isTrue);
  });

  testWidgets('пока ИИ думает, экран рисуется дважды в секунду, а не шестьдесят раз', (tester) async {
    final app = await open(tester);
    final answer = Completer<http.Response>();
    app.server.intercept = (request) {
      final path = request.url.path;
      if (path.endsWith('/parse')) return jsonResponse({'ready': false, 'reason': 'planning', 'tasks': <Object>[]});
      if (!path.endsWith('/smart-task')) return null;
      return request.method == 'POST' ? jsonResponse({'job_id': 'job'}, 202) : answer.future;
    };
    app.services.pocket
      ..open()
      ..setText('разложи подготовку на неделю');
    await tester.pump(PocketController.typingPause);
    await tester.pumpAndSettle();
    app.services.pocket.focus.unfocus(); // курсор мигает сам по себе, его не считаем
    unawaited(app.services.pocket.submit());
    for (var i = 0; i < 10; i++) {
      await tester.pump(const Duration(milliseconds: 100)); // листок доезжает до места
    }
    expect(find.text('Смотрю, что уже занято'), findsOneWidget);

    var frames = 0;
    for (var i = 0; i < 600; i++) {
      if (tester.binding.hasScheduledFrame) frames++;
      await tester.pump(const Duration(milliseconds: 1000 ~/ 60));
    }
    expect(frames, lessThanOrEqualTo(25)); // за десять секунд
    answer.complete(jsonResponse({'status': 'done', 'tasks': <Object>[], 'events': <Object>[]}));
    await tester.pumpAndSettle();
  });

  testWidgets('кнопка «Назад» закрывает карман, а не приложение', (tester) async {
    final app = await open(tester);
    app.services.pocket.open();
    await tester.pumpAndSettle();
    await tester.binding.handlePopRoute();
    await tester.pumpAndSettle();
    expect(app.services.pocket.isOpen, isFalse);
  });

  testWidgets('с самым крупным шрифтом системы ничего не вылезает за края', (tester) async {
    final app = await open(tester, textScale: 2);
    await tester.tap(find.text('Календарь'));
    await tester.pumpAndSettle();
    await tester.tap(find.text('Профиль'));
    await tester.pumpAndSettle();
    app.services.pocket.open();
    await tester.pumpAndSettle();
    // Переполнение во Flutter — это исключение: тест упал бы сам.
  });
}
