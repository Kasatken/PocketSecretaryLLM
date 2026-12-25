import 'package:material_ui/material_ui.dart';

import '../../models/parsed_phrase.dart';

/// Текст в кармане. Понятые куски («завтра», «в 15») подчёркнуты строчкой цвета нитки.
class PhraseFieldController extends TextEditingController {
  PhraseFieldController({super.text});

  List<PhraseSpan> _spans = const [];
  String _spansOf = '';

  Color threadColor = Colors.white;

  /// Подчёркивает [spans] в тексте [phrase]. Если текст уже другой, подчёркивание подождёт следующего разбора.
  void highlight(String phrase, List<PhraseSpan> spans) {
    _spansOf = phrase;
    _spans = spans;
    notifyListeners();
  }

  @override
  TextSpan buildTextSpan({required BuildContext context, TextStyle? style, required bool withComposing}) {
    if (_spansOf != text || _spans.isEmpty) {
      return super.buildTextSpan(context: context, style: style, withComposing: withComposing);
    }
    final understood = TextStyle(
      color: threadColor,
      decoration: TextDecoration.underline,
      decorationColor: threadColor,
      decorationStyle: TextDecorationStyle.dashed,
    );
    final parts = <TextSpan>[];
    var at = 0;
    for (final span in _spans) {
      if (span.from < at || span.to > text.length) continue;
      parts
        ..add(TextSpan(text: text.substring(at, span.from)))
        ..add(TextSpan(text: text.substring(span.from, span.to), style: understood));
      at = span.to;
    }
    parts.add(TextSpan(text: text.substring(at)));
    return TextSpan(style: style, children: parts);
  }
}
