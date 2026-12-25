import 'app_user.dart';
import 'calendar_event.dart';

/// Что получилось после добавления дел — и быстрого, и через ИИ.
class AddResult {
  const AddResult({
    required this.events,
    this.clash,
    this.failedCount = 0,
    this.skipped = const [],
    this.isBusyTimeUnknown = false,
    this.quota,
  });

  factory AddResult.fromJson(Map<String, dynamic> json) {
    final tasks = [for (final t in json['tasks'] as List? ?? []) t as Map<String, dynamic>];
    final quota = json['smart_tasks_today'] as Map<String, dynamic>?;
    return AddResult(
      events: [for (final e in json['events'] as List? ?? []) CalendarEvent.fromJson(e as Map<String, dynamic>)],
      clash: tasks.map((t) => t['clash'] as String?).nonNulls.firstOrNull,
      failedCount: json['failed'] as int? ?? 0,
      skipped: [for (final title in json['skipped'] as List? ?? []) title as String],
      isBusyTimeUnknown: json['unchecked'] == true,
      quota: quota == null ? null : AiQuota.fromJson(quota),
    );
  }

  final List<CalendarEvent> events;

  /// С каким делом пересеклось названное время.
  final String? clash;

  /// Сколько дел Google не записал.
  final int failedCount;

  /// Названия дел, которым не хватило дневного лимита ИИ.
  final List<String> skipped;

  /// Google не показал занятость: дела могли лечь поверх других.
  final bool isBusyTimeUnknown;
  final AiQuota? quota;
}
