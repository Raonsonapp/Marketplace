# SMS / OTP Delivery Options

TajikShop supports four ways to get an OTP code to a user, chosen so the
app always works and can be upgraded to real SMS with zero code changes —
only environment configuration.

## 1. Console-OTP (default, zero setup)

`send-otp` / `verify-otp` with `otp.ConsoleSender`: the code is written to
the server log instead of sent anywhere. This is what runs when none of the
options below is configured. Good for local development and CI; not for
real users.

## 2. Telegram verification bot — YouShop phone registration

A regular BotFather bot can message a person only after they have opened
the bot. YouShop uses a phone-ownership check before storing that chat link.

The flow is:

1. The app sends `POST /auth/send-phone-otp` with the phone in E.164 format
   (for example `+992901234567`).
2. If the number is not linked yet, the API returns
   `TELEGRAM_NOT_LINKED` with a short-lived `details.deep_link`. The link
   contains a random, one-time opaque token — never the phone number.
3. The app opens the link. The user presses **Start** in Telegram.
4. The bot asks the user to press **Share my phone number**. The backend
   accepts the contact only when Telegram's `contact.user_id` matches the
   sender's Telegram user ID and the shared phone exactly matches the number
   entered in YouShop.
5. The challenge expires after 10 minutes and can be consumed once. Only
   then is the phone-to-chat mapping saved. The user returns to YouShop and
   retries **Get code**; the backend sends the 6-digit OTP to that chat.
6. On `POST /auth/verify-phone-otp`, the backend checks the code, creates
   the customer account if needed, and issues the normal access/refresh
   session tokens.

This contact-sharing check is important: simply typing another person's
phone number or opening a forwarded deep link must not let someone claim
that number.

Setup:

1. Create the bot with [@BotFather](https://t.me/BotFather), then copy its
   **HTTP API token**. Do not publish or share the token.
2. Set these backend environment secrets:
   - `TELEGRAM_BOT_TOKEN` — the token from BotFather.
   - `TELEGRAM_BOT_USERNAME` — `VERIFICATIONYOUSHOPBOT` (without the
     leading `@`).
3. Redeploy. At startup, the API checks Telegram's `getMe` endpoint and
   starts a long-polling `getUpdates` worker. No public webhook is needed.
   The log should say `otp: Telegram verification bot enabled`.
4. If the host cannot reach `api.telegram.org`, the bot path is not enabled.
   If `TELEGRAM_GATEWAY_TOKEN` is configured, the backend uses Telegram
   Gateway for phone OTP. In production, if neither phone provider is
   reachable/configured, phone OTP returns `OTP_DELIVERY_UNAVAILABLE`;
   codes are never written to logs. The Apps Script email relay is only for
   legacy email OTP and is not used to deliver a phone code. Console delivery
   is available only outside production.

Keep the bot token in Hugging Face Space / Render Secrets, never in source
code, Flutter assets, or GitHub commits. Only one running backend instance
should poll this bot token at a time; remove any previously configured
Telegram webhook before using long polling.

## 3. Telegram Gateway — no linking step, needs a separate signup

**Why this one:** it requires no billing account, and delivery is free
whenever the recipient has Telegram installed — which covers the large
majority of phone numbers in Tajikistan, the rest of Central Asia, and
Russia, exactly the regions this app targets. Telegram only charges (from a
small free credit new accounts start with) if it has to fall back to a real
SMS text.

Setup:
1. Open <https://gateway.telegram.org>, sign in with a Telegram account.
2. Create an API token (Account → API access).
3. Set `TELEGRAM_GATEWAY_TOKEN` in the backend's environment.

Once set, `cmd/server/main.go` automatically switches `otp.Sender` from
`ConsoleSender` to `otp.TelegramGatewaySender`
(`internal/pkg/otp/telegram.go`) — no other code changes. The code is still
generated, bcrypt-hashed, and verified entirely by TajikShop's own
`OTPManager` (see `docs/SECURITY.md`); Telegram is purely the delivery
channel, exactly like an SMS gateway would be.

**If the backend host can't reach Telegram at all:** some hosts (observed:
Hugging Face Spaces) fail every single request to
`gatewayapi.telegram.org`/`api.telegram.org` with a TLS handshake timeout —
a network-level block on that host, not something fixable by raising
timeouts. If the server log shows `net/http: TLS handshake timeout` (or
`TLS handshake failure`) no matter how long the configured timeout is, see
`docs/TELEGRAM_RELAY_SETUP.md` — a free Google Apps Script relay that
routes around it in about five minutes, no code changes needed on top of
what's already here.

## 4. Firebase Phone Auth — alternative, client-driven

A different shape of integration: instead of TajikShop generating the code,
Firebase's own infrastructure sends and verifies the SMS code on the
device, and the backend (`POST /auth/firebase-verify`) only checks that the
resulting ID token is genuine. See `docs/FIREBASE_SETUP.md` for the full
setup. Worth knowing before choosing this one: Firebase Phone Auth requires
the Firebase project to be on the **Blaze (pay-as-you-go)** plan — a billing
account must be attached even though typical usage stays inside the free
monthly quota. If you'd rather avoid attaching billing at all, use Telegram
Gateway instead; both can also be left enabled side by side, and the mobile
app can offer either as a sign-in option.

## Recommendation

For a Tajikistan-focused launch with no billing account requirement: if you
already have a Telegram bot, set `TELEGRAM_BOT_TOKEN`/`TELEGRAM_BOT_USERNAME`
— it's the fastest path from what most people already have. If a one-time
"open the bot and press Start" step per user isn't acceptable, apply for
Telegram Gateway instead and set `TELEGRAM_GATEWAY_TOKEN`. Leave
`FIREBASE_WEB_API_KEY` unset either way unless you specifically want
client-driven Firebase verification. All three are already wired end-to-end
and require only environment variables to switch on.
