import 'package:flutter/foundation.dart';

import '../../core/device_storage.dart';
import '../../design/fabric.dart';

/// Выбранная ткань. Помнится между запусками.
class FabricStore extends ValueNotifier<Fabric> {
  FabricStore._(this._storage, super.fabric);

  static const _key = 'fabric';
  final DeviceStorage _storage;

  static Future<FabricStore> load(DeviceStorage storage) async =>
      FabricStore._(storage, Fabric.byId(await storage.read(_key)));

  Future<void> choose(Fabric fabric) {
    value = fabric;
    return _storage.write(_key, fabric.id);
  }
}
