import 'package:material_ui/material_ui.dart';

import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';
import 'home_navigation.dart';

/// Разделы на закрытом кармане и большая кнопка «добавить дело».
class HomeTabs extends StatelessWidget {
  const HomeTabs({super.key, required this.current, required this.onSelected, required this.onAdd});

  final HomeTab current;
  final ValueChanged<HomeTab> onSelected;
  final VoidCallback onAdd;

  @override
  Widget build(BuildContext context) => MediaQuery.withClampedTextScaling(
    maxScaleFactor: maxCompactTextScale,
    child: Builder(builder: _row),
  );

  Widget _row(BuildContext context) => Row(
    children: [
      for (final (tab, icon, label) in const [
        (HomeTab.today, Icons.wb_sunny_outlined, 'Сегодня'),
        (HomeTab.calendar, Icons.calendar_today_outlined, 'Календарь'),
        (HomeTab.profile, Icons.person_outline_rounded, 'Профиль'),
      ])
        Expanded(child: _tab(context, tab, icon, label)),
      const SizedBox(width: 8),
      _addButton(context),
    ],
  );

  Widget _tab(BuildContext context, HomeTab tab, IconData icon, String label) {
    final isSelected = tab == current;
    final color = isSelected ? context.fabric.thread : context.fabric.onDenim2;
    return Semantics(
      selected: isSelected,
      child: Pressable(
        onTap: () => onSelected(tab),
        child: SizedBox(
          height: 56,
          child: Column(
            mainAxisAlignment: MainAxisAlignment.center,
            spacing: 3,
            children: [
              Icon(icon, color: color, size: 23),
              Text(
                label,
                maxLines: 1,
                style: TextStyle(
                  color: color,
                  fontSize: 13,
                  fontWeight: isSelected ? FontWeight.w700 : FontWeight.w500,
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }

  Widget _addButton(BuildContext context) {
    final fabric = context.fabric;
    return Pressable(
      label: 'Добавить дело',
      pressedScale: 0.92,
      onTap: onAdd,
      child: Container(
        width: 56,
        height: 56,
        decoration: BoxDecoration(color: fabric.thread, shape: BoxShape.circle),
        child: Icon(Icons.add_rounded, color: fabric.onThread, size: 32),
      ),
    );
  }
}
