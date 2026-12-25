import 'dart:async';
import 'dart:math';

import 'package:flutter/widgets.dart';

import '../../api/api_error.dart';
import '../../core/dates.dart';
import '../../core/messages.dart';
import '../../models/add_result.dart';
import '../../models/draft.dart';
import '../../models/parsed_phrase.dart';
import '../calendar/calendar_store.dart';
import '../home/home_navigation.dart';
import '../session/session_store.dart';
import 'capture_api.dart';
import 'phrase_field_controller.dart';
import 'slot.dart';

/// Чем занят карман.
enum PocketWork { idle, adding, planningWithAi }

/// Карман — ввод дела обычными словами.
///
/// Путь фразы: человек пишет → через миг сервер её разбирает → под полем видны карточки-черновики, их можно
/// поправить → «Добавить». Если сервер не уверен, фразу раскладывает ИИ.
class PocketController extends ChangeNotifier {
  PocketController({required this._api, required this._calendar, required this._session, required this._navigation}) {
    field.addListener(_onFieldChanged);
  }

  final CaptureApi _api;
  final CalendarStore _calendar;
  final SessionStore _session;
  final HomeNavigation _navigation;

  final field = PhraseFieldController();
  final focus = FocusNode();

  bool isOpen = false;
  PocketWork work = PocketWork.idle;
  AiStage aiStage = AiStage.reading;
  String? error;
  Slot? slot;

  /// Последний разбор. Пока едет новый, на экране остаётся прошлый: карточки не мигают на каждой букве.
  ParsedPhrase? parsed;
  String _parsedText = '';

  String get text => field.text.trim();

  // ─── Открыть и закрыть ─────────────────────────────────────────────────────

  void open({Slot? slot}) {
    isOpen = true;
    this.slot = slot;
    focus.requestFocus();
    notifyListeners();
  }

  /// Закрывает карман. Недописанный текст остаётся, а начатая работа ИИ продолжается.
  void close() {
    isOpen = false;
    slot = null;
    focus.unfocus();
    if (work == PocketWork.planningWithAi) {
      showMessage('Раскладываю дальше. Дела встанут на места сами.');
    }
    notifyListeners();
  }

  void dropSlot() {
    slot = null;
    _requestId = null;
    notifyListeners();
  }

  void setText(String text) {
    field.value = TextEditingValue(
      text: text,
      selection: TextSelection.collapsed(offset: text.length),
    );
    focus.requestFocus();
  }

  // ─── Разбор на лету ────────────────────────────────────────────────────────

  /// На телефоне между буквами проходит около 200 мс. Пауза короче этого отправляла бы запрос на каждую букву,
  /// а каждый запрос будит радиомодуль — самую прожорливую часть телефона после экрана.
  static const typingPause = Duration(milliseconds: 300);
  Timer? _typingTimer;
  String _lastText = '';

  /// Поле сообщает и о движении курсора, и о подчёркивании — нас интересует только новый текст.
  void _onFieldChanged() {
    if (field.text == _lastText) return;
    _lastText = field.text;
    error = null;
    _requestId = null;
    _typingTimer?.cancel();
    if (text.isEmpty) {
      _showParsed('', null);
    } else {
      // Слово закончено — смысл мог измениться, разбираем сразу. Посреди слова ждём паузы.
      final isWordFinished = field.text.endsWith(' ');
      _typingTimer = Timer(isWordFinished ? Duration.zero : typingPause, _parseQuietly);
      notifyListeners();
    }
  }

  /// Подсказка необязательна: не получилось — ввод работает как обычно.
  Future<void> _parseQuietly() async {
    final phrase = field.text;
    try {
      final result = await _api.parse(phrase);
      if (phrase == field.text) _showParsed(phrase, result);
    } on ApiError {
      // Об ошибке скажем, когда человек нажмёт «Добавить».
    }
  }

  void _showParsed(String phrase, ParsedPhrase? result) {
    // «завтра в 18» отменяет правку, сделанную руками для «завтра в 15».
    if (_meaningOf(result) != _meaningOf(parsed)) _edits.clear();
    parsed = result;
    _parsedText = phrase;
    field.highlight(phrase, result?.spans ?? const []);
    notifyListeners();
  }

  /// Смысл фразы без названий: пока он тот же, правки руками остаются в силе.
  static String _meaningOf(ParsedPhrase? phrase) => [
    for (final task in phrase?.tasks ?? const <Draft>[]) ({...task.toJson()}..remove('title')),
  ].toString();

  // ─── Черновики и правки ────────────────────────────────────────────────────

  /// Правки человека по номеру дела во фразе.
  final _edits = <int, DraftEdit>{};

  /// Черновики, как их видит человек: понятое сервером, заготовка из календаря и правки руками.
  List<({int index, Draft draft})> get drafts {
    final tasks = parsed?.tasks ?? const <Draft>[];
    return [
      for (final (index, task) in tasks.indexed)
        if (_edits[index]?.removedTitle != task.title) (index: index, draft: _complete(index, task)),
    ];
  }

  Draft _complete(int index, Draft task) {
    final withSlot = slot?.applyTo(task) ?? task;
    return _edits[index]?.applyTo(withSlot) ?? withSlot;
  }

  void editDay(int index, DateTime day) => _edit(index, (edit) => edit.day = dayKey(day));

  void editTime(int index, String clock) => _edit(index, (edit) => edit.time = clock);

  void editDuration(int index, int minutes) => _edit(index, (edit) => edit.minutes = minutes);

  void removeDraft(int index, String title) => _edit(index, (edit) => edit.removedTitle = title);

  void _edit(int index, void Function(DraftEdit) change) {
    change(_edits[index] ??= DraftEdit());
    _requestId = null;
    notifyListeners();
  }

  /// Можно добавлять без ИИ: сервер уверен, либо человек сам поправил всё сомнительное.
  bool get isReady {
    final phrase = parsed;
    if (phrase == null || drafts.isEmpty) return false;
    final isDoubtful = phrase.reason == PhraseReason.unclear || phrase.reason == PhraseReason.number;
    return phrase.isReady || (isDoubtful && drafts.every((d) => _edits.containsKey(d.index)));
  }

  bool get needsAi => !isReady && (parsed?.reason.aiCanHelp ?? false);

  /// Ответ на «ужин 19 — это час или число?» дописываем в саму фразу: видно, как сказать сразу.
  void answerNumber(NumberQuestion question, {required bool isHour}) {
    final phrase = field.text;
    if (question.to > phrase.length) return;
    setText(
      isHour
          ? '${phrase.substring(0, question.from)}в ${phrase.substring(question.from)}'
          : '${phrase.substring(0, question.to)} числа${phrase.substring(question.to)}',
    );
  }

  // ─── Добавление ────────────────────────────────────────────────────────────

  /// Метка отправки. Живёт, пока дела не изменились: повтор после обрыва связи не создаст их второй раз.
  String? _requestId;

  /// Главная кнопка: добавляет дела сама или отдаёт фразу ИИ.
  Future<void> submit() async {
    if (work != PocketWork.idle || text.isEmpty) return;
    if (!await _ensureParsed()) return;
    if (isReady) return addAsIs();
    if (needsAi) return planWithAi();
    _fail(parsed!.reason.text);
  }

  /// Добавляет черновики такими, какие они на экране.
  Future<void> addAsIs() => _run(
    PocketWork.adding,
    () => _api.create([for (final d in drafts) d.draft], requestId: _requestId ??= _newRequestId()),
  );

  Future<void> planWithAi() => _run(PocketWork.planningWithAi, () {
    aiStage = AiStage.reading;
    return _api.planWithAi(
      _textForAi(),
      onStage: (stage) {
        aiStage = stage;
        notifyListeners();
      },
    );
  });

  /// «Добавить» могли нажать раньше, чем приехал разбор последних букв.
  Future<bool> _ensureParsed() async {
    if (parsed != null && _parsedText == field.text) return true;
    _typingTimer?.cancel();
    final phrase = field.text;
    _setWork(PocketWork.adding);
    try {
      final result = await _api.parse(phrase);
      if (phrase != field.text) return false; // текст успели изменить — пусть человек нажмёт ещё раз
      _showParsed(phrase, result);
      return true;
    } on ApiError catch (e) {
      _fail(e.message);
      return false;
    } finally {
      _setWork(PocketWork.idle);
    }
  }

  /// ИИ не знает, на какой день нажали в календаре, — говорим ему словами.
  String _textForAi() {
    final slot = this.slot;
    final isDayNamed = parsed?.tasks.any((task) => task.isDayKnown) ?? false;
    if (slot == null || isDayNamed) return text;
    final time = slot.time == null ? '' : ' в ${slot.time}';
    return '${dayMonth(dayFromKey(slot.date))}$time: $text';
  }

  Future<void> _run(PocketWork kind, Future<AddResult> Function() request) async {
    final sent = field.text;
    final owner = _session.user?.id;
    bool isOwnerGone() => _session.user?.id != owner;
    error = null;
    _setWork(kind);
    try {
      final result = await request();
      if (isOwnerGone()) return; // пока дела создавались, человек вышел
      if (result.quota case final quota?) _session.updateQuota(quota);
      _forget(sent);
      _announce(result);
    } on ApiError catch (e) {
      if (isOwnerGone()) return;
      if (CaptureApi.quotaFrom(e) case final quota?) _session.updateQuota(quota);
      _fail(e.message);
    } finally {
      _setWork(PocketWork.idle);
    }
  }

  /// Убирает отправленное из поля. То, что успели дописать следом, остаётся.
  void _forget(String sent) {
    final now = field.text;
    final rest = now.startsWith(sent) ? now.substring(sent.length).trimLeft() : now;
    slot = null;
    _edits.clear();
    field.text = rest;
    if (rest.isEmpty && isOpen) {
      isOpen = false;
      focus.unfocus();
    }
  }

  void _announce(AddResult result) {
    final events = result.events;
    _calendar.insert(events);
    if (events.isNotEmpty) {
      final first = events.first;
      final time = first.isAllDay ? '' : ', ${clock(first.start)}';
      final when = '${relativeDay(first.start, DateTime.now())}$time';
      final what = events.length == 1
          ? '«${shorten(first.title)}» — $when'
          : 'Добавлено: ${plural(events.length, 'дело', 'дела', 'дел')}, первое $when';
      final clash = result.clash == null ? '' : '. В это же время — «${shorten(result.clash!, 24)}»';
      showMessage('$what$clash', actionLabel: 'Показать', onAction: () => _navigation.showDay(first.start));
    }
    if (result.failedCount > 0) {
      showMessage(
        'Не записались в календарь: ${plural(result.failedCount, 'дело', 'дела', 'дел')}. Добавьте их ещё раз.',
      );
    }
    if (result.isBusyTimeUnknown) {
      showMessage('Google не показал занятость. Проверьте, не легли ли дела поверх других.');
    }
    if (result.skipped.isNotEmpty) {
      // Молча терять их нельзя: возвращаем в поле, без ИИ их можно добавить и сегодня.
      field.text = [field.text, ...result.skipped].where((line) => line.isNotEmpty).join('\n');
      showMessage('Лимит ИИ на сегодня закончился. Остальное — в поле ввода: допишите время и добавьте.');
    }
  }

  /// Открыт карман — ошибка видна на листке; закрыт — всплывает сообщением.
  void _fail(String message) {
    error = message;
    if (!isOpen) showMessage(message);
    notifyListeners();
  }

  void _setWork(PocketWork next) {
    work = next;
    notifyListeners();
  }

  static String _newRequestId() {
    final random = Random.secure();
    return List.generate(32, (_) => random.nextInt(16).toRadixString(16)).join();
  }

  /// Человек вышел: недописанное следующему не показываем.
  void clear() {
    isOpen = false;
    slot = null;
    field.clear();
    notifyListeners();
  }

  @override
  void dispose() {
    _typingTimer?.cancel();
    field.dispose();
    focus.dispose();
    super.dispose();
  }
}

/// Что человек поправил в черновике.
class DraftEdit {
  String? day;
  String? time;
  int? minutes;

  /// Убранное дело помнит своё название: после правки текста на том же месте может оказаться другое.
  String? removedTitle;

  Draft applyTo(Draft draft) {
    var result = draft;
    if (day != null) result = result.withDay(day!);
    if (time != null) result = result.withTime(time!);
    if (minutes != null) result = result.withDuration(minutes!);
    return result;
  }
}
