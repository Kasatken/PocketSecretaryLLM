import 'package:material_ui/material_ui.dart';

import 'fabric.dart';
import 'typography.dart';

/// Высота закрытого кармана без системной полоски внизу экрана.
const pocketHeight = 84.0;

/// Настраивает стандартные виджеты Material под «Карман».
///
/// Цвета темы — «бумажные»: на бумаге лежат окна, кнопки и поля. Всё, что лежит прямо на ткани,
/// берёт цвета из `context.fabric`.
ThemeData buildTheme(Fabric fabric) {
  const pill = RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(12)));
  const buttonText = TextStyle(fontFamily: Fonts.text, fontSize: 16, fontWeight: FontWeight.w700);

  return ThemeData(
    fontFamily: Fonts.text,
    extensions: [fabric],
    scaffoldBackgroundColor: fabric.ground,
    colorScheme: ColorScheme.fromSeed(seedColor: fabric.denim).copyWith(
      primary: fabric.denim,
      onPrimary: fabric.thread,
      surface: Paper.color,
      onSurface: Paper.ink,
      error: Paper.alert,
    ),
    filledButtonTheme: FilledButtonThemeData(
      style: FilledButton.styleFrom(shape: pill, textStyle: buttonText, minimumSize: const Size(64, 48)),
    ),
    outlinedButtonTheme: OutlinedButtonThemeData(
      style: OutlinedButton.styleFrom(shape: pill, textStyle: buttonText, minimumSize: const Size(64, 48)),
    ),
    textButtonTheme: TextButtonThemeData(
      style: TextButton.styleFrom(shape: pill, textStyle: buttonText, minimumSize: const Size(48, 48)),
    ),
    inputDecorationTheme: const InputDecorationTheme(
      labelStyle: TextStyle(color: Paper.ink2),
      border: OutlineInputBorder(borderRadius: BorderRadius.all(Radius.circular(12))),
    ),
    snackBarTheme: SnackBarThemeData(
      behavior: SnackBarBehavior.floating,
      insetPadding: const EdgeInsets.fromLTRB(12, 0, 12, pocketHeight + 8), // сообщение встаёт над карманом
      backgroundColor: Paper.color,
      contentTextStyle: const TextStyle(fontFamily: Fonts.text, color: Paper.ink, fontSize: 16),
      actionTextColor: fabric.isLight ? fabric.denim : fabric.ground,
      shape: const RoundedRectangleBorder(borderRadius: BorderRadius.all(Radius.circular(16))),
    ),
  );
}
