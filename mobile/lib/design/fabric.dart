import 'package:material_ui/material_ui.dart';

/// Ткань, из которой «сшит» экран. Её выбирает человек в профиле.
///
/// Цвета те же, что на сайте (frontend/src/styles/tokens.css). Виджеты берут их через `context.fabric`.
class Fabric extends ThemeExtension<Fabric> {
  const Fabric._({
    required this.id,
    required this.label,
    required this.ground,
    required this.groundHigh,
    required this.groundLow,
    required this.denim,
    required this.denimHigh,
    required this.thread,
    required this.onDenim2,
    required this.ink2,
    this.ink = const Color(0xFFF7F3E3),
    this.accent,
    this.onAccent = const Color(0xFF17211B),
    this.slot = const Color(0x29081810),
    this.isLight = false,
  });

  /// Под этим именем выбор хранится в настройках.
  final String id;
  final String label;

  /// Фон экрана: основной цвет, светлая потёртость и тёмные края.
  final Color ground;
  final Color groundHigh;
  final Color groundLow;

  /// Сам карман внизу экрана.
  final Color denim;
  final Color denimHigh;

  /// Нитка: строчка, кнопки и всё, на что можно нажать на кармане.
  final Color thread;
  final Color onDenim = const Color(0xFFF7F3E3);
  final Color onDenim2;
  final Color onThread = const Color(0xFF17211B);

  /// Текст прямо на ткани: основной и второстепенный.
  final Color ink;
  final Color ink2;

  /// Действие на ткани. На тёмных тканях это нитка, на светлой нитка не читалась бы.
  final Color? accent;
  final Color onAccent;

  /// Прорезь свободного времени: чуть темнее тёмной ткани и чуть светлее светлой.
  final Color slot;
  final bool isLight;

  Color get action => accent ?? thread;

  static const forest = Fabric._(
    id: 'forest',
    label: 'Лесная',
    ground: Color(0xFF184C35),
    groundHigh: Color(0xFF205F43),
    groundLow: Color(0xFF0F3323),
    denim: Color(0xFF0E2B1D),
    denimHigh: Color(0xFF173F2C),
    thread: Color(0xFFD9F26B),
    onDenim2: Color(0xFFB9CFBA),
    ink2: Color(0xFFDBE6D4),
  );

  static const indigo = Fabric._(
    id: 'indigo',
    label: 'Индиго',
    ground: Color(0xFF273C84),
    groundHigh: Color(0xFF324D9F),
    groundLow: Color(0xFF1B2A62),
    denim: Color(0xFF131C44),
    denimHigh: Color(0xFF1E2B61),
    thread: Color(0xFFFFBD68),
    onDenim2: Color(0xFFB9C4EA),
    ink2: Color(0xFFD9DFF3),
  );

  static const black = Fabric._(
    id: 'black',
    label: 'Чёрная',
    ground: Color(0xFF26292C),
    groundHigh: Color(0xFF34383C),
    groundLow: Color(0xFF1B1D20),
    denim: Color(0xFF141618),
    denimHigh: Color(0xFF24272A),
    thread: Color(0xFFFF8A5B),
    onDenim2: Color(0xFFB4B9BB),
    ink2: Color(0xFFD2D4CF),
  );

  /// Небелёный хлопок — светлая ткань с индиговым карманом.
  static const ecru = Fabric._(
    id: 'ecru',
    label: 'Небелёная',
    ground: Color(0xFFE7DFCB),
    groundHigh: Color(0xFFF2ECDD),
    groundLow: Color(0xFFDCD3BA),
    denim: Color(0xFF22357A),
    denimHigh: Color(0xFF30479A),
    thread: Color(0xFFFFB454),
    onDenim2: Color(0xFFB9C4EA),
    ink: Color(0xFF1B2130),
    ink2: Color(0xFF454954),
    accent: Color(0xFF22357A),
    onAccent: Color(0xFFFFF8E8),
    slot: Color(0x66FFFDF5),
    isLight: true,
  );

  static const all = [forest, indigo, black, ecru];

  static Fabric byId(String? id) => all.firstWhere((fabric) => fabric.id == id, orElse: () => forest);

  // ThemeExtension требует эти два метода. Ткань меняется целиком, промежуточных оттенков у неё нет.
  @override
  Fabric copyWith() => this;

  @override
  Fabric lerp(Fabric? other, double t) => t < 0.5 ? this : other ?? this;
}

extension FabricOfContext on BuildContext {
  Fabric get fabric => Theme.of(this).extension<Fabric>()!;
}

/// Бумажный листок: на нём черновики, формы и окна. Цвета от ткани не зависят.
abstract final class Paper {
  static const color = Color(0xFFFBF8EC);
  static const field = Color(0xFFFFFFFF);
  static const line = Color(0xFFDDD6BF);
  static const ink = Color(0xFF17211B);
  static const ink2 = Color(0xFF4B554D);
  static const alert = Color(0xFFB0311A);
}

/// Карточка дела: сплошной яркий цвет и тёмный текст на любом из них.
abstract final class CardColors {
  static const ink = Color(0xFF17211B);

  /// Номер цвета совпадает с colorId в Google Календаре, ноль — цвет не выбран.
  static const byId = [
    Color(0xFFF4ECD2),
    Color(0xFFB9BCFF),
    Color(0xFF93E3B9),
    Color(0xFFDBA6FF),
    Color(0xFFFFA79C),
    Color(0xFFFFD543),
    Color(0xFFFF9345),
    Color(0xFF66CDF5),
    Color(0xFFCDD2C6),
    Color(0xFF8BA6FF),
    Color(0xFF5BD68A),
    Color(0xFFFF7658),
  ];

  /// Чем новое дело окрашивает сервер, если цвет не назван.
  static const draft = 5;
  static const important = 11;
}

/// Латунь: молния «сейчас».
abstract final class Brass {
  static const light = Color(0xFFFFE9B4);
  static const base = Color(0xFFE2AB45);
  static const dark = Color(0xFFB67D1F);
  static const groove = Color(0xFF6F480B);
  static const ink = Color(0xFF33210A);
}
