import 'package:material_ui/material_ui.dart';

import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';
import '../../models/calendar_event.dart';

/// Сделанные за день торчат из кармана корешками. Нажали — карточки возвращаются в день посмотреть.
class DoneTabs extends StatelessWidget {
  const DoneTabs({super.key, required this.done, required this.isShown, required this.onTap});

  final List<CalendarEvent> done;

  /// Сделанное сейчас разложено в дне.
  final bool isShown;
  final VoidCallback onTap;

  /// Больше корешков в кармане не поместится: остальное скажет число.
  static const _maxTabs = 6;

  @override
  Widget build(BuildContext context) {
    if (done.isEmpty) return const SizedBox.shrink();
    final fabric = context.fabric;
    final count = plural(done.length, 'дело', 'дела', 'дел');
    return Align(
      alignment: Alignment.bottomLeft,
      heightFactor: 1,
      child: Pressable(
        label: isShown ? 'Убрать сделанное в карман' : 'Показать сделанное: $count',
        onTap: onTap,
        child: SizedBox(
          height: 44,
          child: Row(
            mainAxisSize: MainAxisSize.min,
            crossAxisAlignment: CrossAxisAlignment.end,
            children: [
              const SizedBox(width: 34),
              for (final (index, event) in done.reversed.take(_maxTabs).indexed)
                Container(
                  width: 26,
                  height: isShown ? 8 : 16 + index % 3 * 4,
                  margin: const EdgeInsets.only(right: 3),
                  decoration: BoxDecoration(
                    color: CardColors.byId[event.colorId],
                    borderRadius: const BorderRadius.vertical(top: Radius.circular(6)),
                  ),
                ),
              // Ярлычок из джинсы: под ним проезжают яркие карточки, и без фона подпись терялась бы.
              Container(
                padding: const EdgeInsets.fromLTRB(10, 5, 10, 4),
                decoration: BoxDecoration(
                  color: fabric.denimHigh,
                  borderRadius: const BorderRadius.vertical(top: Radius.circular(8)),
                ),
                child: Text(
                  isShown ? 'Убрать' : 'Сделано ${done.length}',
                  style: displayStyle(19, color: fabric.onDenim),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
