import 'package:flutter_secure_storage/flutter_secure_storage.dart';

/// Мелочи, которые приложение помнит между запусками: вход и выбранная ткань.
abstract interface class DeviceStorage {
  Future<String?> read(String key);
  Future<void> write(String key, String value);
  Future<void> delete(String key);
}

/// Защищённое хранилище системы: Keystore на Android, Keychain на iPhone.
class SecureDeviceStorage implements DeviceStorage {
  final _storage = const FlutterSecureStorage();

  @override
  Future<String?> read(String key) async {
    try {
      return await _storage.read(key: key);
    } on Exception {
      // Телефон сменил ключ шифрования (так бывает после переноса данных): прочитать записи уже нельзя.
      await _storage.deleteAll();
      return null;
    }
  }

  @override
  Future<void> write(String key, String value) => _storage.write(key: key, value: value);

  @override
  Future<void> delete(String key) => _storage.delete(key: key);
}

/// Хранилище в памяти — для демо и тестов.
class MemoryDeviceStorage implements DeviceStorage {
  MemoryDeviceStorage([Map<String, String>? values]) : values = {...?values};

  final Map<String, String> values;

  @override
  Future<String?> read(String key) async => values[key];

  @override
  Future<void> write(String key, String value) async => values[key] = value;

  @override
  Future<void> delete(String key) async => values.remove(key);
}
