import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/motion.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';

/// Полоска из семи дней. Недели листаются пальцем.
class WeekStrip extends StatefulWidget {
  const WeekStrip({super.key, required this.selected, required this.today, required this.onSelected});

  final DateTime selected;
  final DateTime today;
  final ValueChanged<DateTime> onSelected;

  @override
  State<WeekStrip> createState() => _WeekStripState();
}

class _WeekStripState extends State<WeekStrip> {
  /// Текущая неделя лежит посередине длинной ленты: листать можно и назад, и вперёд.
  static const _middlePage = 5000;

  late final _pages = PageController(initialPage: _pageOf(widget.selected));

  int _pageOf(DateTime day) => _middlePage + daysBetween(startOfWeek(widget.today), startOfWeek(day)) ~/ 7;

  DateTime _mondayOf(int page) => addDays(startOfWeek(widget.today), (page - _middlePage) * 7);

  @override
  void didUpdateWidget(WeekStrip old) {
    super.didUpdateWidget(old);
    final page = _pageOf(widget.selected);
    // День выбрали не на полоске (например, кнопкой «Сегодня») — подъезжаем к его неделе.
    if (old.selected != widget.selected && _pages.hasClients && _pages.page?.round() != page) {
      _pages.animateToPage(page, duration: Motion.quick, curve: Motion.curve);
    }
  }

  @override
  void dispose() {
    _pages.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) {
    final calendar = context.services.calendar;
    return SizedBox(
      height: 76,
      child: MediaQuery.withClampedTextScaling(
        maxScaleFactor: maxCompactTextScale,
        child: PageView.builder(
          controller: _pages,
          onPageChanged: (page) => calendar.loadWeek(_mondayOf(page)),
          itemBuilder: (context, page) {
            final monday = _mondayOf(page);
            return Padding(
              padding: const EdgeInsets.symmetric(horizontal: 8),
              child: Row(children: [for (var i = 0; i < 7; i++) Expanded(child: _day(context, addDays(monday, i)))]),
            );
          },
        ),
      ),
    );
  }

  Widget _day(BuildContext context, DateTime day) {
    final fabric = context.fabric;
    final isSelected = isSameDay(day, widget.selected);
    final isToday = isSameDay(day, widget.today);
    final color = isSelected ? fabric.onAccent : (isToday ? fabric.action : fabric.ink);
    final events = context.services.calendar.eventsOn(day).where((event) => !event.isBreak);
    return Pressable(
      label: '${weekdayName(day)}, ${dayMonth(day)}${isSelected ? ', выбран' : ''}',
      onTap: () => widget.onSelected(day),
      child: AnimatedContainer(
        duration: Motion.fade,
        margin: const EdgeInsets.symmetric(horizontal: 2),
        decoration: BoxDecoration(
          color: isSelected ? fabric.action : fabric.action.withValues(alpha: 0),
          borderRadius: BorderRadius.circular(16),
        ),
        child: Column(
          mainAxisAlignment: MainAxisAlignment.center,
          children: [
            Text(
              weekdayShort(day),
              style: TextStyle(color: color, fontSize: 13, fontWeight: FontWeight.w500),
            ),
            Text('${day.day}', maxLines: 1, softWrap: false, style: displayStyle(28, color: color)),
            const SizedBox(height: 4),
            // Точки цвета дел: видно, какой день занят, ещё до нажатия.
            Row(
              mainAxisAlignment: MainAxisAlignment.center,
              spacing: 2,
              children: [
                const SizedBox(height: 5),
                for (final event in events.take(4))
                  Container(
                    width: 5,
                    height: 5,
                    decoration: BoxDecoration(
                      color: isSelected ? fabric.onAccent : CardColors.byId[event.colorId],
                      shape: BoxShape.circle,
                    ),
                  ),
              ],
            ),
          ],
        ),
      ),
    );
  }
}
