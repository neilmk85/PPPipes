import 'package:flutter/foundation.dart' show kIsWeb;
import 'package:flutter_secure_storage/flutter_secure_storage.dart';

// On web, flutter_secure_storage's SubtleCrypto operations fail with
// OperationError in some Chrome contexts. Use a simple in-memory store.
class TokenStore {
  static final TokenStore instance = TokenStore._();
  TokenStore._();

  final _secure = const FlutterSecureStorage(
    aOptions: AndroidOptions(encryptedSharedPreferences: true),
    iOptions: IOSOptions(accessibility: KeychainAccessibility.first_unlock),
  );
  final _mem = <String, String>{};

  Future<String?> read(String key) async {
    if (kIsWeb) return _mem[key];
    return _secure.read(key: key);
  }

  Future<void> write(String key, String? value) async {
    if (kIsWeb) {
      if (value == null) { _mem.remove(key); } else { _mem[key] = value; }
      return;
    }
    return _secure.write(key: key, value: value);
  }

  Future<void> deleteAll() async {
    if (kIsWeb) { _mem.clear(); return; }
    return _secure.deleteAll();
  }
}
