/// Ошибка запроса. [message] — готовая фраза, её можно сразу показать человеку.
class ApiError implements Exception {
  const ApiError(this.status, this.code, this.message, {this.body = const {}});

  const ApiError.offline() : this(0, 'offline', 'Нет связи с сервером. Проверьте интернет.');

  const ApiError.sessionEnded() : this(401, 'unauthorized', 'Сессия закончилась. Войдите ещё раз.');

  /// HTTP-код, 0 — до сервера не дошли.
  final int status;

  /// Короткий код для программы: «google_not_linked», «daily_limit».
  final String code;
  final String message;
  final Map<String, dynamic> body;

  bool get isAccessDenied => status == 401 || status == 403;

  /// Календарь Google не подключён или доступ к нему отозван.
  bool get isCalendarMissing => code == 'google_not_linked' || code == 'google_access';

  /// Сбой, который может пройти сам: стоит попробовать ещё раз.
  bool get isTemporary => status == 0 || status == 502 || status == 504;

  @override
  String toString() => 'ApiError($status, $code): $message';
}

/// Текст любой ошибки для человека.
String errorText(Object error, [String fallback = 'Не получилось. Попробуйте ещё раз.']) =>
    error is ApiError ? error.message : fallback;
