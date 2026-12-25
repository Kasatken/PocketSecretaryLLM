import 'package:material_ui/material_ui.dart';

import '../../app_scope.dart';
import '../../core/dates.dart';
import '../../design/fabric_background.dart';
import '../../design/motion.dart';
import '../calendar/calendar_screen.dart';
import '../calendar/timeline.dart';
import '../pocket/done_tabs.dart';
import '../pocket/pocket_layer.dart';
import '../profile/profile_screen.dart';
import '../today/today_screen.dart';
import 'home_navigation.dart';
import 'home_tabs.dart';

/// Каркас приложения: ткань, текущий раздел и карман поверх него.
class HomeScreen extends StatefulWidget {
  const HomeScreen({super.key});

  @override
  State<HomeScreen> createState() => _HomeScreenState();
}

class _HomeScreenState extends State<HomeScreen> {
  late final AppServices _services = context.services;
  late final AppLifecycleListener _lifecycle;

  @override
  void initState() {
    super.initState();
    _lifecycle = AppLifecycleListener(onHide: _onHide, onShow: _onShow);
    // Первый кадр уже виден, дела подъедут следом.
    WidgetsBinding.instance.addPostFrameCallback((_) {
      _services.clock.start();
      _services.navigation.addListener(_loadSelectedWeek);
      _loadToday();
    });
  }

  @override
  void dispose() {
    _services.clock.stop();
    _services.navigation.removeListener(_loadSelectedWeek);
    _lifecycle.dispose();
    super.dispose();
  }

  void _onHide() {
    _services.clock.stop();
    _services.calendar.flushDeletes();
  }

  /// Пока приложение было свёрнуто, календарь могли поменять в другом месте.
  void _onShow() {
    _services.clock.start();
    _loadToday();
    _loadSelectedWeek();
  }

  void _loadToday() => _services.calendar.loadWeek(DateTime.now());

  void _loadSelectedWeek() => _services.calendar.loadWeek(_services.navigation.calendarDay);

  @override
  Widget build(BuildContext context) => Scaffold(
    resizeToAvoidBottomInset: false, // клавиатуру обходит только карман
    body: FabricBackground(
      child: Stack(
        children: [
          Positioned.fill(child: _currentTab()),
          Positioned.fill(
            child: PocketLayer(closedChild: _tabs(), tabs: _doneTabs()),
          ),
        ],
      ),
    ),
  );

  Widget _currentTab() => ListenableBuilder(
    listenable: _services.navigation,
    builder: (context, _) => AnimatedSwitcher(
      duration: Motion.fade,
      // Проявляется только новый раздел: рисовать два экрана сразу вдвое дороже, а за 0,16 с разницы не видно.
      layoutBuilder: (current, _) => current!,
      child: switch (_services.navigation.tab) {
        HomeTab.today => const TodayScreen(),
        HomeTab.calendar => const CalendarScreen(),
        HomeTab.profile => const ProfileScreen(),
      },
    ),
  );

  Widget _tabs() => ListenableBuilder(
    listenable: _services.navigation,
    builder: (context, _) => HomeTabs(
      current: _services.navigation.tab,
      onSelected: _services.navigation.openTab,
      onAdd: _services.pocket.open,
    ),
  );

  Widget _doneTabs() => ListenableBuilder(
    listenable: Listenable.merge([_services.navigation, _services.calendar, _services.clock]),
    builder: (context, _) {
      final navigation = _services.navigation;
      if (navigation.tab != HomeTab.today) return const SizedBox.shrink();
      final now = _services.clock.value;
      final today = Timeline.of(_services.calendar.eventsOn(startOfDay(now)), day: now, now: now);
      return DoneTabs(done: today.done, isShown: navigation.isDoneShown, onTap: navigation.toggleDone);
    },
  );
}
