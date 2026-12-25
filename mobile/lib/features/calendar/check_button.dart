import 'package:material_ui/material_ui.dart';

import '../../design/fabric.dart';
import '../../design/motion.dart';
import '../../design/pressable.dart';

/// Пуговица на карточке. Нажали — застегнули: круг заливается чернилами, внутри прорисовывается галочка.
class CheckButton extends StatelessWidget {
  const CheckButton({
    super.key,
    required this.isChecked,
    required this.cardColor,
    required this.label,
    required this.onTap,
  });

  final bool isChecked;
  final Color cardColor;
  final String label;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => Pressable(
    label: label,
    pressedScale: 0.84,
    onTap: onTap,
    // Нажимать легко и пальцем: область больше рисунка.
    child: SizedBox.square(
      dimension: 52,
      child: Center(
        child: TweenAnimationBuilder<double>(
          tween: Tween(end: isChecked ? 1 : 0),
          duration: Motion.fade,
          builder: (context, share, _) =>
              CustomPaint(size: const Size.square(36), painter: _ButtonPainter(share, cardColor)),
        ),
      ),
    ),
  );
}

class _ButtonPainter extends CustomPainter {
  const _ButtonPainter(this.share, this.cardColor);

  /// Насколько пуговица застёгнута, от 0 до 1.
  final double share;
  final Color cardColor;

  @override
  void paint(Canvas canvas, Size size) {
    final center = size.center(Offset.zero);
    final radius = size.width / 2 - 1.25;
    final ink = Paint()..color = CardColors.ink;
    canvas
      ..drawCircle(center, radius * share, ink)
      ..drawCircle(
        center,
        radius,
        ink
          ..style = PaintingStyle.stroke
          ..strokeWidth = 2.5,
      );
    if (share == 0) return;

    final tick = Path()
      ..moveTo(size.width * 0.28, size.height * 0.52)
      ..lineTo(size.width * 0.43, size.height * 0.67)
      ..lineTo(size.width * 0.73, size.height * 0.34);
    final metric = tick.computeMetrics().first;
    canvas.drawPath(
      metric.extractPath(0, metric.length * share),
      Paint()
        ..color = cardColor
        ..style = PaintingStyle.stroke
        ..strokeWidth = 4
        ..strokeCap = StrokeCap.round
        ..strokeJoin = StrokeJoin.round,
    );
  }

  @override
  bool shouldRepaint(_ButtonPainter old) => old.share != share || old.cardColor != cardColor;
}
