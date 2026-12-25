import 'package:material_ui/material_ui.dart';

import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/stitches.dart';
import '../../design/typography.dart';
import '../../models/calendar_event.dart';

/// Прорезь в стопке карточек: сюда можно вложить дело.
class FreeSlot extends StatelessWidget {
  const FreeSlot({super.key, required this.label, required this.onTap, this.time});

  /// «09:00» — с какого часа свободно.
  final String? time;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    return Pressable(
      onTap: onTap,
      child: DecoratedBox(
        decoration: BoxDecoration(color: fabric.slot, borderRadius: BorderRadius.circular(20)),
        child: CustomPaint(
          painter: StitchPainter(color: fabric.action.withValues(alpha: 0.4), radius: 20),
          child: ConstrainedBox(
            constraints: const BoxConstraints(minHeight: 54),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 16),
              child: Row(
                children: [
                  if (time case final time?)
                    SizedBox(
                      width: 66,
                      child: Text(time, style: displayStyle(22, color: fabric.ink2)),
                    ),
                  Expanded(
                    child: Text(
                      label,
                      style: TextStyle(color: fabric.ink2, fontWeight: FontWeight.w500),
                    ),
                  ),
                  Icon(Icons.add_rounded, color: fabric.action, size: 20),
                  const SizedBox(width: 4),
                  Text('Занять', style: displayStyle(21, color: fabric.action)),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }
}

/// «Сейчас» — латунная молния поперёк стопки. На собачке написано время.
class NowZipper extends StatelessWidget {
  const NowZipper({super.key, required this.now});

  final DateTime now;

  @override
  Widget build(BuildContext context) => Semantics(
    label: 'Сейчас ${clock(now)}',
    excludeSemantics: true,
    child: SizedBox(
      height: 32,
      child: Stack(
        alignment: Alignment.centerLeft,
        children: [
          const Center(
            child: SizedBox(
              height: 8,
              width: double.infinity,
              child: DecoratedBox(decoration: _teeth),
            ),
          ),
          Padding(
            padding: const EdgeInsets.only(left: 14),
            child: DecoratedBox(
              decoration: _slider,
              child: Padding(
                padding: const EdgeInsets.fromLTRB(11, 4, 11, 4),
                child: Text(
                  clock(now),
                  style: displayStyle(22, color: Brass.ink, weight: FontWeight.w900),
                ),
              ),
            ),
          ),
        ],
      ),
    ),
  );

  /// Зубцы: четыре полоски латуни, повторённые по всей длине.
  static const _teeth = BoxDecoration(
    borderRadius: BorderRadius.all(Radius.circular(4)),
    gradient: LinearGradient(
      end: Alignment(-0.955, 0),
      tileMode: TileMode.repeated,
      colors: [Brass.light, Brass.light, Brass.dark, Brass.dark, Brass.base, Brass.base, Brass.groove, Brass.groove],
      stops: [0, 0.38, 0.38, 0.5, 0.5, 0.88, 0.88, 1],
    ),
  );

  static const _slider = BoxDecoration(
    borderRadius: BorderRadius.all(Radius.circular(8)),
    gradient: LinearGradient(
      begin: Alignment.topCenter,
      end: Alignment.bottomCenter,
      colors: [Brass.light, Brass.base, Brass.dark],
    ),
    boxShadow: [BoxShadow(color: Color(0x80050F0B), offset: Offset(0, 3), blurRadius: 6)],
  );
}

/// Перерыв — не карточка, а тонкая строка между ними.
class BreakLine extends StatelessWidget {
  const BreakLine({super.key, required this.event});

  final CalendarEvent event;

  @override
  Widget build(BuildContext context) {
    final color = context.fabric.ink2;
    return Padding(
      padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 6),
      child: Row(
        children: [
          SizedBox(
            width: 66,
            child: Text(clock(event.start), style: displayStyle(21, color: color)),
          ),
          Text(event.title, style: displayStyle(21, color: color)),
          const SizedBox(width: 8),
          Text(durationText(event.minutes), style: TextStyle(color: color, fontSize: 14)),
        ],
      ),
    );
  }
}

/// Дела на весь день — ярлычки над стопкой.
class AllDayTags extends StatelessWidget {
  const AllDayTags({super.key, required this.events, required this.onTap});

  final List<CalendarEvent> events;
  final void Function(CalendarEvent) onTap;

  @override
  Widget build(BuildContext context) => Wrap(
    spacing: 8,
    runSpacing: 8,
    children: [
      for (final event in events)
        Pressable(
          onTap: () => onTap(event),
          child: Container(
            constraints: const BoxConstraints(minHeight: 44),
            padding: const EdgeInsets.symmetric(horizontal: 16, vertical: 10),
            decoration: ShapeDecoration(color: CardColors.byId[event.colorId], shape: const StadiumBorder()),
            child: Text(
              event.title,
              style: displayStyle(
                21,
                color: CardColors.ink,
              ).copyWith(decoration: event.isDone ? TextDecoration.lineThrough : null),
            ),
          ),
        ),
    ],
  );
}
