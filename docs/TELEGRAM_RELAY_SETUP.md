# Telegram Bot Relay Setup for YouShop phone registration

Hugging Face Spaces in this deployment cannot reliably reach Telegram Bot API
directly. The Google Apps Script relay therefore proxies the verification
bot's `getMe`, `getUpdates`, and `sendMessage` calls. Phone registration
uses **@VERIFICATIONYOUSHOPBOT**, not Telegram Gateway.

## Apps Script project

1. Open <https://script.google.com> and open the existing YouShop relay project.
2. Replace the entire `Code.gs` content with
   [`infrastructure/google-apps-script/telegram-relay.gs`](../infrastructure/google-apps-script/telegram-relay.gs)
   from this repository.
3. In **Project Settings → Script Properties**, set:
   - `RELAY_SECRET`: the same long random value used by the backend.
   - `TELEGRAM_BOT_TOKEN`: the BotFather HTTP API token for
     `@VERIFICATIONYOUSHOPBOT`.
   - `TELEGRAM_GATEWAY_TOKEN` is optional and is not used for bot-based
     phone registration. It may remain if another legacy feature needs it.
4. Save the script properties.
5. Choose **Deploy → Manage deployments → Edit** (pencil) → select **New
   version** → **Deploy**. Keep the existing Web App URL.

Do not put the bot token in the script source. Store it only in Script
Properties and Hugging Face Secrets.

## Hugging Face Space secrets

Keep these values in **Space → Settings → Variables and secrets**:

| Secret | Value |
|---|---|
| `TELEGRAM_BOT_TOKEN` | BotFather token for `@VERIFICATIONYOUSHOPBOT` |
| `TELEGRAM_BOT_USERNAME` | `VERIFICATIONYOUSHOPBOT` (without @) |
| `TELEGRAM_GATEWAY_PROXY_URL` | Existing Apps Script Web App URL ending in `/exec` |
| `TELEGRAM_GATEWAY_PROXY_SECRET` | Exact same value as Apps Script `RELAY_SECRET` |
| `ENV` | `production` |

The proxy URL/secret variable names are retained for compatibility with the
existing relay and email integration. They now also carry Bot API requests.
The backend does not need `TELEGRAM_GATEWAY_TOKEN` for phone registration.

Restart the Space after saving the secrets. On startup, the log should show
that the verification bot is enabled via the relay. If the relay check fails,
the backend fails closed for phone OTP; it does **not** silently switch to
Telegram Gateway.

## One-time bot setup

The backend uses long polling through Apps Script. Ensure no webhook is
configured for this bot; Telegram does not allow `getUpdates` while a webhook
is active. If a webhook was configured previously, remove it once through
BotFather/Telegram Bot API tooling before restarting the Space.

Only one live backend instance should poll this bot token at a time.

## Expected registration flow

1. User enters their phone number in YouShop.
2. The API returns a short-lived, one-time deep link to the bot.
3. User opens the bot and presses **Start**.
4. Bot requests the user's own Telegram contact. The backend checks that
   Telegram's contact user ID equals the sender ID and that the shared phone
   matches the number entered in YouShop.
5. User returns to YouShop and requests the OTP again. The bot sends the code
   to the verified Telegram chat.
6. User enters the code in YouShop; the API verifies it and creates/logs in
   the account.

The phone number is never included in the deep-link payload. Contact
ownership is checked before a chat can be linked.

## Apps Script updates

When changing the script later, use **Deploy → Manage deployments → Edit →
New version → Deploy**. This preserves the current Web App URL. Creating a
new deployment creates a new URL and requires updating the Hugging Face
`TELEGRAM_GATEWAY_PROXY_URL` secret.

## Troubleshooting

- `relay: TELEGRAM_BOT_TOKEN not configured`: add the bot token to Apps
  Script **Script Properties**, not just Hugging Face.
- `verification bot is configured but relay/Bot API check failed`: verify
  the Web App is deployed to **Anyone**, the URL ends in `/exec`, and the
  relay secret matches exactly.
- `getUpdates` returns a conflict: remove the bot webhook and ensure only
  one backend replica is polling.
- Never paste bot tokens or relay secrets into chat, screenshots, source
  code, or public issue reports.
