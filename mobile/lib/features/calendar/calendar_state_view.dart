import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../app_scope.dart';
import '../../config.dart';
import '../../design/fabric.dart';
import '../../design/typography.dart';
import 'calendar_store.dart';

/// Что показать вместо дел, когда показывать их нельзя: календарь не подключён, не загрузился или ещё едет.
class CalendarStateView extends StatelessWidget {
  const CalendarStateView({super.key, required this.day});

  final DateTime day;

  /// null — всё в порядке, дела дня [day] можно показывать.
  static CalendarStateView? of(CalendarStore calendar, DateTime day) {
    final isReady = calendar.isLoaded(day) && !calendar.isLinkMissing;
    return isReady ? null : CalendarStateView(day: day);
  }

  @override
  Widget build(BuildContext context) {
    final calendar = context.services.calendar;
    if (calendar.link == CalendarLink.accessLost) {
      return _Message(
        title: 'Google закрыл доступ к календарю',
        text:
            'Так бывает после смены пароля или долгого перерыва. Дела на месте — подтвердите доступ на сайте '
            'и вернитесь сюда.',
        button: 'Подключить заново',
        onPressed: _openSite,
      );
    }
    if (calendar.link == CalendarLink.notLinked) {
      return _Message(
        title: 'Подключите календарь',
        text:
            'Дела живут в вашем Google Календаре. Подключить его можно на сайте: войдите там с той же почтой, '
            'а потом вернитесь сюда.',
        button: 'Открыть сайт',
        onPressed: _openSite,
      );
    }
    if (calendar.loadError case final error?) {
      return _Message(
        title: 'Календарь не загрузился',
        text: error,
        button: 'Повторить',
        onPressed: () => calendar.loadWeek(day, force: true),
      );
    }
    return const _Placeholders();
  }

  static Future<void> _openSite() => launchUrl(Site.calendarSettings, mode: LaunchMode.externalApplication);
}

class _Message extends StatelessWidget {
  const _Message({required this.title, required this.text, required this.button, required this.onPressed});

  final String title;
  final String text;
  final String button;
  final VoidCallback onPressed;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    return Padding(
      padding: const EdgeInsets.symmetric(vertical: 24),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        spacing: 12,
        children: [
          Text(
            title,
            style: displayStyle(34, color: fabric.ink, weight: FontWeight.w900),
          ),
          Text(text, style: TextStyle(color: fabric.ink2, fontSize: 17, height: 1.4)),
          FilledButton(
            onPressed: onPressed,
            style: FilledButton.styleFrom(backgroundColor: fabric.action, foregroundColor: fabric.onAccent),
            child: Text(button),
          ),
        ],
      ),
    );
  }
}

/// Следы карточек, пока дела едут с сервера.
class _Placeholders extends StatelessWidget {
  const _Placeholders();

  @override
  Widget build(BuildContext context) => Semantics(
    label: 'Календарь загружается',
    child: Column(
      spacing: 8,
      children: [
        for (final height in const [96.0, 120.0, 78.0])
          Container(
            height: height,
            decoration: BoxDecoration(
              color: context.fabric.ink.withValues(alpha: 0.09),
              borderRadius: BorderRadius.circular(20),
            ),
          ),
      ],
    ),
  );
}
