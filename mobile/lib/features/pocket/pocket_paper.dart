import 'dart:async';

import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';
import '../../models/parsed_phrase.dart';
import 'capture_api.dart';
import 'draft_card.dart';
import 'pocket_controller.dart';

/// Бумажный листок, который выезжает из кармана: примеры, черновики или ход работы ИИ.
class PocketPaper extends StatelessWidget {
  const PocketPaper({super.key});

  @override
  Widget build(BuildContext context) {
    final pocket = context.services.pocket;
    return ListenableBuilder(listenable: pocket, builder: (context, _) => _paper(pocket));
  }

  Widget _paper(PocketController pocket) => Container(
    width: double.infinity,
    decoration: const BoxDecoration(
      color: Paper.color,
      borderRadius: BorderRadius.vertical(top: Radius.circular(24)),
    ),
    child: SingleChildScrollView(
      // Черновики важнее всего у самого поля ввода, поэтому список прижат к низу.
      reverse: true,
      padding: const EdgeInsets.fromLTRB(15, 16, 15, 34),
      child: switch (pocket) {
        PocketController(work: PocketWork.planningWithAi) => _AiStages(current: pocket.aiStage),
        PocketController(text: '') => _Examples(onPick: pocket.setText),
        _ => _Drafts(pocket: pocket),
      },
    ),
  );
}

class _Examples extends StatelessWidget {
  const _Examples({required this.onPick});

  final ValueChanged<String> onPick;

  static const _phrases = [
    'завтра в 15 созвон с Аней на полчаса',
    'купить молоко вечером',
    'в пятницу с 10 до 12 воркшоп',
  ];

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      const Text(
        'Пишите как есть — день, время и длительность пойму сам',
        style: TextStyle(color: Paper.ink2, fontSize: 15),
      ),
      for (final phrase in _phrases)
        Pressable(
          onTap: () => onPick(phrase),
          child: Container(
            constraints: const BoxConstraints(minHeight: 44),
            alignment: Alignment.centerLeft,
            child: Text(
              phrase,
              style: displayStyle(23, color: Paper.ink, weight: FontWeight.w700),
            ),
          ),
        ),
    ],
  );
}

class _Drafts extends StatelessWidget {
  const _Drafts({required this.pocket});

  final PocketController pocket;

  @override
  Widget build(BuildContext context) {
    final drafts = pocket.drafts;
    final question = pocket.isReady ? null : pocket.parsed?.question;
    final isIdle = pocket.work == PocketWork.idle;
    return Column(
      crossAxisAlignment: CrossAxisAlignment.start,
      children: [
        for (final (:index, :draft) in drafts)
          DraftCard(key: ValueKey(index), index: index, draft: draft, canRemove: drafts.length > 1),
        if (question != null)
          _NumberChoice(phrase: pocket.field.text, question: question, pocket: pocket)
        else
          _Note(error: pocket.error, hint: pocket.isReady ? '' : pocket.parsed?.reason.text ?? ''),
        if (pocket.isReady && isIdle)
          TextButton.icon(
            onPressed: pocket.planWithAi,
            icon: const Icon(Icons.auto_awesome_rounded, size: 18),
            label: const Text('Разложить с ИИ'),
          ),
        if (pocket.needsAi && drafts.isNotEmpty && isIdle)
          TextButton(onPressed: pocket.addAsIs, child: const Text('Добавить как есть')),
      ],
    );
  }
}

/// Подсказка или ошибка под черновиками.
class _Note extends StatelessWidget {
  const _Note({required this.error, required this.hint});

  final String? error;
  final String hint;

  @override
  Widget build(BuildContext context) {
    final text = error ?? hint;
    if (text.isEmpty) return const SizedBox.shrink();
    return Semantics(
      liveRegion: true,
      child: Padding(
        padding: const EdgeInsets.symmetric(vertical: 4),
        child: Text(text, style: TextStyle(color: error == null ? Paper.ink2 : Paper.alert, fontSize: 15)),
      ),
    );
  }
}

/// «Ужин 19» — девятнадцатое или семь вечера?
class _NumberChoice extends StatelessWidget {
  const _NumberChoice({required this.phrase, required this.question, required this.pocket});

  final String phrase;
  final NumberQuestion question;
  final PocketController pocket;

  @override
  Widget build(BuildContext context) {
    if (question.to > phrase.length) return const SizedBox.shrink(); // фразу уже укоротили
    final number = phrase.substring(question.from, question.to);
    final hour = int.tryParse(number);
    return Wrap(
      spacing: 8,
      runSpacing: 8,
      crossAxisAlignment: WrapCrossAlignment.center,
      children: [
        Text('$number — это', style: displayStyle(24, color: Paper.ink)),
        if (hour != null && hour < 24)
          FilledButton(
            onPressed: () => pocket.answerNumber(question, isHour: true),
            child: Text(plural(hour, 'час', 'часа', 'часов')),
          ),
        OutlinedButton(
          onPressed: () => pocket.answerNumber(question, isHour: false),
          child: Text(dayMonth(dayFromKey(question.date))),
        ),
        TextButton(onPressed: pocket.addAsIs, child: const Text('просто число')),
      ],
    );
  }
}

/// Что сейчас делает ИИ. Карман можно закрыть: работа продолжится.
class _AiStages extends StatelessWidget {
  const _AiStages({required this.current});

  final AiStage current;

  @override
  Widget build(BuildContext context) => Column(
    crossAxisAlignment: CrossAxisAlignment.start,
    children: [
      for (final stage in AiStage.values)
        Padding(
          padding: const EdgeInsets.symmetric(vertical: 6),
          child: Row(
            children: [
              SizedBox.square(dimension: 20, child: _mark(stage)),
              const SizedBox(width: 12),
              Expanded(
                child: Text(
                  stage.text,
                  style: TextStyle(
                    color: stage.index > current.index ? Paper.ink2 : Paper.ink,
                    fontWeight: stage == current ? FontWeight.w700 : FontWeight.w400,
                  ),
                ),
              ),
            ],
          ),
        ),
    ],
  );

  Widget _mark(AiStage stage) {
    if (stage.index < current.index) return const Icon(Icons.check_rounded, size: 20, color: Paper.ink);
    if (stage == current) return const _Blinker();
    return const Icon(Icons.circle_outlined, size: 18, color: Paper.line);
  }
}

/// Мигающая точка «идёт работа».
///
/// ИИ думает до минуты. Крутящийся кружок всё это время рисовал бы 60 кадров в секунду и грел телефон,
/// а точке хватает двух.
class _Blinker extends StatefulWidget {
  const _Blinker();

  @override
  State<_Blinker> createState() => _BlinkerState();
}

class _BlinkerState extends State<_Blinker> {
  late final Timer _timer;
  bool _isBright = true;

  @override
  void initState() {
    super.initState();
    _timer = Timer.periodic(const Duration(milliseconds: 500), (_) => setState(() => _isBright = !_isBright));
  }

  @override
  void dispose() {
    _timer.cancel();
    super.dispose();
  }

  @override
  Widget build(BuildContext context) => Icon(Icons.circle, size: 18, color: _isBright ? Brass.base : Paper.line);
}
