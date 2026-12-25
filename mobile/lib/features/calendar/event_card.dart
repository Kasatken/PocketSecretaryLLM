import 'dart:async';

import 'package:flutter/services.dart';
import 'package:material_ui/material_ui.dart';

import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/motion.dart';
import '../../design/soft_shadow.dart';
import '../../design/stitches.dart';
import '../../design/typography.dart';
import '../../models/calendar_event.dart';
import 'check_button.dart';
import 'timeline.dart';

/// Карточка дела в списке дня.
///
/// Нажали на пуговицу — карточка ныряет в карман, а соседние смыкаются. Отметку сохраняет [onToggleDone],
/// его вызываем, когда карточка уже скрылась: иначе список перестроился бы посреди полёта.
class EventCard extends StatefulWidget {
  const EventCard({
    super.key,
    required this.event,
    required this.state,
    required this.now,
    required this.onTap,
    required this.onToggleDone,
    required this.onMoveToTomorrow,
    this.isDivingWhenDone = true,
    this.isCovered = false,
  });

  final CalendarEvent event;
  final EventState state;
  final DateTime now;
  final VoidCallback onTap;
  final VoidCallback onToggleDone;
  final VoidCallback onMoveToTomorrow;

  /// Сегодня сделанное уходит в карман, а в календаре остаётся на месте зачёркнутым.
  final bool isDivingWhenDone;

  /// Нижний край прикрыт следующей карточкой: содержимое поднимаем выше.
  final bool isCovered;
  static const coveredHeight = 10.0;

  @override
  State<EventCard> createState() => _EventCardState();
}

class _EventCardState extends State<EventCard> with SingleTickerProviderStateMixin {
  late final _dive = AnimationController(vsync: this, duration: const Duration(milliseconds: 420));
  late final _fall = CurvedAnimation(parent: _dive, curve: Curves.easeInCubic);
  late final _collapse = CurvedAnimation(
    parent: _dive,
    curve: const Interval(0.35, 1, curve: Motion.curve),
  );

  @override
  void dispose() {
    _fall.dispose();
    _collapse.dispose();
    _dive.dispose();
    super.dispose();
  }

  Future<void> _toggleDone() async {
    if (_dive.isAnimating) return;
    unawaited(HapticFeedback.mediumImpact());
    final isDiving = widget.isDivingWhenDone && !widget.event.isDone && !Motion.isReduced(context);
    if (isDiving) {
      setState(() => _distance = _distanceToPocket()); // пуговица застёгивается, и карточка срывается с места
      await _dive.forward();
    }
    if (!mounted) return;
    widget.onToggleDone();
  }

  /// Сколько карточке лететь до кармана. null — она лежит на месте.
  double? _distance;

  double _distanceToPocket() {
    final box = context.findRenderObject()! as RenderBox;
    return MediaQuery.sizeOf(context).height - box.localToGlobal(Offset.zero).dy;
  }

  @override
  Widget build(BuildContext context) => AnimatedBuilder(
    animation: _dive,
    // Карточка рисуется один раз в свой слой. Пока она летит, видеокарта лишь двигает готовую картинку.
    child: RepaintBoundary(
      child: _CardFace(card: widget, isPressedDone: _distance != null, onToggleDone: _toggleDone),
    ),
    builder: (context, face) {
      final distance = _distance;
      if (distance == null) return face!;
      return Align(
        alignment: Alignment.topCenter,
        heightFactor: 1 - _collapse.value,
        child: Transform.translate(
          offset: Offset(0, distance * _fall.value),
          child: Transform.rotate(
            angle: -0.06 * _fall.value,
            child: Transform.scale(scale: 1 - 0.35 * _fall.value, child: face),
          ),
        ),
      );
    },
  );
}

/// Сама карточка: отрывной корешок со временем, название и пуговица.
class _CardFace extends StatelessWidget {
  const _CardFace({required this.card, required this.isPressedDone, required this.onToggleDone});

  final EventCard card;
  final bool isPressedDone;
  final VoidCallback onToggleDone;

  static const _radius = 20.0;

  /// Вторая тень падает вверх: по ней видно, где кончается прикрытая карточка, даже если цвет у них один.
  static final _shadow = ShadowImage(
    radius: _radius,
    shadows: const [
      BoxShadow(color: Color(0x73050F0B), offset: Offset(0, 5), blurRadius: 10, spreadRadius: -4),
      BoxShadow(color: Color(0x40050F0B), offset: Offset(0, -2), blurRadius: 5, spreadRadius: -2),
    ],
  );
  static const _timeWidth = 62.0;

  @override
  Widget build(BuildContext context) {
    final event = card.event;
    final state = card.state;
    final isCurrent = state == EventState.current;
    final color = _color(context);

    return SoftShadow(
      shadow: _shadow,
      child: DecoratedBox(
        decoration: BoxDecoration(color: color, borderRadius: BorderRadius.circular(_radius)),
        child: CustomPaint(
          foregroundPainter: isCurrent
              ? StitchPainter(color: CardColors.ink, radius: _radius, strokeWidth: 3, share: _elapsedShare)
              : null,
          child: ConstrainedBox(
            constraints: BoxConstraints(minHeight: _minHeight),
            child: Padding(
              padding: EdgeInsets.only(bottom: card.isCovered ? EventCard.coveredHeight : 0),
              child: Row(
                children: [
                  Expanded(
                    child: Semantics(
                      button: true,
                      hint: 'Открыть дело',
                      child: GestureDetector(
                        behavior: HitTestBehavior.opaque,
                        onTap: card.onTap,
                        child: Row(
                          children: [
                            const SizedBox(width: 12), // слева по краю идёт строчка
                            SizedBox(
                              width: _timeWidth,
                              child: Text(clock(event.start), style: displayStyle(24, color: CardColors.ink)),
                            ),
                            const _Perforation(),
                            const SizedBox(width: 14),
                            Expanded(child: _titleAndMeta(isCurrent)),
                          ],
                        ),
                      ),
                    ),
                  ),
                  if (state == EventState.missed) _MoveButton(onTap: card.onMoveToTomorrow),
                  CheckButton(
                    isChecked: event.isDone || isPressedDone,
                    cardColor: color,
                    label: event.isDone ? 'Снять отметку: ${event.title}' : 'Сделано: ${event.title}',
                    onTap: onToggleDone,
                  ),
                  const SizedBox(width: 6),
                ],
              ),
            ),
          ),
        ),
      ),
    );
  }

  Widget _titleAndMeta(bool isCurrent) => Padding(
    padding: const EdgeInsets.symmetric(vertical: 12),
    child: Column(
      mainAxisAlignment: MainAxisAlignment.center,
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        Text(
          card.event.title,
          maxLines: 3,
          overflow: TextOverflow.ellipsis,
          style: displayStyle(
            isCurrent ? 34 : 25,
            color: CardColors.ink,
            weight: FontWeight.w900,
          ).copyWith(decoration: card.event.isDone ? TextDecoration.lineThrough : null, decorationThickness: 2),
        ),
        const SizedBox(height: 3),
        Text(
          _meta,
          style: const TextStyle(color: CardColors.ink, fontSize: 14, fontWeight: FontWeight.w500, height: 1.25),
        ),
      ],
    ),
  );

  String get _meta {
    final event = card.event;
    return switch (card.state) {
      EventState.current => 'до ${clock(event.end)}, ещё ${durationText(event.end.difference(card.now).inMinutes + 1)}',
      EventState.missed => 'закончилось в ${clock(event.end)}, не отмечено',
      EventState.upcoming || EventState.done => durationText(event.minutes),
    };
  }

  /// Длинное дело занимает больше места, но не настолько, чтобы вытеснить остальные.
  double get _minHeight {
    final height = (62 + card.event.minutes * 0.62).clamp(72, 168).toDouble();
    return card.state == EventState.current && height < 128 ? 128 : height;
  }

  double get _elapsedShare {
    final event = card.event;
    return card.now.difference(event.start).inSeconds / event.end.difference(event.start).inSeconds;
  }

  /// Пропущенное дело выцветает к цвету ткани.
  Color _color(BuildContext context) {
    final color = CardColors.byId[card.event.colorId];
    return card.state == EventState.missed ? Color.lerp(color, context.fabric.groundHigh, 0.34)! : color;
  }
}

/// Линия отрыва между временем и названием.
class _Perforation extends StatelessWidget {
  const _Perforation();

  @override
  Widget build(BuildContext context) => const CustomPaint(size: Size(3, 58), painter: _PerforationPainter());
}

class _PerforationPainter extends CustomPainter {
  const _PerforationPainter();

  @override
  void paint(Canvas canvas, Size size) {
    final hole = Paint()..color = CardColors.ink.withValues(alpha: 0.42);
    for (var y = 4.0; y < size.height; y += 9) {
      canvas.drawCircle(Offset(size.width / 2, y), 1.6, hole);
    }
  }

  @override
  bool shouldRepaint(_PerforationPainter old) => false;
}

class _MoveButton extends StatelessWidget {
  const _MoveButton({required this.onTap});

  final VoidCallback onTap;

  @override
  Widget build(BuildContext context) => TextButton(
    onPressed: onTap,
    style: TextButton.styleFrom(
      foregroundColor: CardColors.ink,
      backgroundColor: CardColors.ink.withValues(alpha: 0.12),
      padding: const EdgeInsets.symmetric(horizontal: 12),
      minimumSize: const Size(0, 44),
    ),
    child: const Text('На завтра'),
  );
}
