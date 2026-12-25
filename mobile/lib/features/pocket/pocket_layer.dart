import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../design/app_theme.dart';
import '../../design/fabric.dart';
import '../../design/motion.dart';
import '../../design/overlap.dart';
import '../../design/soft_shadow.dart';
import '../../design/stitches.dart';
import 'composer.dart';
import 'pocket_paper.dart';

/// Карман поверх экрана: снизу джинсовая панель, за её кромкой — бумажный листок.
///
/// Закрытый карман показывает разделы ([closedChild]), открытый — поле ввода.
/// Клавиатура двигает только этот слой: список дел под ним не перестраивается.
class PocketLayer extends StatelessWidget {
  const PocketLayer({super.key, required this.closedChild, required this.tabs});

  final Widget closedChild;

  /// Корешки сделанных дел, торчащие из кармана.
  final Widget tabs;

  /// Сколько места внизу занимает закрытый карман: столько отступа нужно спискам.
  static double heightOf(BuildContext context) => pocketHeight + MediaQuery.viewPaddingOf(context).bottom;

  static const _radius = 24.0;

  /// На сколько листок спрятан за кромку кармана.
  static const _hiddenPaper = 20.0;

  @override
  Widget build(BuildContext context) {
    final pocket = context.services.pocket;
    return ListenableBuilder(
      listenable: pocket,
      builder: (context, _) => PopScope(
        canPop: !pocket.isOpen,
        onPopInvokedWithResult: (didPop, _) {
          if (!didPop) pocket.close(); // кнопка «Назад» сначала закрывает карман
        },
        child: Stack(
          children: [
            _Scrim(isVisible: pocket.isOpen, onTap: pocket.close),
            Align(
              alignment: Alignment.bottomCenter,
              child: _AboveKeyboard(
                child: Column(
                  mainAxisSize: MainAxisSize.min,
                  children: [
                    Flexible(child: _paperOrTabs(context, isOpen: pocket.isOpen)),
                    _Dock(isOpen: pocket.isOpen, child: pocket.isOpen ? const Composer() : closedChild),
                  ],
                ),
              ),
            ),
          ],
        ),
      ),
    );
  }

  Widget _paperOrTabs(BuildContext context, {required bool isOpen}) => AnimatedSwitcher(
    duration: Motion.isReduced(context) ? Duration.zero : Motion.quick,
    switchInCurve: Motion.curve,
    switchOutCurve: Curves.easeInCubic,
    layoutBuilder: (current, previous) => Stack(alignment: Alignment.bottomCenter, children: [...previous, ?current]),
    transitionBuilder: (child, animation) => SlideTransition(
      position: Tween(begin: const Offset(0, 1), end: Offset.zero).animate(animation),
      child: child,
    ),
    child: isOpen
        ? SafeArea(
            bottom: false,
            minimum: const EdgeInsets.only(top: 24),
            child: Padding(
              padding: const EdgeInsets.symmetric(horizontal: 14),
              child: Overlap(
                amount: _hiddenPaper,
                child: AnimatedSize(
                  duration: Motion.quick,
                  curve: Motion.curve,
                  alignment: Alignment.bottomCenter,
                  child: const PocketPaper(),
                ),
              ),
            ),
          )
        : tabs,
  );
}

/// Поднимает карман над клавиатурой.
///
/// Клавиатура выезжает кадр за кадром. Высоту читает только этот виджет, поэтому на каждом кадре меняется
/// один отступ, а сам карман не пересобирается.
class _AboveKeyboard extends StatelessWidget {
  const _AboveKeyboard({required this.child});

  final Widget child;

  @override
  Widget build(BuildContext context) => Padding(
    padding: EdgeInsets.only(bottom: MediaQuery.viewInsetsOf(context).bottom),
    child: child,
  );
}

/// Затемнение под открытым карманом. Нажали мимо — карман закрылся.
class _Scrim extends StatelessWidget {
  const _Scrim({required this.isVisible, required this.onTap});

  final bool isVisible;
  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => BlockSemantics(
    blocking: isVisible, // экранный диктор не должен читать дела под затемнением
    child: IgnorePointer(
      ignoring: !isVisible,
      child: AnimatedOpacity(
        opacity: isVisible ? 1 : 0,
        duration: Motion.fade,
        child: Semantics(
          label: 'Закрыть карман',
          button: true,
          child: GestureDetector(
            onTap: onTap,
            child: const ColoredBox(color: Color(0x8C06120C), child: SizedBox.expand()),
          ),
        ),
      ),
    ),
  );
}

/// Джинсовая панель с двумя скруглёнными углами и строчкой по краю.
class _Dock extends StatelessWidget {
  const _Dock({required this.isOpen, required this.child});

  static final _shadow = ShadowImage(
    radius: PocketLayer._radius,
    shadows: const [BoxShadow(color: Color(0xB3040E09), offset: Offset(0, -6), blurRadius: 14, spreadRadius: -6)],
  );

  final bool isOpen;
  final Widget child;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    // Над клавиатурой безопасная зона не нужна.
    final safeBottom = isOpen ? 0.0 : MediaQuery.viewPaddingOf(context).bottom;
    return SoftShadow(
      shadow: _shadow,
      child: DecoratedBox(
        decoration: BoxDecoration(
          borderRadius: const BorderRadius.vertical(top: Radius.circular(PocketLayer._radius)),
          gradient: LinearGradient(
            begin: Alignment.topCenter,
            end: Alignment.bottomCenter,
            colors: [fabric.denimHigh, fabric.denim],
            stops: const [0, 0.46],
          ),
        ),
        child: CustomPaint(
          painter: StitchPainter(
            color: fabric.thread.withValues(alpha: 0.78),
            radius: PocketLayer._radius,
            isOpenBelow: true,
          ),
          child: Padding(
            padding: EdgeInsets.fromLTRB(14, 14, 14, 10 + safeBottom),
            child: ConstrainedBox(
              constraints: const BoxConstraints(minHeight: 60),
              child: Center(heightFactor: 1, child: child),
            ),
          ),
        ),
      ),
    );
  }
}
