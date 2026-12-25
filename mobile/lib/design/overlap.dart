import 'package:flutter/rendering.dart';
import 'package:flutter/widgets.dart';

/// Прячет нижний край [child] под следующий виджет: так карточки лежат внахлёст, а листок торчит из кармана.
///
/// Готового виджета для этого нет: отрицательных отступов во Flutter не бывает. Приём простой — рисуем ребёнка
/// целиком, но сообщаем родителю высоту на [amount] меньше.
class Overlap extends SingleChildRenderObjectWidget {
  const Overlap({super.key, required this.amount, required Widget super.child});

  final double amount;

  @override
  RenderObject createRenderObject(BuildContext context) => _RenderOverlap(amount);

  @override
  void updateRenderObject(BuildContext context, RenderObject renderObject) =>
      (renderObject as _RenderOverlap).amount = amount;
}

class _RenderOverlap extends RenderProxyBox {
  _RenderOverlap(this._amount);

  double _amount;
  set amount(double value) {
    if (value == _amount) return;
    _amount = value;
    markNeedsLayout();
  }

  @override
  void performLayout() {
    final child = this.child!
      ..layout(constraints.loosen().copyWith(minWidth: constraints.minWidth), parentUsesSize: true);
    size = constraints.constrain(Size(child.size.width, (child.size.height - _amount).clamp(0, double.infinity)));
  }
}
