import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/typography.dart';
import '../calendar/calendar_state_view.dart';
import '../calendar/calendar_store.dart';
import '../calendar/day_rows.dart';
import '../calendar/day_stack.dart';
import '../calendar/timeline.dart';
import '../pocket/pocket_layer.dart';

/// «Сегодня»: крупная дата, короткая сводка и стопка дел.
class TodayScreen extends StatelessWidget {
  const TodayScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final services = context.services;
    final calendar = services.calendar;
    return ListenableBuilder(
      listenable: Listenable.merge([calendar, services.clock, services.navigation]),
      builder: (context, _) {
        final now = services.clock.value;
        final today = startOfDay(now);
        final timeline = Timeline.of(calendar.eventsOn(today), day: today, now: now);
        final stateView = CalendarStateView.of(calendar, today);

        return RefreshIndicator(
          onRefresh: () => calendar.loadWeek(today, force: true),
          child: CustomScrollView(
            physics: const AlwaysScrollableScrollPhysics(),
            slivers: [
              SliverPadding(
                padding: EdgeInsets.fromLTRB(16, MediaQuery.viewPaddingOf(context).top + 20, 16, 20),
                sliver: SliverToBoxAdapter(
                  child: _Header(now: now, summary: _summary(calendar, timeline, now)),
                ),
              ),
              SliverPadding(
                padding: EdgeInsets.fromLTRB(12, 0, 12, PocketLayer.heightOf(context) + 56),
                sliver: SliverMainAxisGroup(
                  slivers: [
                    if (stateView != null)
                      SliverToBoxAdapter(child: stateView)
                    else ...[
                      if (timeline.allDay.isNotEmpty)
                        SliverPadding(
                          padding: const EdgeInsets.only(bottom: 14),
                          sliver: SliverToBoxAdapter(
                            child: AllDayTags(
                              events: timeline.allDay,
                              onTap: (event) => showEventSheet(context, event),
                            ),
                          ),
                        ),
                      DayStack(day: today, timeline: timeline, now: now, isDoneShown: services.navigation.isDoneShown),
                    ],
                  ],
                ),
              ),
            ],
          ),
        );
      },
    );
  }

  /// «Осталось 3 дела, ближайшее в 15:00. Свободно 4 ч»
  static String _summary(CalendarStore calendar, Timeline timeline, DateTime now) {
    if (calendar.isLinkMissing) return 'Календарь не подключён';
    if (!calendar.isLoaded(now)) return calendar.loadError == null ? 'Смотрю, что сегодня…' : '';
    if (timeline.leftCount == 0) {
      return timeline.done.isNotEmpty || timeline.hasEvents ? 'На сегодня всё' : 'День свободен';
    }
    final left = 'Осталось ${plural(timeline.leftCount, 'дело', 'дела', 'дел')}';
    final next = timeline.next;
    final isNextFar = next != null && next.start.difference(now) > const Duration(minutes: 90);
    final nearest = isNextFar ? ', ближайшее в ${clock(next.start)}' : '';
    final free = timeline.freeMinutes >= 30 ? '. Свободно ${durationText(timeline.freeMinutes)}' : '';
    return '$left$nearest$free';
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.now, required this.summary});

  final DateTime now;
  final String summary;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Semantics(
          header: true,
          child: Wrap(
            spacing: 14,
            crossAxisAlignment: WrapCrossAlignment.end,
            children: [
              Text(
                capitalize(weekdayName(now)),
                style: displayStyle(72, color: fabric.ink, weight: FontWeight.w900).copyWith(height: 0.86),
              ),
              Text(dayMonth(now), style: displayStyle(30, color: fabric.action)),
            ],
          ),
        ),
        const SizedBox(height: 10),
        Text(
          summary,
          style: TextStyle(color: fabric.ink2, fontSize: 17, fontWeight: FontWeight.w500),
        ),
      ],
    );
  }
}
