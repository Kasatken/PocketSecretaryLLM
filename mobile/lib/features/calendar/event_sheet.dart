import 'package:material_ui/material_ui.dart';

import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pickers.dart';
import '../../design/pressable.dart';
import '../../design/tag_chip.dart';
import '../../design/typography.dart';
import '../../models/calendar_event.dart';
import 'calendar_store.dart';

/// Раскрытая карточка дела: название, день, время, длительность, цвет.
class EventSheet extends StatefulWidget {
  const EventSheet({super.key, required this.event, required this.calendar});

  final CalendarEvent event;
  final CalendarStore calendar;

  @override
  State<EventSheet> createState() => _EventSheetState();
}

class _EventSheetState extends State<EventSheet> {
  late final _title = TextEditingController(text: widget.event.title);
  late CalendarEvent _draft = widget.event;

  @override
  void dispose() {
    _title.dispose();
    super.dispose();
  }

  Future<void> _changeDay() async {
    final day = await pickDay(context, startOfDay(_draft.start));
    if (day == null) return;
    // Дело «на весь день» длится сутками, поэтому двигаем обе границы на столько же дней.
    final shift = daysBetween(_draft.start, day);
    setState(() => _draft = _draft.copyWith(start: addDays(_draft.start, shift), end: addDays(_draft.end, shift)));
  }

  Future<void> _changeTime() async {
    final time = await pickTime(context, clock(_draft.start));
    if (time == null) return;
    final start = atMinute(_draft.start, minutesFromClock(time));
    setState(
      () => _draft = _draft.copyWith(
        start: start,
        end: start.add(Duration(minutes: _draft.minutes)),
      ),
    );
  }

  Future<void> _changeDuration() async {
    final minutes = await pickDuration(context, _draft.minutes);
    if (minutes == null) return;
    setState(() => _draft = _draft.copyWith(end: _draft.start.add(Duration(minutes: minutes))));
  }

  void _save() {
    final title = _title.text.trim();
    final changed = _draft.copyWith(title: title.isEmpty ? null : title);
    final before = widget.event;
    final isSame =
        changed.title == before.title &&
        changed.start == before.start &&
        changed.end == before.end &&
        changed.colorId == before.colorId;
    if (!isSame) widget.calendar.update(changed);
    Navigator.pop(context);
  }

  void _delete() {
    widget.calendar.removeWithUndo([widget.event], message: '«${shorten(widget.event.title)}» удалено');
    Navigator.pop(context);
  }

  @override
  Widget build(BuildContext context) {
    final color = CardColors.byId[_draft.colorId];
    return AnimatedContainer(
      duration: const Duration(milliseconds: 200),
      decoration: BoxDecoration(
        color: color,
        borderRadius: const BorderRadius.vertical(top: Radius.circular(26)),
      ),
      padding: EdgeInsets.fromLTRB(20, 20, 20, 20 + MediaQuery.viewInsetsOf(context).bottom),
      child: SafeArea(
        top: false,
        child: Column(
          mainAxisSize: MainAxisSize.min,
          crossAxisAlignment: CrossAxisAlignment.start,
          children: [
            TextField(
              controller: _title,
              maxLines: null,
              maxLength: 300,
              textCapitalization: TextCapitalization.sentences,
              textInputAction: TextInputAction.done,
              cursorColor: CardColors.ink,
              style: displayStyle(36, color: CardColors.ink, weight: FontWeight.w900),
              decoration: const InputDecoration(
                hintText: 'Название',
                border: InputBorder.none,
                isCollapsed: true,
                counterText: '',
              ),
            ),
            const SizedBox(height: 16),
            Wrap(
              spacing: 6,
              runSpacing: 6,
              children: [
                TagChip(text: relativeDay(_draft.start, DateTime.now()), cardColor: color, onTap: _changeDay),
                if (_draft.isAllDay)
                  Padding(
                    padding: const EdgeInsets.symmetric(vertical: 10),
                    child: Text('весь день', style: displayStyle(20, color: CardColors.ink)),
                  )
                else ...[
                  TagChip(text: '${clock(_draft.start)}–${clock(_draft.end)}', cardColor: color, onTap: _changeTime),
                  TagChip(text: durationText(_draft.minutes), cardColor: color, onTap: _changeDuration),
                ],
              ],
            ),
            const SizedBox(height: 20),
            _ColorPicker(
              selected: _draft.colorId,
              onSelected: (colorId) => setState(() => _draft = _draft.copyWith(colorId: colorId)),
            ),
            const SizedBox(height: 24),
            Row(
              children: [
                TextButton.icon(
                  onPressed: _delete,
                  icon: const Icon(Icons.delete_outline_rounded),
                  label: const Text('Удалить'),
                  style: TextButton.styleFrom(foregroundColor: CardColors.ink),
                ),
                const Spacer(),
                FilledButton(
                  onPressed: _save,
                  style: FilledButton.styleFrom(backgroundColor: CardColors.ink, foregroundColor: color),
                  child: const Text('Готово'),
                ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}

/// Одиннадцать цветов Google Календаря.
class _ColorPicker extends StatelessWidget {
  const _ColorPicker({required this.selected, required this.onSelected});

  final int selected;
  final ValueChanged<int> onSelected;

  @override
  Widget build(BuildContext context) => SizedBox(
    height: 48,
    child: ListView.separated(
      scrollDirection: Axis.horizontal,
      itemCount: CardColors.byId.length - 1,
      separatorBuilder: (_, _) => const SizedBox(width: 4),
      itemBuilder: (context, index) {
        final colorId = index + 1;
        final isSelected = colorId == selected;
        return Pressable(
          label: 'Цвет $colorId${isSelected ? ', выбран' : ''}',
          onTap: () => onSelected(colorId),
          child: SizedBox.square(
            dimension: 48,
            child: Center(
              child: Container(
                width: 36,
                height: 36,
                decoration: BoxDecoration(
                  color: CardColors.byId[colorId],
                  shape: BoxShape.circle,
                  border: Border.all(color: CardColors.ink, width: isSelected ? 3 : 1),
                ),
              ),
            ),
          ),
        );
      },
    ),
  );
}
