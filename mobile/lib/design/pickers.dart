import 'package:material_ui/material_ui.dart';

import '../core/dates.dart';
import 'fabric.dart';

/// Окна выбора дня, времени и длительности. Все возвращают null, если человек передумал.

Future<DateTime?> pickDay(BuildContext context, DateTime initial) {
  final today = startOfDay(DateTime.now());
  final first = initial.isBefore(today) ? initial : today;
  return showDatePicker(context: context, initialDate: initial, firstDate: first, lastDate: addDays(today, 730));
}

/// Возвращает время как «15:30».
Future<String?> pickTime(BuildContext context, String initial) async {
  final minutes = minutesFromClock(initial);
  final picked = await showTimePicker(
    context: context,
    initialTime: TimeOfDay(hour: minutes ~/ 60, minute: minutes % 60),
  );
  return picked == null ? null : clockOfMinutes(picked.hour * 60 + picked.minute);
}

Future<int?> pickDuration(BuildContext context, int current) => showModalBottomSheet<int>(
  context: context,
  backgroundColor: Paper.color,
  builder: (context) => SafeArea(
    child: Padding(
      padding: const EdgeInsets.fromLTRB(20, 24, 20, 20),
      child: Wrap(
        spacing: 8,
        runSpacing: 8,
        children: [
          for (final minutes in {..._durations, current}.toList()..sort())
            ChoiceChip(
              label: Text(durationText(minutes)),
              selected: minutes == current,
              onSelected: (_) => Navigator.pop(context, minutes),
            ),
        ],
      ),
    ),
  ),
);

const _durations = [15, 30, 45, 60, 90, 120, 180, 240];
