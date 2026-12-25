import 'package:material_ui/material_ui.dart';

import 'fabric.dart';
import 'pressable.dart';
import 'stitches.dart';
import 'typography.dart';

/// Бирка на карточке: день, время или длительность. Нажали — можно поправить.
///
/// Чего человек не говорил, то только намечено пунктиром: это догадка.
class TagChip extends StatelessWidget {
  const TagChip({super.key, required this.text, required this.cardColor, required this.onTap, this.isKnown = true});

  final String text;
  final Color cardColor;
  final bool isKnown;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Pressable(
    onTap: onTap,
    child: CustomPaint(
      foregroundPainter: isKnown
          ? null
          : StitchPainter(color: CardColors.ink.withValues(alpha: 0.5), radius: 10, inset: 1),
      child: Container(
        constraints: const BoxConstraints(minHeight: 40),
        padding: const EdgeInsets.symmetric(horizontal: 12),
        decoration: BoxDecoration(color: isKnown ? CardColors.ink : null, borderRadius: BorderRadius.circular(10)),
        child: Center(
          widthFactor: 1,
          child: Text(
            text,
            style: displayStyle(20, color: isKnown ? cardColor : CardColors.ink, weight: FontWeight.w700),
          ),
        ),
      ),
    ),
  );
}
