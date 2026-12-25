import 'draft.dart';

/// Ответ сервера на фразу: что он понял и уверен ли в этом.
class ParsedPhrase {
  const ParsedPhrase({
    required this.isReady,
    required this.reason,
    required this.tasks,
    this.spans = const [],
    this.question,
  });

  factory ParsedPhrase.fromJson(Map<String, dynamic> json) {
    final ask = json['ask'] as Map<String, dynamic>?;
    return ParsedPhrase(
      isReady: json['ready'] == true,
      reason: PhraseReason.fromCode(json['reason'] as String? ?? ''),
      tasks: [for (final t in json['tasks'] as List? ?? []) Draft.fromJson(t as Map<String, dynamic>)],
      spans: [for (final s in json['spans'] as List? ?? []) PhraseSpan.fromJson(s as Map<String, dynamic>)],
      question: ask == null ? null : NumberQuestion.fromJson(ask),
    );
  }

  /// Фраза понята целиком: дела можно создавать без ИИ.
  final bool isReady;
  final PhraseReason reason;
  final List<Draft> tasks;
  final List<PhraseSpan> spans;
  final NumberQuestion? question;
}

/// Понятый кусок фразы («завтра», «в 15») — его подчёркиваем в поле ввода.
class PhraseSpan {
  const PhraseSpan(this.from, this.to);

  factory PhraseSpan.fromJson(Map<String, dynamic> json) => PhraseSpan(json['from'] as int, json['to'] as int);

  final int from;
  final int to;
}

/// Число, которое можно понять по-разному: «ужин 19» — это семь вечера или девятнадцатое?
class NumberQuestion {
  const NumberQuestion({required this.from, required this.to, required this.date});

  factory NumberQuestion.fromJson(Map<String, dynamic> json) =>
      NumberQuestion(from: json['from'] as int, to: json['to'] as int, date: json['date'] as String);

  final int from;
  final int to;

  /// Какой это был бы день.
  final String date;
}

/// Почему сервер не уверен во фразе — и что сказать человеку.
enum PhraseReason {
  none('', ''),
  empty('empty', ''),
  noTitle('no_title', 'Когда — понял. Что сделать?'),
  planning('planning', 'Тут надо подумать — разложу с ИИ.', aiCanHelp: true),
  recurring('recurring', 'Повторяющиеся дела раскладывает ИИ.', aiCanHelp: true),
  relative('relative', 'Время зависит от другого дела — разберётся ИИ.', aiCanHelp: true),
  unclear('unclear', 'Не уверен, что понял время. Поправьте или отдайте ИИ.', aiCanHelp: true),
  number('number', 'Уточните число: это день, время или количество?'),
  long('long', 'Целый рассказ — разложу с ИИ.', aiCanHelp: true),
  question('question', 'Я умею добавлять дела. Напишите, что нужно сделать.'),
  edit('edit', 'Перенести или удалить дело можно в календаре — нажмите на него.');

  const PhraseReason(this.code, this.text, {this.aiCanHelp = false});

  /// Незнакомый код — значит, сервер новее приложения. Честнее всего ответить «не уверен».
  factory PhraseReason.fromCode(String code) =>
      values.firstWhere((reason) => reason.code == code, orElse: () => unclear);

  final String code;
  final String text;
  final bool aiCanHelp;
}
