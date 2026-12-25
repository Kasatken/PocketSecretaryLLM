import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/typography.dart';
import '../pocket/pocket_layer.dart';
import '../pocket/slot.dart';
import 'calendar_state_view.dart';
import 'day_rows.dart';
import 'day_stack.dart';
import 'timeline.dart';
import 'week_strip.dart';

/// Календарь: полоска недели сверху, дела выбранного дня под ней.
class CalendarScreen extends StatelessWidget {
  const CalendarScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final services = context.services;
    final calendar = services.calendar;
    final navigation = services.navigation;
    return ListenableBuilder(
      listenable: Listenable.merge([calendar, services.clock, navigation]),
      builder: (context, _) {
        final now = services.clock.value;
        final day = navigation.calendarDay;
        final timeline = Timeline.of(calendar.eventsOn(day), day: day, now: now);
        final stateView = CalendarStateView.of(calendar, day);
        final isPast = day.isBefore(startOfDay(now));

        return SafeArea(
          bottom: false,
          child: Column(
            children: [
              _Header(day: day, now: now, onToday: () => navigation.selectDay(now)),
              WeekStrip(selected: day, today: startOfDay(now), onSelected: navigation.selectDay),
              const SizedBox(height: 12),
              Expanded(
                child: RefreshIndicator(
                  onRefresh: () => calendar.loadWeek(day, force: true),
                  child: CustomScrollView(
                    key: PageStorageKey(day), // у каждого дня своя прокрутка
                    physics: const AlwaysScrollableScrollPhysics(),
                    slivers: [
                      SliverPadding(
                        padding: EdgeInsets.fromLTRB(12, 0, 12, PocketLayer.heightOf(context) + 24),
                        sliver: SliverMainAxisGroup(
                          slivers: [
                            if (stateView != null)
                              SliverToBoxAdapter(child: stateView)
                            else ...[
                              if (timeline.allDay.isNotEmpty)
                                SliverToBoxAdapter(
                                  child: Padding(
                                    padding: const EdgeInsets.only(bottom: 12),
                                    child: AllDayTags(
                                      events: timeline.allDay,
                                      onTap: (event) => showEventSheet(context, event),
                                    ),
                                  ),
                                ),
                              DayStack(day: day, timeline: timeline, now: now, isDoneShown: true),
                              if (!isPast && !isSameDay(day, now))
                                SliverPadding(
                                  padding: const EdgeInsets.only(top: 12),
                                  sliver: SliverToBoxAdapter(
                                    child: FreeSlot(
                                      label: timeline.hasEvents ? 'Ещё дело на этот день' : 'День свободен',
                                      onTap: () => services.pocket.open(slot: Slot(date: dayKey(day))),
                                    ),
                                  ),
                                ),
                              if (isPast && !timeline.hasEvents)
                                SliverToBoxAdapter(
                                  child: Text('В этот день дел не было', style: TextStyle(color: context.fabric.ink2)),
                                ),
                            ],
                          ],
                        ),
                      ),
                    ],
                  ),
                ),
              ),
            ],
          ),
        );
      },
    );
  }
}

class _Header extends StatelessWidget {
  const _Header({required this.day, required this.now, required this.onToday});

  final DateTime day;
  final DateTime now;
  final VoidCallback onToday;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    return Padding(
      padding: const EdgeInsets.fromLTRB(16, 12, 8, 8),
      child: Row(
        children: [
          Expanded(
            child: Semantics(
              header: true,
              child: Text(
                monthTitle(day),
                style: displayStyle(40, color: fabric.ink, weight: FontWeight.w900),
              ),
            ),
          ),
          if (!isSameDay(day, now))
            TextButton(
              onPressed: onToday,
              style: TextButton.styleFrom(foregroundColor: fabric.action),
              child: const Text('Сегодня'),
            ),
        ],
      ),
    );
  }
}
