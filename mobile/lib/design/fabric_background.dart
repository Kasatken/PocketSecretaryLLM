import 'dart:ui' as ui;

import 'package:flutter/widgets.dart';

import 'fabric.dart';

/// Фон экрана — ткань: цвет с потёртостью посередине и диагональное плетение поверх.
///
/// Ткань не меняется, а кадров в секунду бывает 60 и больше. Поэтому она рисуется один раз в картинку
/// размером с экран, и дальше видеокарта только копирует её.
class FabricBackground extends StatelessWidget {
  const FabricBackground({super.key, required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) =>
      CustomPaint(painter: _FabricPainter(context.fabric, MediaQuery.devicePixelRatioOf(context)), child: child);
}

class _FabricPainter extends CustomPainter {
  const _FabricPainter(this.fabric, this.pixelRatio);

  final Fabric fabric;
  final double pixelRatio;

  /// Картинка нужна одна: на экране всегда одна ткань и один размер.
  static ui.Image? _image;
  static (Fabric, Size, double)? _imageOf;

  @override
  void paint(Canvas canvas, Size size) {
    if (size.isEmpty) return;
    final wanted = (fabric, size, pixelRatio);
    if (_imageOf != wanted) {
      _image?.dispose();
      _image = _weave(size);
      _imageOf = wanted;
    }
    final image = _image!;
    canvas.drawImageRect(
      image,
      Offset.zero & Size(image.width.toDouble(), image.height.toDouble()),
      Offset.zero & size,
      Paint()..blendMode = BlendMode.src, // под тканью ничего нет, смешивать не с чем
    );
  }

  ui.Image _weave(Size size) {
    final recorder = ui.PictureRecorder();
    final canvas = Canvas(recorder)..scale(pixelRatio);
    final screen = Offset.zero & size;
    final color = RadialGradient(
      center: const Alignment(-0.16, -0.48),
      radius: 1.4,
      colors: [fabric.groundHigh, fabric.ground, fabric.groundLow],
      stops: const [0, 0.52, 1],
    );
    canvas
      ..clipRect(screen)
      ..drawRect(screen, Paint()..shader = color.createShader(screen));

    // Плетение: светлая и тёмная нити через каждые четыре точки, с наклоном два к одному.
    final light = Path();
    final dark = Path();
    final lean = size.height / 2;
    for (var x = -lean; x < size.width; x += 4) {
      light
        ..moveTo(x, size.height)
        ..lineTo(x + lean, 0);
      dark
        ..moveTo(x + 2, size.height)
        ..lineTo(x + 2 + lean, 0);
    }
    Paint thread(Color color) => Paint()
      ..color = color
      ..style = PaintingStyle.stroke
      ..strokeWidth = 1;
    canvas
      ..drawPath(light, thread(const Color(0x0FFFFFFF)))
      ..drawPath(dark, thread(const Color(0x14000000)));
    return recorder.endRecording().toImageSync((size.width * pixelRatio).round(), (size.height * pixelRatio).round());
  }

  @override
  bool shouldRepaint(_FabricPainter old) => old.fabric != fabric || old.pixelRatio != pixelRatio;
}
