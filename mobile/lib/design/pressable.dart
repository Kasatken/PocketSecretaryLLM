import 'package:flutter/widgets.dart';

import 'motion.dart';

/// Предмет, который чуть проминается под пальцем.
class Pressable extends StatefulWidget {
  const Pressable({super.key, required this.child, required this.onTap, this.label, this.pressedScale = 0.96});

  final Widget child;
  final VoidCallback? onTap;

  /// Что прочитает экранный диктор. Не нужно, если внутри уже есть понятный текст.
  final String? label;
  final double pressedScale;

  @override
  State<Pressable> createState() => _PressableState();
}

class _PressableState extends State<Pressable> {
  bool _isPressed = false;

  void _setPressed(bool value) => setState(() => _isPressed = value);

  @override
  Widget build(BuildContext context) {
    final isEnabled = widget.onTap != null;
    return Semantics(
      button: true,
      enabled: isEnabled,
      label: widget.label,
      excludeSemantics: widget.label != null,
      onTap: widget.onTap,
      child: GestureDetector(
        behavior: HitTestBehavior.opaque,
        onTap: widget.onTap,
        onTapDown: isEnabled ? (_) => _setPressed(true) : null,
        onTapUp: isEnabled ? (_) => _setPressed(false) : null,
        onTapCancel: isEnabled ? () => _setPressed(false) : null,
        child: AnimatedScale(scale: _isPressed ? widget.pressedScale : 1, duration: Motion.press, child: widget.child),
      ),
    );
  }
}
