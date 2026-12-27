# SMS / OTP Delivery Options

TajikShop supports four ways to get an OTP code to a user, chosen so the
app always works and can be upgraded to real SMS with zero code changes —
only environment configuration.

## 1. Console-OTP (default, zero setup)

`send-otp` / `verify-otp` with `otp.ConsoleSender`: the code is written to
the server log instead of sent anywhere. This is what runs when none of the
options below is configured. Good for local development and CI; not for
real users.

## 2. Telegram verification bot — primary YouShop phone registration

Phone registration is performed through `@VERIFICATIONYOUSHOPBOT`. It is
not Telegram Gateway OTP delivery.

1. The app sends `POST /auth/send-phone-otp` with the phone in E.164 format.
2. If the phone is not linked, the API returns `TELEGRAM_NOT_LINKED` and
   a short-lived deep link containing a random one-time token.
3. The user opens the bot and presses **Start**.
4. The bot asks the user to share their own Telegram contact. The backend
   verifies that Telegram's `contact.user_id` matches the sender and that
   the shared number matches the number entered in YouShop.
5. The user returns to YouShop and requests the code again. The bot sends
   the OTP to the verified chat.
6. The user enters the OTP in YouShop; the backend verifies it and creates
   or logs into the account.

The challenge expires after 10 minutes and is single-use. A phone number
is never placed in the deep-link payload.

### Hosting through Hugging Face

Hugging Face cannot reliably reach Telegram Bot API directly in this
deployment. The existing Google Apps Script relay proxies the bot's
`getMe`, `getUpdates`, and `sendMessage` calls. Configure:

- `TELEGRAM_BOT_TOKEN` — BotFather token in Hugging Face Secrets.
- `TELEGRAM_BOT_USERNAME` — `VERIFICATIONYOUSHOPBOT`, without @.
- `TELEGRAM_GATEWAY_PROXY_URL` — existing Apps Script Web App URL.
- `TELEGRAM_GATEWAY_PROXY_SECRET` — same secret as Apps Script
  `RELAY_SECRET`.
- Apps Script **Script Properties** must also contain
  `TELEGRAM_BOT_TOKEN` with the same bot token.
- `ENV=production`.

The relay setup is documented in `docs/TELEGRAM_RELAY_SETUP.md`. If bot
credentials are configured, the backend uses the bot path only. It does not
silently fall back to Telegram Gateway. If the relay is unavailable in
production, phone OTP fails closed without logging the code.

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

For the YouShop phone-registration flow, use `@VERIFICATIONYOUSHOPBOT`
through the Google Apps Script relay. Telegram Gateway is a separate legacy
delivery option and is not used when the verification bot credentials are
configured. Firebase Phone Auth remains an optional alternative only if the
project intentionally enables that separate flow.
