import 'dart:async';

import 'package:flutter_riverpod/flutter_riverpod.dart';

import '../../../core/config/app_constants.dart';
import '../../../core/models/app_user.dart';
import '../../../core/network/app_exception.dart';
import '../../../core/session/session_controller.dart';
import '../data/auth_repository.dart';

class PhoneEntryState {
  const PhoneEntryState({
    this.rawPhone = '+992',
    this.isSubmitting = false,
    this.showFormatError = false,
    this.error,
    this.telegramDeepLink,
    this.otpSent = false,
    this.retryAfterSeconds = 0,
  });

  final String rawPhone;
  final bool isSubmitting;
  final bool showFormatError;
  final AppException? error;
  final String? telegramDeepLink;
  final bool otpSent;
  final int retryAfterSeconds;

  PhoneEntryState copyWith({
    String? rawPhone,
    bool? isSubmitting,
    bool? showFormatError,
    AppException? error,
    bool clearError = false,
    String? telegramDeepLink,
    bool clearTelegramDeepLink = false,
    bool? otpSent,
    int? retryAfterSeconds,
  }) {
    return PhoneEntryState(
      rawPhone: rawPhone ?? this.rawPhone,
      isSubmitting: isSubmitting ?? this.isSubmitting,
      showFormatError: showFormatError ?? this.showFormatError,
      error: clearError ? null : (error ?? this.error),
      telegramDeepLink: clearTelegramDeepLink ? null : (telegramDeepLink ?? this.telegramDeepLink),
      otpSent: otpSent ?? this.otpSent,
      retryAfterSeconds: retryAfterSeconds ?? this.retryAfterSeconds,
    );
  }
}

class PhoneEntryController extends Notifier<PhoneEntryState> {
  @override
  PhoneEntryState build() => const PhoneEntryState();

  void updateInput(String value) {
    state = state.copyWith(
      rawPhone: value,
      showFormatError: false,
      clearError: true,
      clearTelegramDeepLink: true,
    );
  }

  String? _normalizePhone(String value) {
    var phone = value.replaceAll(RegExp(r'[\\s()\\-]'), '');
    if (RegExp(r'^\\d{9}$').hasMatch(phone)) phone = '+992$phone';
    if (RegExp(r'^992\\d{9}$').hasMatch(phone)) phone = '+$phone';
    if (RegExp(r'^7\\d{10}$').hasMatch(phone)) phone = '+$phone';
    if (RegExp(r'^\\+992\\d{9}$|^\\+7\\d{10}$').hasMatch(phone)) return phone;
    return null;
  }

  Future<void> submit() async {
    if (state.isSubmitting) return;
    final phone = _normalizePhone(state.rawPhone);
    if (phone == null) {
      state = state.copyWith(showFormatError: true, clearError: true);
      return;
    }

    state = state.copyWith(isSubmitting: true, clearError: true, clearTelegramDeepLink: true);
    try {
      final result = await ref.read(authRepositoryProvider).sendPhoneOtp(phone: phone);
      state = state.copyWith(
        isSubmitting: false,
        rawPhone: phone,
        otpSent: true,
        retryAfterSeconds: result.retryAfterSeconds,
        clearTelegramDeepLink: true,
      );
    } on ApiException catch (e) {
      final deepLink = e.code == 'TELEGRAM_NOT_LINKED'
          ? e.details['deep_link'] as String?
          : null;
      state = state.copyWith(
        isSubmitting: false,
        error: e,
        telegramDeepLink: deepLink,
      );
    } on AppException catch (e) {
      state = state.copyWith(isSubmitting: false, error: e);
    }
  }

  void resetOtpSentFlag() {
    state = state.copyWith(otpSent: false);
  }
}

final phoneEntryControllerProvider =
    NotifierProvider<PhoneEntryController, PhoneEntryState>(PhoneEntryController.new);

class PhoneOtpState {
  const PhoneOtpState({
    required this.phone,
    this.code = '',
    this.isVerifying = false,
    this.isResending = false,
    this.cooldownSeconds = AppConstants.defaultOtpCooldownSeconds,
    this.error,
    this.verified = false,
    this.isNewUser = false,
  });

  final String phone;
  final String code;
  final bool isVerifying;
  final bool isResending;
  final int cooldownSeconds;
  final AppException? error;
  final bool verified;
  final bool isNewUser;

  PhoneOtpState copyWith({
    String? code,
    bool? isVerifying,
    bool? isResending,
    int? cooldownSeconds,
    AppException? error,
    bool clearError = false,
    bool? verified,
    bool? isNewUser,
  }) {
    return PhoneOtpState(
      phone: phone,
      code: code ?? this.code,
      isVerifying: isVerifying ?? this.isVerifying,
      isResending: isResending ?? this.isResending,
      cooldownSeconds: cooldownSeconds ?? this.cooldownSeconds,
      error: clearError ? null : (error ?? this.error),
      verified: verified ?? this.verified,
      isNewUser: isNewUser ?? this.isNewUser,
    );
  }
}

class PhoneOtpController extends FamilyNotifier<PhoneOtpState, String> {
  Timer? _timer;

  @override
  PhoneOtpState build(String phone) {
    ref.onDispose(() => _timer?.cancel());
    _timer = Timer.periodic(const Duration(seconds: 1), _tick);
    return PhoneOtpState(phone: phone);
  }

  void _tick(Timer timer) {
    final remaining = state.cooldownSeconds - 1;
    if (remaining <= 0) {
      timer.cancel();
      state = state.copyWith(cooldownSeconds: 0);
    } else {
      state = state.copyWith(cooldownSeconds: remaining);
    }
  }

  void _startCooldown(int seconds) {
    _timer?.cancel();
    state = state.copyWith(cooldownSeconds: seconds);
    _timer = Timer.periodic(const Duration(seconds: 1), _tick);
  }

  void updateCode(String value) {
    state = state.copyWith(code: value, clearError: true);
  }

  Future<void> resend() async {
    if (state.cooldownSeconds > 0 || state.isResending) return;
    state = state.copyWith(isResending: true, clearError: true);
    try {
      final result = await ref.read(authRepositoryProvider).sendPhoneOtp(phone: state.phone);
      state = state.copyWith(isResending: false);
      _startCooldown(result.retryAfterSeconds);
    } on AppException catch (e) {
      state = state.copyWith(isResending: false, error: e);
    }
  }

  Future<void> verify() async {
    if (state.code.length != AppConstants.otpLength || state.isVerifying) return;
    state = state.copyWith(isVerifying: true, clearError: true);
    try {
      final tokens = await ref.read(authRepositoryProvider).verifyPhoneOtp(
            phone: state.phone,
            code: state.code,
          );
      final user = tokens.user ?? AppUser(id: '', phone: state.phone);
      await ref.read(sessionControllerProvider.notifier).completeLogin(
            accessToken: tokens.accessToken,
            refreshToken: tokens.refreshToken,
            user: user,
          );
      state = state.copyWith(
        isVerifying: false,
        verified: true,
        isNewUser: tokens.isNewUser,
      );
    } on AppException catch (e) {
      state = state.copyWith(isVerifying: false, error: e);
    }
  }
}

final phoneOtpControllerProvider =
    NotifierProvider.family<PhoneOtpController, PhoneOtpState, String>(PhoneOtpController.new);
