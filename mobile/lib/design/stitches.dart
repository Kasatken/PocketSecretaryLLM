import 'package:flutter/widgets.dart';

/// Строчка — пунктир по краю вещи. Ею прошиты карман, свободное время и карточка идущего дела.
class StitchPainter extends CustomPainter {
  const StitchPainter({
    required this.color,
    required this.radius,
    this.inset = 5,
    this.strokeWidth = 2,
    this.share = 1,
    this.isOpenBelow = false,
  });

  final Color color;

  /// Скругление самой вещи; строчка идёт внутри и скругляется чуть меньше.
  final double radius;
  final double inset;
  final double strokeWidth;

  /// Какая часть контура прошита, от 0 до 1.
  final double share;

  /// Карман прошит с трёх сторон: снизу он уходит за край экрана.
  final bool isOpenBelow;

  static const _stitch = 9.0;
  static const _gap = 6.0;

  @override
  void paint(Canvas canvas, Size size) {
    final metric = _outline(size).computeMetrics().first;
    final end = metric.length * share.clamp(0, 1);
    final stitches = Path();
    for (var at = 0.0; at < end; at += _stitch + _gap) {
      final stitchEnd = at + _stitch < end ? at + _stitch : end;
      stitches.addPath(metric.extractPath(at, stitchEnd), Offset.zero);
    }
    canvas.drawPath(
      stitches,
      Paint()
        ..color = color
        ..strokeWidth = strokeWidth
        ..style = PaintingStyle.stroke,
    );
  }

  /// Контур по часовой стрелке. Закрытый начинается в левом верхнем углу, открытый снизу — в левом нижнем.
  Path _outline(Size size) {
    final left = inset;
    final top = inset;
    final right = size.width - inset;
    final bottom = isOpenBelow ? size.height : size.height - inset;
    final corner = Radius.circular((radius - inset).clamp(0, size.shortestSide / 2 - inset));
    final r = corner.x;
    final path = Path();
    if (isOpenBelow) {
      path
        ..moveTo(left, bottom)
        ..lineTo(left, top + r)
        ..arcToPoint(Offset(left + r, top), radius: corner);
    } else {
      path.moveTo(left + r, top);
    }
    path
      ..lineTo(right - r, top)
      ..arcToPoint(Offset(right, top + r), radius: corner);
    if (isOpenBelow) return path..lineTo(right, bottom);
    return path
      ..lineTo(right, bottom - r)
      ..arcToPoint(Offset(right - r, bottom), radius: corner)
      ..lineTo(left + r, bottom)
      ..arcToPoint(Offset(left, bottom - r), radius: corner)
      ..lineTo(left, top + r)
      ..arcToPoint(Offset(left + r, top), radius: corner);
  }

  @override
  bool shouldRepaint(StitchPainter old) =>
      old.color != color ||
      old.share != share ||
      old.radius != radius ||
      old.inset != inset ||
      old.strokeWidth != strokeWidth ||
      old.isOpenBelow != isOpenBelow;
}
