import 'package:flutter/foundation.dart';

import '../../api/api_client.dart';
import '../../api/api_error.dart';
import '../../models/app_user.dart';

enum SessionStatus {
  /// Приложение только открыли, вход проверяется.
  restoring,
  guest,
  signedIn,

  /// Вход, скорее всего, есть, но сервер не отвечает. Это не повод выгонять человека.
  offline,
}

/// Кто сейчас в приложении.
class SessionStore extends ChangeNotifier {
  SessionStore(this._api) {
    _api.onSessionEnded = _becomeGuest;
  }

  final ApiClient _api;

  SessionStatus status = SessionStatus.restoring;
  AppUser? user;

  /// Восстанавливает вход при запуске.
  Future<void> restore() async {
    if (!await _api.hasSavedSession) return _becomeGuest();
    _set(SessionStatus.restoring, null);
    try {
      _enter(await _api.refresh());
    } on ApiError catch (error) {
      // Об отказе в доступе клиент уже сообщил через onSessionEnded.
      if (!error.isAccessDenied) _set(SessionStatus.offline, null);
    }
  }

  Future<void> signIn({required String email, required String password}) async =>
      _enter(await _api.signIn('/auth/login', {'email': email.trim(), 'password': password}));

  Future<void> register({
    required String name,
    required String email,
    required String password,
    required String timezone,
  }) async => _enter(
    await _api.signIn('/auth/register', {
      'display_name': name.trim(),
      'email': email.trim(),
      'password': password,
      'timezone': timezone,
    }),
  );

  Future<void> signOut() async {
    await _api.signOut();
    _becomeGuest();
  }

  /// Сервер прислал свежего пользователя, например с новым опытом.
  void updateUser(AppUser fresh) {
    if (status != SessionStatus.signedIn) return; // ответ опоздал: человек уже вышел
    _set(status, fresh.withQuota(fresh.aiQuota ?? user?.aiQuota));
  }

  void updateQuota(AiQuota quota) {
    if (user case final user?) _set(status, user.withQuota(quota));
  }

  void _enter(Json session) => _set(SessionStatus.signedIn, AppUser.fromJson(session['user'] as Json));

  void _becomeGuest() => _set(SessionStatus.guest, null);

  void _set(SessionStatus status, AppUser? user) {
    this.status = status;
    this.user = user;
    notifyListeners();
  }
}
