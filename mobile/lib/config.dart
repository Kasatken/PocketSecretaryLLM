/// Адрес сервера. Для своего сервера: `flutter run --dart-define=SITE_URL=http://10.0.2.2:8080`
/// (10.0.2.2 — это компьютер, если смотреть на него из эмулятора Android).
const _siteUrl = String.fromEnvironment('SITE_URL', defaultValue: 'https://pocketsecretary.ru');

const apiUrl = '$_siteUrl/api';

/// Страницы сайта, которые открываются в браузере телефона.
abstract final class Site {
  static final privacy = Uri.parse('$_siteUrl/privacy');
  static final personalData = Uri.parse('$_siteUrl/personal-data');

  /// Здесь подключают Google Календарь. Google запрещает вход внутри приложений, только в браузере.
  static final calendarSettings = Uri.parse('$_siteUrl/profile#calendar');
}
