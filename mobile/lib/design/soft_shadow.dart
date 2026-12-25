import 'dart:ui' as ui;

import 'package:flutter/widgets.dart';

/// Мягкая тень вокруг [child], нарисованная заранее.
///
/// Обычная BoxShadow размывается заново в каждом кадре и под каждой карточкой целиком, хотя видно от неё только
/// каёмку. Здесь размытие считается один раз на маленькой картинке, а в кадре мы раскладываем её края:
/// углы как есть, стороны растягиваем, середину под карточкой пропускаем. На слабой видеокарте кадр от этого
/// дешевле примерно на пятую часть.
class SoftShadow extends StatelessWidget {
  const SoftShadow({super.key, required this.shadow, required this.child});

  final ShadowImage shadow;
  final Widget child;

  @override
  Widget build(BuildContext context) => CustomPaint(painter: _SoftShadowPainter(shadow), child: child);
}

/// Готовая картинка тени для предмета со скруглением [radius]. Создаётся один раз, при первом показе.
class ShadowImage {
  ShadowImage({required this.radius, required this.shadows});

  final double radius;
  final List<BoxShadow> shadows;

  /// Насколько тень вылезает за край предмета.
  static const _spill = 16.0;

  /// Тень размыта, поэтому подробность экрана ей не нужна.
  static const _detail = 2.0;

  /// Сторона угла: вылет тени, скругление и запас, чтобы размытие угла не попало на растянутую сторону.
  late final double _corner = _spill + radius + 8;

  /// Между углами — полоска в одну точку, её и растягиваем.
  late final double _side = _corner * 2 + 1;

  late final ui.Image _image = _draw();

  ui.Image _draw() {
    final recorder = ui.PictureRecorder();
    final canvas = Canvas(recorder)..scale(_detail);
    final item = Rect.fromLTWH(_spill, _spill, _side - _spill * 2, _side - _spill * 2);
    for (final shadow in shadows) {
      final shape = item.shift(shadow.offset).inflate(shadow.spreadRadius);
      canvas.drawRRect(RRect.fromRectAndRadius(shape, Radius.circular(radius + shadow.spreadRadius)), shadow.toPaint());
    }
    final pixels = (_side * _detail).round();
    return recorder.endRecording().toImageSync(pixels, pixels);
  }

  void paintAround(Canvas canvas, Rect item) {
    final outer = item.inflate(_spill);
    // Границы трёх столбцов и трёх строк: на картинке и на экране.
    final cuts = [0.0, _corner, _corner + 1, _side];
    final columns = [outer.left, outer.left + _corner, outer.right - _corner, outer.right];
    final rows = [outer.top, outer.top + _corner, outer.bottom - _corner, outer.bottom];
    final paint = Paint()..filterQuality = FilterQuality.low;
    for (var row = 0; row < 3; row++) {
      for (var column = 0; column < 3; column++) {
        if (row == 1 && column == 1) continue; // середину закрывает сам предмет
        canvas.drawImageRect(
          _image,
          Rect.fromLTRB(
            cuts[column] * _detail,
            cuts[row] * _detail,
            cuts[column + 1] * _detail,
            cuts[row + 1] * _detail,
          ),
          Rect.fromLTRB(columns[column], rows[row], columns[column + 1], rows[row + 1]),
          paint,
        );
      }
    }
  }
}

class _SoftShadowPainter extends CustomPainter {
  const _SoftShadowPainter(this.shadow);

  final ShadowImage shadow;

  @override
  void paint(Canvas canvas, Size size) => shadow.paintAround(canvas, Offset.zero & size);

  @override
  bool shouldRepaint(_SoftShadowPainter old) => old.shadow != shadow;
}
