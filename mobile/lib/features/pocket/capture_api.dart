import '../../api/api_client.dart';
import '../../api/api_error.dart';
import '../../core/app_visibility.dart';
import '../../models/add_result.dart';
import '../../models/app_user.dart';
import '../../models/draft.dart';
import '../../models/parsed_phrase.dart';

/// Чем сейчас занят ИИ.
enum AiStage {
  reading('Смотрю, что уже занято'),
  thinking('Раскладываю дела'),
  saving('Записываю в календарь');

  const AiStage(this.text);

  static AiStage fromCode(String? code) => values.asNameMap()[code] ?? reading;

  final String text;
}

/// Запросы, которые превращают фразу в дела.
class CaptureApi {
  const CaptureApi(this._api, {required this.timezone});

  final ApiClient _api;
  final String timezone;

  /// Что сервер понял из фразы. Ничего не создаёт и не тратит лимит ИИ.
  Future<ParsedPhrase> parse(String text) async => ParsedPhrase.fromJson(
    await _api.post('/calendar/parse', body: {'text': text, 'tz': timezone}, timeout: const Duration(seconds: 8)),
  );

  /// Создаёт дела без ИИ. Повтор с тем же [requestId] вернёт уже созданное, а не сделает дубли.
  Future<AddResult> create(List<Draft> tasks, {required String requestId}) async => AddResult.fromJson(
    await _api.post(
      '/calendar/events',
      body: {
        'tasks': [for (final task in tasks) task.toJson()],
        'tz': timezone,
        'request_id': requestId,
      },
      timeout: const Duration(seconds: 45),
    ),
  );

  /// Просит ИИ разложить текст. Работа идёт на сервере; мы ждём новостей и сообщаем об этапах через [onStage].
  Future<AddResult> planWithAi(String text, {required void Function(AiStage) onStage}) async {
    final job = await _api.post('/calendar/smart-task', body: {'text': text, 'tz': timezone, 'mode': 'ai'});
    var stage = '';
    while (true) {
      final news = await _waitForNews(job['job_id'] as String, stage);
      switch (news['status']) {
        case 'done':
          return AddResult.fromJson(news);
        case 'error':
          throw ApiError(
            news['http_status'] as int? ?? 500,
            news['error'] as String? ?? 'ai_failed',
            news['detail'] as String? ?? 'ИИ не справился. Попробуйте ещё раз.',
            body: news,
          );
      }
      stage = news['stage'] as String? ?? '';
      onStage(AiStage.fromCode(stage));
    }
  }

  /// Сервер держит соединение до 20 секунд и отвечает, как только сменился этап, — часто спрашивать не нужно.
  Future<Json> _waitForNews(String job, String stage) async {
    for (var failures = 0; ; failures++) {
      await untilAppIsVisible(); // результат лежит на сервере и никуда не денется
      final waited = Stopwatch()..start();
      try {
        final news = await _api.get(
          '/calendar/smart-task',
          query: {'job': job, 'wait': '20', 'stage': stage},
          timeout: const Duration(seconds: 35),
        );
        final nothingNew = news['status'] == 'running' && news['stage'] == stage;
        // Ответил сразу и без новостей — значит, ждать не умеет: делаем паузу сами.
        if (nothingNew && waited.elapsedMilliseconds < 400) await Future<void>.delayed(const Duration(seconds: 1));
        return news;
      } on ApiError catch (error) {
        // Связь мигнула, а сервер продолжает раскладывать: пробуем ещё, прежде чем сдаваться.
        if (!error.isTemporary || failures >= 4) rethrow;
        await Future<void>.delayed(Duration(seconds: failures + 1));
      }
    }
  }

  /// Остаток лимита сервер присылает и вместе с ошибкой «лимит исчерпан».
  static AiQuota? quotaFrom(ApiError error) =>
      error.body['smart_tasks_today'] is Json ? AiQuota.fromJson(error.body['smart_tasks_today'] as Json) : null;
}
