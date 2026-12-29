import 'package:flutter/foundation.dart' show kIsWeb, kDebugMode;
import 'package:shared_preferences/shared_preferences.dart';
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

  // Debug runs in Chrome only: keep the login across hot restarts.
  // Release builds (and phones) never use this.
  bool get _persistWeb => kIsWeb && kDebugMode;

  Future<String?> read(String key) async {
    if (_persistWeb) {
      return (await SharedPreferences.getInstance()).getString('dev_$key');
    }
    if (kIsWeb) return _mem[key];
    return _secure.read(key: key);
  }

  Future<void> write(String key, String? value) async {
    if (_persistWeb) {
      final prefs = await SharedPreferences.getInstance();
      if (value == null) { await prefs.remove('dev_$key'); } else { await prefs.setString('dev_$key', value); }
      return;
    }
    if (kIsWeb) {
      if (value == null) { _mem.remove(key); } else { _mem[key] = value; }
      return;
    }
    return _secure.write(key: key, value: value);
  }

  Future<void> deleteAll() async {
    if (_persistWeb) {
      final prefs = await SharedPreferences.getInstance();
      for (final k in prefs.getKeys().where((k) => k.startsWith('dev_')).toList()) {
        await prefs.remove(k);
      }
      return;
    }
    if (kIsWeb) { _mem.clear(); return; }
    return _secure.deleteAll();
  }
}
