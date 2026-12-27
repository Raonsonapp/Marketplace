/**
 * Telegram Gateway relay — Google Apps Script Web App.
 *
 * Why this exists: some hosts (observed: Hugging Face Spaces) cannot reach
 * Telegram's servers at all — every OTP send attempt times out, on every
 * phone number, regardless of client timeout. A Cloudflare Worker relay was
 * tried first, but the same host turned out to have Cloudflare's entire
 * edge network blocked too (cloudflare.com and discord.com timed out
 * identically, not just Telegram and workers.dev) — so a Cloudflare-hosted
 * relay could never have worked, custom domain or not. Google's network was
 * reachable from that same host, so this relay lives on Google Apps Script
 * instead: completely free, no billing account, deployed from
 * script.google.com with nothing but a Google account.
 *
 * Unlike a Cloudflare Worker, an Apps Script Web App cannot read arbitrary
 * incoming request headers — so the shared secret and the Telegram Gateway
 * token are handled differently here than in the (now unused) Cloudflare
 * version: the secret travels as a "relay_secret" field in the JSON body,
 * and the Telegram Gateway token lives only in this script's own Script
 * Properties, never sent from the backend at all.
 *
 * Deployment — see docs/TELEGRAM_RELAY_SETUP.md for the full walkthrough:
 *   1. script.google.com -> New project -> paste this file's contents.
 *   2. Project Settings (gear icon) -> Script Properties -> add
 *      RELAY_SECRET and TELEGRAM_BOT_TOKEN. TELEGRAM_GATEWAY_TOKEN is
 *      only needed if the legacy Gateway branch is used.
 *   3. Deploy -> New deployment -> type "Web app" -> Execute as: Me ->
 *      Who has access: Anyone -> Deploy -> copy the /exec URL.
 *   4. On the backend, set TELEGRAM_GATEWAY_PROXY_URL to that URL and
 *      TELEGRAM_GATEWAY_PROXY_SECRET to the same RELAY_SECRET value.
 */

var TELEGRAM_GATEWAY_HOST = "https://gatewayapi.telegram.org";
var TELEGRAM_BOT_HOST = "https://api.telegram.org";

function doPost(e) {
  var props = PropertiesService.getScriptProperties();
  var relaySecret = props.getProperty("RELAY_SECRET");
  var telegramToken = props.getProperty("TELEGRAM_GATEWAY_TOKEN");

  var body;
  try {
    body = JSON.parse(e.postData.contents);
  } catch (err) {
    return jsonResponse({ ok: false, error: "relay: invalid JSON body" });
  }

  if (!relaySecret || body.relay_secret !== relaySecret) {
    return jsonResponse({ ok: false, error: "relay: unauthorized" });
  }

  // kind="email": an OTP code (or any transactional mail) sent with Apps
  // Script's built-in MailApp, i.e. from the Google account that owns this
  // script — free, no API key, no SMTP port (which this backend's host
  // blocks). Quota: ~100 recipients/day on a consumer Gmail account,
  // 1500/day on Workspace.
  if (body.kind === "email") {
    if (!body.to) {
      return jsonResponse({ ok: false, error: "relay: missing 'to'" });
    }
    try {
      MailApp.sendEmail({
        to: body.to,
        subject: body.subject || "Verification code",
        body: body.body || "",
        name: body.from_name || "YouShop",
      });
      return jsonResponse({ ok: true });
    } catch (err) {
      // Most commonly the daily MailApp quota being exhausted.
      return jsonResponse({ ok: false, error: "relay: sendEmail failed: " + String(err) });
    }
  }

  // kind="bot_api": proxy the verification bot's Bot API calls. This lets
  // Hugging Face poll updates and send bot messages without direct Telegram
  // network access. Only the three required methods are exposed.
  if (body.kind === "bot_api") {
    var botToken = props.getProperty("TELEGRAM_BOT_TOKEN");
    var method = String(body.method || "");
    var allowed = { getMe: true, getUpdates: true, sendMessage: true, deleteWebhook: true };
    if (!botToken) return jsonResponse({ ok: false, description: "relay: TELEGRAM_BOT_TOKEN not configured" });
    if (!allowed[method]) return jsonResponse({ ok: false, description: "relay: Bot API method not allowed" });

    var params = body.params || {};
    var apiUrl = TELEGRAM_BOT_HOST + "/bot" + botToken + "/" + method;
    var fetchOptions = { muteHttpExceptions: true };

    if (method === "getUpdates" || method === "getMe") {
      var query = [];
      Object.keys(params).forEach(function (key) {
        if (params[key] !== undefined && params[key] !== null) {
          query.push(encodeURIComponent(key) + "=" + encodeURIComponent(
            typeof params[key] === "object" ? JSON.stringify(params[key]) : String(params[key])
          ));
        }
      });
      if (query.length) apiUrl += "?" + query.join("&");
      fetchOptions.method = "get";
    } else {
      fetchOptions.method = "post";
      fetchOptions.contentType = "application/json";
      fetchOptions.payload = JSON.stringify(params);
    }

    try {
      var apiResponse = UrlFetchApp.fetch(apiUrl, fetchOptions);
      return ContentService.createTextOutput(apiResponse.getContentText()).setMimeType(
        ContentService.MimeType.JSON
      );
    } catch (err) {
      return jsonResponse({ ok: false, description: "relay: Bot API request failed" });
    }
  }

  // kind="bot_message": a plain owner-alert (new seller application, new
  // support message) sent via the Bot API. Needs a TELEGRAM_BOT_TOKEN
  // script property; the target chat is the owner's TELEGRAM_ADMIN_CHAT_ID
  // (passed as body.chat_id by the backend).
  if (body.kind === "bot_message") {
    var botToken = props.getProperty("TELEGRAM_BOT_TOKEN");
    if (!botToken) {
      return jsonResponse({ ok: false, error: "relay: TELEGRAM_BOT_TOKEN not configured" });
    }
    var botResp = UrlFetchApp.fetch(TELEGRAM_BOT_HOST + "/bot" + botToken + "/sendMessage", {
      method: "post",
      contentType: "application/json",
      payload: JSON.stringify({ chat_id: body.chat_id, text: body.text }),
      muteHttpExceptions: true,
    });
    return ContentService.createTextOutput(botResp.getContentText()).setMimeType(
      ContentService.MimeType.JSON,
    );
  }

  // Default: an OTP verification code via Telegram Gateway.
  if (!telegramToken) {
    return jsonResponse({ ok: false, error: "relay: TELEGRAM_GATEWAY_TOKEN not configured" });
  }

  var payload = {
    phone_number: body.phone_number,
    code: body.code,
    ttl: body.ttl,
  };

  var response = UrlFetchApp.fetch(TELEGRAM_GATEWAY_HOST + "/sendVerificationMessage", {
    method: "post",
    contentType: "application/json",
    headers: { Authorization: "Bearer " + telegramToken },
    payload: JSON.stringify(payload),
    muteHttpExceptions: true,
  });

  return ContentService.createTextOutput(response.getContentText()).setMimeType(
    ContentService.MimeType.JSON,
  );
}

function jsonResponse(obj) {
  return ContentService.createTextOutput(JSON.stringify(obj)).setMimeType(ContentService.MimeType.JSON);
}
