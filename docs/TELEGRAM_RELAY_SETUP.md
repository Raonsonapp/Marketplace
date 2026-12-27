# YouShop Telegram Verification Bot

Phone registration uses the dedicated `@VERIFICATIONYOUSHOPBOT` directly
from the Go API running in the Hugging Face Space. Google Apps Script and
Cloudflare Workers are not required for this phone-registration flow.

## Hugging Face Space secrets

Set these in **Space → Settings → Variables and secrets**:

| Secret | Value |
|---|---|
| `TELEGRAM_BOT_TOKEN` | BotFather token for `@VERIFICATIONYOUSHOPBOT` |
| `TELEGRAM_BOT_USERNAME` | `VERIFICATIONYOUSHOPBOT` (without @) |
| `ENV` | `production` |

Keep the bot token private. Do not put it in GitHub, source files, screenshots,
or chat messages.

The optional `TELEGRAM_GATEWAY_PROXY_URL` and
`TELEGRAM_GATEWAY_PROXY_SECRET` are not needed for bot-based phone
registration. They may remain configured for separate legacy email or
Telegram Gateway integrations.

## Bot requirements

- Use a dedicated bot token for `@VERIFICATIONYOUSHOPBOT`.
- Do not configure a Telegram webhook for this bot while this backend uses
  `getUpdates` long polling. Telegram does not allow a webhook and long
  polling to consume updates for the same bot at the same time.
- Run only one live backend replica polling this bot token.
- The user must press Start from the app's one-time deep link and share their
  own Telegram contact.

## Registration flow

1. User enters a phone number in YouShop.
2. API creates a short-lived, one-time challenge and returns the bot deep link.
3. User opens `@VERIFICATIONYOUSHOPBOT`, presses Start, and shares their own
   Telegram contact.
4. Backend verifies that Telegram's contact user ID equals the sender ID and
   that the shared phone matches the phone entered in YouShop.
5. User returns to YouShop and requests the OTP again.
6. Backend sends the OTP directly through Telegram Bot API to the verified
   chat. The code is hashed and verified by the API's OTP manager.
7. User enters the code in the app; the API completes registration or login.

The phone number is never embedded in the deep-link payload. Contact ownership
is checked before a Telegram chat is linked.

## Verification after deployment

After saving the Space secrets, restart the Space and inspect its runtime logs.
A successful startup should include:

```text
otp: verification bot enabled directly via Telegram Bot API (@VERIFICATIONYOUSHOPBOT)
```

If the log instead reports that the Bot API check failed, inspect the actual
network error from the Space before enabling any relay. Never log or share
the bot token or OTP values.
