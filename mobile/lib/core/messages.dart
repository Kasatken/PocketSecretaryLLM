import 'package:material_ui/material_ui.dart';

/// Короткие сообщения внизу экрана.
///
/// Ключ подключён к MaterialApp, поэтому показать сообщение может любой код, а не только виджет.
/// Пока приложения на экране нет (например, в тестах хранилищ), вызовы просто ничего не делают.
final messengerKey = GlobalKey<ScaffoldMessengerState>();

/// Сколько сообщение висит на экране. Столько же ждёт отложенное удаление: пока видно «Вернуть», вернуть можно.
const messageDuration = Duration(seconds: 6);

void showMessage(String text, {String? actionLabel, VoidCallback? onAction}) {
  final messenger = messengerKey.currentState;
  if (messenger == null) return;
  messenger
    ..hideCurrentSnackBar()
    ..showSnackBar(
      SnackBar(
        content: Text(text),
        duration: messageDuration,
        persist: false,
        action: actionLabel == null ? null : SnackBarAction(label: actionLabel, onPressed: onAction ?? () {}),
      ),
    );
}
