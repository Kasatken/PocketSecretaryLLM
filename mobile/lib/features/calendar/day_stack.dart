import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/motion.dart';
import '../../design/overlap.dart';
import '../../models/calendar_event.dart';
import '../pocket/slot.dart';
import 'day_rows.dart';
import 'event_card.dart';
import 'event_sheet.dart';
import 'timeline.dart';

/// Карточки, которые уже поднимались из кармана. При прокрутке и смене раздела анимация не повторяется.
final _risenCards = <String>{};

/// День — стопка карточек. Каждая чуть прикрывает предыдущую, а свободное время — прорезь между ними.
class DayStack extends StatelessWidget {
  const DayStack({super.key, required this.day, required this.timeline, required this.now, this.isDoneShown = false});

  final DateTime day;
  final Timeline timeline;
  final DateTime now;

  /// Достали ли сделанное из кармана посмотреть.
  final bool isDoneShown;

  @override
  Widget build(BuildContext context) {
    final rows = [
      if (isDoneShown)
        for (final event in timeline.done) EventRow(event, EventState.done),
      ...timeline.rows,
    ];
    return SliverList.builder(
      itemCount: rows.length,
      itemBuilder: (context, index) {
        final row = rows[index];
        final next = index + 1 < rows.length ? rows[index + 1] : null;
        return switch (row) {
          EventRow(:final event) when event.isBreak => BreakLine(event: event),
          EventRow() => _card(context, row, order: index, isCovered: next is EventRow && !next.event.isBreak),
          FreeRow() => Padding(
            padding: const EdgeInsets.symmetric(vertical: 4),
            child: FreeSlot(time: clock(row.from), label: _freeLabel(row), onTap: () => _openPocketAt(context, row)),
          ),
          NowRow() => NowZipper(now: now),
        };
      },
    );
  }

  Widget _card(BuildContext context, EventRow row, {required int order, required bool isCovered}) {
    final event = row.event;
    final calendar = context.services.calendar;
    final card = RiseFromPocket(
      key: ValueKey(event.id),
      order: order,
      isEnabled: _risenCards.add(event.id),
      child: EventCard(
        event: event,
        state: row.state,
        now: now,
        isCovered: isCovered,
        isDivingWhenDone: isSameDay(day, now),
        onTap: () => showEventSheet(context, event),
        onToggleDone: () => calendar.setDone(event, !event.isDone),
        onMoveToTomorrow: () => calendar.moveToDay(event, addDays(now, 1)),
      ),
    );
    return isCovered ? Overlap(amount: EventCard.coveredHeight, child: card) : card;
  }

  static String _freeLabel(FreeRow row) {
    final isUntilNight = row.to.hour == Timeline.dayEndHour && row.minutes >= 60;
    return isUntilNight ? 'Свободно до конца дня' : 'Свободно ${durationText(row.minutes)}';
  }

  void _openPocketAt(BuildContext context, FreeRow row) => context.services.pocket.open(
    slot: Slot(date: dayKey(day), time: clock(row.from), minutes: row.minutes),
  );
}

/// Окно дела: показывается поверх любого раздела.
Future<void> showEventSheet(BuildContext context, CalendarEvent event) => showModalBottomSheet<void>(
  context: context,
  isScrollControlled: true,
  backgroundColor: Colors.transparent,
  builder: (_) => EventSheet(event: event, calendar: context.services.calendar),
);
