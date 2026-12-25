import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pickers.dart';
import '../../design/tag_chip.dart';
import '../../design/typography.dart';
import '../../models/calendar_event.dart';
import '../../models/draft.dart';

/// Черновик на листке — уже карточка: название и бирки, каждую можно поправить нажатием.
class DraftCard extends StatelessWidget {
  const DraftCard({super.key, required this.index, required this.draft, required this.canRemove});

  /// Номер дела во фразе: по нему карман запоминает правки.
  final int index;
  final Draft draft;
  final bool canRemove;

  @override
  Widget build(BuildContext context) {
    final pocket = context.services.pocket;
    final now = DateTime.now();
    final defaultColor = draft.isImportant ? CardColors.important : CardColors.draft;
    final color = CardColors.byId[int.tryParse(draft.colorId ?? '') ?? defaultColor];
    final clash = _clash(context);

    return Container(
      margin: const EdgeInsets.only(bottom: 8),
      padding: const EdgeInsets.fromLTRB(16, 12, 12, 12),
      decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(18)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Row(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              Expanded(
                child: Padding(
                  padding: const EdgeInsets.only(top: 6),
                  child: Text(
                    draft.title,
                    style: displayStyle(28, color: CardColors.ink, weight: FontWeight.w900),
                  ),
                ),
              ),
              if (canRemove)
                IconButton(
                  onPressed: () => pocket.removeDraft(index, draft.title),
                  icon: const Icon(Icons.close_rounded, color: CardColors.ink, size: 20),
                  tooltip: 'Не добавлять «${draft.title}»',
                ),
            ],
          ),
          if (clash != null)
            Text(
              'В это время «${shorten(clash.title, 28)}», ${clock(clash.start)}',
              style: const TextStyle(color: CardColors.ink, fontSize: 14, fontWeight: FontWeight.w600),
            ),
          const SizedBox(height: 10),
          Wrap(
            spacing: 6,
            runSpacing: 6,
            children: [
              TagChip(
                text: draft.dayLabel(now),
                isKnown: draft.isDayKnown,
                cardColor: color,
                onTap: () async {
                  final initial = draft.date == null ? startOfDay(now) : dayFromKey(draft.date!);
                  final day = await pickDay(context, initial);
                  if (day != null) pocket.editDay(index, day);
                },
              ),
              TagChip(
                text: draft.timeLabel,
                isKnown: draft.isTimeKnown,
                cardColor: color,
                onTap: () async {
                  final time = await pickTime(context, draft.time ?? clockOfMinutes((now.hour + 1) % 24 * 60));
                  if (time != null) pocket.editTime(index, time);
                },
              ),
              if (!draft.isAllDay)
                TagChip(
                  text: durationText(draft.minutes),
                  isKnown: draft.duration != null,
                  cardColor: color,
                  onTap: () async {
                    final minutes = await pickDuration(context, draft.minutes);
                    if (minutes != null) pocket.editDuration(index, minutes);
                  },
                ),
            ],
          ),
        ],
      ),
    );
  }

  /// Накладка видна ещё до добавления.
  CalendarEvent? _clash(BuildContext context) {
    final (date, time) = (draft.date, draft.time);
    if (date == null || time == null) return null;
    final start = atMinute(dayFromKey(date), minutesFromClock(time));
    return context.services.calendar.clashWith(start, start.add(Duration(minutes: draft.minutes)));
  }
}
