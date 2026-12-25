import 'package:material_ui/material_ui.dart';

/// Шрифтов два. Узкий и тяжёлый — для заголовков и дел: длинные русские слова помещаются крупно.
/// Обычный Sofia Sans — для всего остального, он задан в теме.
abstract final class Fonts {
  static const display = 'SofiaSansExtraCondensed';
  static const text = 'SofiaSans';
}

/// Предел увеличения шрифта там, где место строго отмерено: подписи разделов и полоска недели.
/// Остальной текст растёт вместе с системной настройкой без ограничений.
const maxCompactTextScale = 1.3;

/// Стиль заголовка или названия дела.
TextStyle displayStyle(double size, {Color? color, FontWeight weight = FontWeight.w800}) => TextStyle(
  fontFamily: Fonts.display,
  fontSize: size,
  fontWeight: weight,
  height: 1,
  color: color,
  fontFeatures: const [FontFeature.tabularFigures()],
);
