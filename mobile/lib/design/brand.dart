import 'package:flutter/widgets.dart';

/// Логотип: карман, из которого выглядывает календарь.
class Brand extends StatelessWidget {
  const Brand({super.key, this.height = 176});

  final double height;

  @override
  Widget build(BuildContext context) =>
      Image.asset('assets/images/logo.webp', height: height, semanticLabel: 'Карманный секретарь');
}
