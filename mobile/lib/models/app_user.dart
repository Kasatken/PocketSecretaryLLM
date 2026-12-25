/// Вошедший человек.
class AppUser {
  const AppUser({
    required this.id,
    required this.email,
    required this.name,
    required this.level,
    required this.experience,
    required this.isPro,
    this.aiQuota,
  });

  factory AppUser.fromJson(Map<String, dynamic> json) {
    final quota = json['smart_tasks_today'] as Map<String, dynamic>?;
    return AppUser(
      id: json['id'] as int,
      email: json['email'] as String? ?? '',
      name: json['display_name'] as String? ?? '',
      level: json['level'] as int? ?? 1,
      experience: json['experience_points'] as int? ?? 0,
      isPro: json['plan'] == 'pro',
      aiQuota: quota == null ? null : AiQuota.fromJson(quota),
    );
  }

  final int id;
  final String email;
  final String name;
  final int level;
  final int experience;
  final bool isPro;

  /// Сервер присылает лимит не в каждом ответе.
  final AiQuota? aiQuota;

  AppUser withQuota(AiQuota? quota) => AppUser(
    id: id,
    email: email,
    name: name,
    level: level,
    experience: experience,
    isPro: isPro,
    aiQuota: quota ?? aiQuota,
  );
}

/// Сколько дел сегодня уже разложил ИИ и сколько можно всего.
class AiQuota {
  const AiQuota({required this.used, required this.limit});

  factory AiQuota.fromJson(Map<String, dynamic> json) =>
      AiQuota(used: json['used'] as int? ?? 0, limit: json['limit'] as int? ?? 0);

  final int used;
  final int limit;

  int get left => used >= limit ? 0 : limit - used;
}
