import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/network/api_client.dart';
import 'auth_models.dart';

/// Talks to the `/auth/*` endpoints (see docs/API_SPEC.md). Holds no state
/// of its own — session state lives in `SessionController`.
class AuthRepository {
  AuthRepository(this._client);

  final ApiClient _client;

  /// Login is email-based: the 6-digit code is mailed to [email], which is
  /// also the account identifier (docs/SMS_PROVIDERS.md).
  Future<SendOtpResult> sendOtp({required String email}) async {
    final json = await _client.post('/auth/send-otp', data: {'email': email});
    return SendOtpResult.fromJson(json);
  }

  Future<AuthTokens> verifyOtp({required String email, required String code}) async {
    final json = await _client.post('/auth/verify-otp', data: {
      'email': email,
      'code': code,
    });
    return AuthTokens.fromJson(json);
  }

  /// Requests an OTP through the YouShop Telegram verification bot.
  Future<SendOtpResult> sendPhoneOtp({required String phone}) async {
    final json = await _client.post('/auth/send-phone-otp', data: {'phone': phone});
    return SendOtpResult.fromJson(json);
  }

  Future<AuthTokens> verifyPhoneOtp({required String phone, required String code}) async {
    final json = await _client.post('/auth/verify-phone-otp', data: {
      'phone': phone,
      'code': code,
    });
    return AuthTokens.fromJson(json);
  }

  Future<AuthTokens> signInWithGoogle({required String idToken}) async {
    final json = await _client.post('/auth/google', data: {'id_token': idToken});
    return AuthTokens.fromJson(json);
  }

  Future<AuthTokens> refresh({required String refreshToken}) async {
    final json = await _client.post('/auth/refresh', data: {'refresh_token': refreshToken});
    return AuthTokens.fromJson(json);
  }

  /// Best-effort server-side session invalidation. Callers should clear the
  /// local session regardless of whether this succeeds.
  Future<void> logout({required String refreshToken}) async {
    await _client.post('/auth/logout', data: {'refresh_token': refreshToken});
  }
}

final authRepositoryProvider = Provider<AuthRepository>((ref) {
  return AuthRepository(ref.watch(apiClientProvider));
});
