# YouShop Telegram Verification Bot — Hugging Face + Google Apps Script relay

The YouShop Hugging Face Space cannot complete TLS connections to
`api.telegram.org` (runtime logs show a TLS handshake timeout). Increasing
Go HTTP timeouts does not repair a blocked network route. Route Bot API
requests through the Google Apps Script relay already included in this repo.
The app continues to use the dedicated `@VERIFICATIONYOUSHOPBOT`; Telegram
Gateway is not used for phone OTP.

## Configure Google Apps Script

1. Open [script.google.com](https://script.google.com) and create a project.
2. Paste the complete `infrastructure/google-apps-script/telegram-relay.gs`
   file into `Code.gs`.
3. Open **Project Settings → Script Properties** and add:
   - `RELAY_SECRET`: a long random secret (32+ characters).
   - `TELEGRAM_BOT_TOKEN`: BotFather token for `@VERIFICATIONYOUSHOPBOT`.
4. Choose **Deploy → New deployment → Web app**.
5. Set **Execute as: Me** and **Who has access: Anyone**. Deploy and copy
   the URL ending in `/exec`.
6. If the script is changed later, use **Manage deployments → Edit → New
   version → Deploy** to publish the updated version.

The relay permits only `getMe`, `deleteWebhook`, `getUpdates`, and
`sendMessage` for the bot. It checks the shared secret in the JSON body.
The bot token stays in Apps Script Script Properties and is not sent from
the backend to the relay.

## Configure Hugging Face Space

In **YouShop Space → Settings → Variables and secrets**, set:

| Name | Value |
|---|---|
| `ENV` | `production` |
| `TELEGRAM_BOT_TOKEN` | Same bot token |
| `TELEGRAM_BOT_USERNAME` | `VERIFICATIONYOUSHOPBOT` (without @) |
| `TELEGRAM_GATEWAY_PROXY_URL` | Apps Script Web App `/exec` URL |
| `TELEGRAM_GATEWAY_PROXY_SECRET` | Same value as Apps Script `RELAY_SECRET` |

Do not put tokens or secrets in GitHub files, screenshots, or chat messages.
Use a dedicated token for this bot; do not reuse another bot's token.

## Verify deployment

Restart the Space. Successful startup should log:

```text
otp: verification bot enabled through Google Apps Script relay with long polling (@VERIFICATIONYOUSHOPBOT)
```

Then test the complete flow:
1. Enter a supported phone number in YouShop.
2. Open the one-time bot link, press Start, and share your own contact.
3. Confirm the bot says the number is verified.
4. Return to YouShop and request the OTP again.
5. Confirm the code arrives in the linked bot chat.
6. Enter it in the app and verify registration/login completes.

The backend checks that the shared Telegram contact belongs to the sender
and matches the entered phone. The link challenge is one-time and expires
after 10 minutes. Only one backend replica may long-poll this bot token;
the backend removes an old webhook before starting polling.

Keep the bot token and relay secret private. The relay also supports the
existing email delivery integration. No Cloudflare Worker or Telegram
Gateway is needed for this bot-registration flow.
