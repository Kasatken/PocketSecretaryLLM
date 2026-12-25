import 'package:material_ui/material_ui.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../app_scope.dart';
import '../../config.dart';
import '../../core/dates.dart';
import '../../design/fabric.dart';
import '../../design/pressable.dart';
import '../../design/typography.dart';
import '../../models/app_user.dart';
import '../calendar/calendar_store.dart';
import '../pocket/pocket_layer.dart';

/// Профиль: опыт, лимит ИИ, календарь, ткань и выход.
class ProfileScreen extends StatelessWidget {
  const ProfileScreen({super.key});

  @override
  Widget build(BuildContext context) {
    final services = context.services;
    return ListenableBuilder(
      listenable: Listenable.merge([services.session, services.calendar]),
      builder: (context, _) {
        final fabric = context.fabric;
        final user = services.session.user;
        final insets = MediaQuery.viewPaddingOf(context);
        return ListView(
          padding: EdgeInsets.fromLTRB(16, insets.top + 20, 16, PocketLayer.heightOf(context) + 24),
          children: [
            if (user != null) ...[
              Semantics(
                header: true,
                child: Text(
                  user.name,
                  style: displayStyle(56, color: fabric.ink, weight: FontWeight.w900),
                ),
              ),
              Text(user.email, style: TextStyle(color: fabric.ink2, fontSize: 16)),
              const SizedBox(height: 20),
              _LevelCard(user: user),
            ],
            const _SectionTitle('Google Календарь'),
            _CalendarLinkRow(link: services.calendar.link),
            const _SectionTitle('Ткань'),
            _FabricPicker(selected: fabric, onSelected: services.fabric.choose),
            const SizedBox(height: 32),
            Align(
              alignment: Alignment.centerLeft,
              child: TextButton.icon(
                onPressed: services.signOut,
                style: TextButton.styleFrom(foregroundColor: fabric.ink),
                icon: const Icon(Icons.logout_rounded, size: 20),
                label: const Text('Выйти'),
              ),
            ),
          ],
        );
      },
    );
  }
}

class _SectionTitle extends StatelessWidget {
  const _SectionTitle(this.text);

  final String text;

  @override
  Widget build(BuildContext context) => Padding(
    padding: const EdgeInsets.only(top: 32, bottom: 12),
    child: Semantics(
      header: true,
      child: Text(text, style: displayStyle(28, color: context.fabric.ink)),
    ),
  );
}

/// Опыт и лимит ИИ на карточке того же вида, что и дела.
class _LevelCard extends StatelessWidget {
  const _LevelCard({required this.user});

  final AppUser user;

  /// Каждые 100 очков — новый уровень, за дело сервер даёт 25.
  static const _levelSize = 100;

  @override
  Widget build(BuildContext context) {
    final intoLevel = user.experience % _levelSize;
    final quota = user.aiQuota;
    return Container(
      padding: const EdgeInsets.all(18),
      decoration: BoxDecoration(color: CardColors.byId[5], borderRadius: BorderRadius.circular(20)),
      child: Column(
        crossAxisAlignment: CrossAxisAlignment.start,
        children: [
          Text(
            'Уровень ${user.level}',
            style: displayStyle(34, color: CardColors.ink, weight: FontWeight.w900),
          ),
          const SizedBox(height: 10),
          ClipRRect(
            borderRadius: BorderRadius.circular(5),
            child: LinearProgressIndicator(
              value: intoLevel / _levelSize,
              minHeight: 10,
              color: CardColors.ink,
              backgroundColor: CardColors.ink.withValues(alpha: 0.18),
            ),
          ),
          const SizedBox(height: 10),
          Text(
            'До следующего уровня ${_levelSize - intoLevel} опыта. За каждое сделанное дело — 25.',
            style: const TextStyle(color: CardColors.ink, fontSize: 15),
          ),
          if (quota != null)
            Text(
              quota.left == 0
                  ? 'Лимит ИИ на сегодня исчерпан.'
                  : 'Сегодня ИИ может разложить ещё ${plural(quota.left, 'дело', 'дела', 'дел')}.',
              style: const TextStyle(color: CardColors.ink, fontSize: 15),
            ),
        ],
      ),
    );
  }
}

class _CalendarLinkRow extends StatelessWidget {
  const _CalendarLinkRow({required this.link});

  final CalendarLink link;

  @override
  Widget build(BuildContext context) {
    final fabric = context.fabric;
    final text = switch (link) {
      CalendarLink.linked => 'Подключён',
      CalendarLink.notLinked => 'Не подключён',
      CalendarLink.accessLost => 'Доступ закрыт, подключите заново',
      CalendarLink.unknown => 'Проверяю…',
    };
    return Row(
      children: [
        Expanded(
          child: Text(text, style: TextStyle(color: fabric.ink2, fontSize: 17)),
        ),
        TextButton(
          onPressed: () => launchUrl(Site.calendarSettings, mode: LaunchMode.externalApplication),
          style: TextButton.styleFrom(foregroundColor: fabric.action),
          child: const Text('Настроить на сайте'),
        ),
      ],
    );
  }
}

/// Образцы ткани. Нажали — весь экран перекрасился.
class _FabricPicker extends StatelessWidget {
  const _FabricPicker({required this.selected, required this.onSelected});

  final Fabric selected;
  final ValueChanged<Fabric> onSelected;

  @override
  Widget build(BuildContext context) => Row(
    spacing: 10,
    children: [
      for (final fabric in Fabric.all)
        Expanded(
          child: Pressable(
            label: '${fabric.label}${fabric == selected ? ', выбрана' : ''}',
            onTap: () => onSelected(fabric),
            child: Column(
              spacing: 6,
              children: [
                Container(
                  height: 64,
                  decoration: BoxDecoration(
                    color: fabric.ground,
                    borderRadius: BorderRadius.circular(14),
                    border: Border.all(
                      color: fabric == selected ? selected.action : selected.ink.withValues(alpha: 0.3),
                      width: fabric == selected ? 3 : 1,
                    ),
                  ),
                  alignment: Alignment.center,
                  child: Container(width: 22, height: 4, color: fabric.thread),
                ),
                Text(
                  fabric.label,
                  maxLines: 1,
                  overflow: TextOverflow.ellipsis,
                  style: TextStyle(color: selected.ink2, fontSize: 13),
                ),
              ],
            ),
          ),
        ),
    ],
  );
}
