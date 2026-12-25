import 'package:flutter/widgets.dart';

/// Всё движение приложения. Предметы не появляются и не исчезают: они откуда-то приходят и куда-то уходят.
abstract final class Motion {
  static const press = Duration(milliseconds: 110);
  static const fade = Duration(milliseconds: 160);
  static const quick = Duration(milliseconds: 300);
  static const spring = Duration(milliseconds: 520);

  /// Быстро трогается и мягко останавливается — как пружина без отскока.
  static const curve = Cubic(0.2, 0.8, 0.2, 1);

  /// Чуть пролетает мимо и возвращается: для карточек, которые вылетают из кармана.
  static const lively = Cubic(0.3, 1.15, 0.5, 1);

  /// Человек попросил систему убрать анимации.
  static bool isReduced(BuildContext context) => MediaQuery.disableAnimationsOf(context);
}

/// Карточка поднимается из кармана на своё место. Анимация играет один раз, при первом показе.
class RiseFromPocket extends StatefulWidget {
  const RiseFromPocket({super.key, required this.child, this.order = 0, this.isEnabled = true});

  final Widget child;

  /// Место в очереди: карточки поднимаются одна за другой.
  final int order;
  final bool isEnabled;

  @override
  State<RiseFromPocket> createState() => _RiseFromPocketState();
}

class _RiseFromPocketState extends State<RiseFromPocket> with SingleTickerProviderStateMixin {
  static const _step = Duration(milliseconds: 45);

  /// Дальше восьмой карточки ждать очереди незачем: она всё равно ниже экрана.
  late final Duration _delay = _step * widget.order.clamp(0, 8);
  late final _controller = AnimationController(vsync: this, duration: Motion.spring + _delay);
  late final _rise = CurvedAnimation(
    parent: _controller,
    curve: Interval(_delay.inMilliseconds / _controller.duration!.inMilliseconds, 1, curve: Motion.lively),
  );
  bool _isStarted = false;

  @override
  void didChangeDependencies() {
    super.didChangeDependencies();
    if (_isStarted) return;
    _isStarted = true;
    if (widget.isEnabled && !Motion.isReduced(context)) {
      _controller.forward();
    } else {
      _controller.value = 1;
    }
  }

  @override
  void dispose() {
    _rise.dispose();
    _controller.dispose();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
    animation: _rise,
    child: widget.child,
    // Только сдвиг: в начале пути карточка целиком ниже экрана, за карманом. Проявлять её из прозрачности
    // не нужно — и видеокарте не приходится собирать каждую карточку в отдельном буфере.
    builder: (context, child) =>
        Transform.translate(offset: Offset(0, (1 - _rise.value) * MediaQuery.sizeOf(context).height), child: child),
  );
}
