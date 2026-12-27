import 'package:flutter/material.dart';
import 'package:flutter/services.dart';
import 'package:flutter_riverpod/flutter_riverpod.dart';
import 'package:go_router/go_router.dart';
import 'package:url_launcher/url_launcher.dart';

import '../../../core/icons/app_icons.dart';
import '../../../core/router/route_paths.dart';
import '../../../core/network/app_exception.dart';
import '../../../core/theme/app_colors.dart';
import '../../../core/theme/app_spacing.dart';
import '../../../core/widgets/primary_button.dart';
import '../../../l10n/app_localizations.dart';
import '../application/phone_auth_controller.dart';

class PhoneEntryScreen extends ConsumerStatefulWidget {
  const PhoneEntryScreen({super.key});

  @override
  ConsumerState<PhoneEntryScreen> createState() => _PhoneEntryScreenState();
}

class _PhoneEntryScreenState extends ConsumerState<PhoneEntryScreen> {
  final _phoneController = TextEditingController(text: '+992');

  @override
  void dispose() {
    _phoneController.dispose();
    super.dispose();
  }

  String _text(String en, String tj, String ru) {
    final language = Localizations.localeOf(context).languageCode;
    if (language == 'ru') return ru;
    if (language == 'tg' || language == 'tj') return tj;
    return en;
  }

  Future<void> _openTelegram(String link) async {
    final uri = Uri.tryParse(link);
    if (uri == null) return;
    await launchUrl(uri, mode: LaunchMode.externalApplication);
  }

  @override
  Widget build(BuildContext context) {
    final l10n = AppLocalizations.of(context)!;
    final state = ref.watch(phoneEntryControllerProvider);

    ref.listen(phoneEntryControllerProvider, (previous, next) {
      if (next.otpSent) {
        ref.read(phoneEntryControllerProvider.notifier).resetOtpSentFlag();
        context.push(RoutePaths.otp, extra: PhoneOtpRouteArgs(phone: next.rawPhone));
      }
    });

    return Scaffold(
      body: SafeArea(
        child: SingleChildScrollView(
          padding: const EdgeInsets.all(AppSpacing.lg),
          child: Column(
            crossAxisAlignment: CrossAxisAlignment.start,
            children: [
              const SizedBox(height: AppSpacing.xl),
              Container(
                width: 64,
                height: 64,
                decoration: BoxDecoration(
                  gradient: AppColors.primaryGradient,
                  borderRadius: BorderRadius.circular(AppSpacing.cardRadius),
                ),
                child: const Icon(LucideIcons.store, color: Colors.white, size: 32),
              ),
              const SizedBox(height: AppSpacing.lg),
              Text(l10n.authWelcomeTitle, style: Theme.of(context).textTheme.headlineMedium),
              const SizedBox(height: AppSpacing.xs),
              Text(
                _text(
                  'Enter your phone number to continue. We will send a secure code in Telegram.',
                  'Барои идома рақами телефони худро ворид кунед. Рамзи тасдиқ тавассути Telegram меояд.',
                  'Введите номер телефона. Код подтверждения придёт через Telegram.',
                ),
                style: Theme.of(context).textTheme.bodyMedium?.copyWith(
                  color: Theme.of(context).colorScheme.onSurface.withValues(alpha: 0.65),
                ),
              ),
              const SizedBox(height: AppSpacing.xl),
              Text(l10n.authPhoneLabel, style: Theme.of(context).textTheme.labelLarge),
              const SizedBox(height: AppSpacing.xs),
              TextField(
                controller: _phoneController,
                keyboardType: TextInputType.phone,
                autofillHints: const [AutofillHints.telephoneNumber],
                autocorrect: false,
                inputFormatters: [
                  FilteringTextInputFormatter.allow(RegExp(r'[0-9+()\s-]')),
                  LengthLimitingTextInputFormatter(18),
                ],
                onChanged: ref.read(phoneEntryControllerProvider.notifier).updateInput,
                onSubmitted: (_) => ref.read(phoneEntryControllerProvider.notifier).submit(),
                decoration: InputDecoration(
                  prefixIcon: const Icon(LucideIcons.phone),
                  hintText: l10n.authPhoneHint,
                  errorText: state.showFormatError ? l10n.authPhoneInvalid : null,
                ),
              ),
              if (state.error != null) ...[
                const SizedBox(height: AppSpacing.sm),
                Text(
                  state.error is ApiException
                      ? (state.error as ApiException).message
                      : l10n.commonErrorGeneric,
                  style: const TextStyle(color: AppColors.error),
                ),
              ],
              if (state.telegramDeepLink != null) ...[
                const SizedBox(height: AppSpacing.md),
                Container(
                  width: double.infinity,
                  padding: const EdgeInsets.all(AppSpacing.md),
                  decoration: BoxDecoration(
                    color: AppColors.info.withValues(alpha: 0.08),
                    borderRadius: BorderRadius.circular(AppSpacing.cardRadius),
                    border: Border.all(color: AppColors.info.withValues(alpha: 0.25)),
                  ),
                  child: Column(
                    crossAxisAlignment: CrossAxisAlignment.start,
                    children: [
                      Text(
                        _text(
                          'One more step',
                          'Як қадами дигар',
                          'Ещё один шаг',
                        ),
                        style: Theme.of(context).textTheme.titleSmall,
                      ),
                      const SizedBox(height: AppSpacing.xs),
                      Text(
                        _text(
                          'Open the verification bot, press Start, share your own phone number, then return here and request the code again.',
                          'Боти тасдиқро кушоед, Start-ро пахш кунед, рақами шахсии худро мубодила кунед, баъд ба ин ҷо баргашта рамзро боз дархост кунед.',
                          'Откройте бота подтверждения, нажмите Start, поделитесь своим номером телефона, затем вернитесь сюда и запросите код повторно.',
                        ),
                        style: Theme.of(context).textTheme.bodySmall,
                      ),
                      const SizedBox(height: AppSpacing.md),
                      OutlinedButton.icon(
                        onPressed: () => _openTelegram(state.telegramDeepLink!),
                        icon: const Icon(Icons.telegram),
                        label: Text(l10n.authOpenTelegramBot),
                      ),
                    ],
                  ),
                ),
              ],
              const SizedBox(height: AppSpacing.xl),
              PrimaryButton(
                label: l10n.authSendCode,
                isLoading: state.isSubmitting,
                onPressed: () => ref.read(phoneEntryControllerProvider.notifier).submit(),
              ),
              const SizedBox(height: AppSpacing.md),
              Center(
                child: Text(
                  _text(
                    'Supported numbers: +992 (Tajikistan) and +7 (Russia)',
                    'Рақамҳои дастгиришаванда: +992 (Тоҷикистон) ва +7 (Россия)',
                    'Поддерживаются номера: +992 (Таджикистан) и +7 (Россия)',
                  ),
                  textAlign: TextAlign.center,
                  style: Theme.of(context).textTheme.bodySmall?.copyWith(
                    color: Theme.of(context).colorScheme.onSurface.withValues(alpha: 0.55),
                  ),
                ),
              ),
            ],
          ),
        ),
      ),
    );
  }
}
