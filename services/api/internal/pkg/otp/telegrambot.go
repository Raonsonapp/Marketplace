package otp

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net"
	"strings"
	"time"

	"tajikshop/api/internal/pkg/apperr"
)

// newTelegramHTTPClient uses explicit connection and TLS timeouts for Telegram Bot API calls.
// Kept in package otp because Go package-private helpers cannot be shared across packages.
func newTelegramHTTPClient(timeout time.Duration) *http.Client {
	transport := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   30 * time.Second,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   60 * time.Second,
		ResponseHeaderTimeout: 40 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
		ForceAttemptHTTP2:     true,
	}
	return &http.Client{Timeout: timeout, Transport: transport}
}

// ChatIDLookup resolves a phone number to the Telegram chat that confirmed it.
type ChatIDLookup interface {
	ChatIDForPhone(ctx context.Context, phone string) (chatID int64, found bool, err error)
}

// LinkChallengeIssuer persists a short-lived challenge before the app opens
// the bot. The raw token is never stored by the repository.
type LinkChallengeIssuer interface {
	CreateLinkChallenge(ctx context.Context, phone, token string, expiresAt time.Time) error
}

// TelegramBotReachable checks whether this deployment can reach Telegram's
// Bot API before enabling a login method that depends on it.
// CheckTelegramBot returns a safe diagnostic for Bot API connectivity.
// It never includes the bot token in returned errors.
func CheckTelegramBot(token string, timeout time.Duration, relay ...string) error {
	if strings.TrimSpace(token) == "" { return fmt.Errorf("TELEGRAM_BOT_TOKEN is empty") }
	client := newTelegramHTTPClient(timeout)
	var req *http.Request
	var err error
	if len(relay) >= 2 && strings.TrimSpace(relay[0]) != "" && strings.TrimSpace(relay[1]) != "" {
		payload, marshalErr := json.Marshal(map[string]any{"kind":"bot_api","method":"getMe","params":map[string]any{},"relay_secret":relay[1]})
		if marshalErr != nil { return fmt.Errorf("marshal Telegram relay request: %w", marshalErr) }
		req, err = http.NewRequest(http.MethodPost, relay[0], bytes.NewReader(payload))
	} else {
		endpoint := "https://api.telegram.org/bot" + strings.TrimSpace(token) + "/getMe"
		req, err = http.NewRequest(http.MethodGet, endpoint, nil)
	}
	if err != nil { return fmt.Errorf("create Telegram request: %w", err) }
	if req.Method == http.MethodPost { req.Header.Set("Content-Type", "application/json") }
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("network request to api.telegram.org failed: %w", err)
	}
	defer resp.Body.Close()
	body, readErr := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if readErr != nil {
		return fmt.Errorf("read Telegram response: %w", readErr)
	}
	var parsed telegramBotAPIResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("Telegram returned HTTP %d with an unreadable response", resp.StatusCode)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("Telegram returned HTTP %d: %s", resp.StatusCode, parsed.Description)
	}
	if !parsed.OK {
		return fmt.Errorf("Telegram rejected the bot token or request: %s", parsed.Description)
	}
	return nil
}

// TelegramBotReachable is retained for existing callers and tests.
func TelegramBotReachable(token string, timeout time.Duration, relay ...string) bool {
	return CheckTelegramBot(token, timeout) == nil
}

const telegramLinkChallengeTTL = 10 * time.Minute

// TelegramBotSender delivers an OTP to a user who has explicitly linked
// their Telegram chat. New links use random, one-time challenges; phone
// numbers are never embedded in Telegram deep links.
type TelegramBotSender struct {
	token       string
	botUsername string
	lookup      ChatIDLookup
	challenges  LinkChallengeIssuer
	httpClient  *http.Client
	baseURL     string
	relayURL    string
	relaySecret string
}

func NewTelegramBotSender(token, botUsername string, lookup ChatIDLookup, challenges LinkChallengeIssuer, relay ...string) *TelegramBotSender {
	s := &TelegramBotSender{
		token: token, botUsername: botUsername, lookup: lookup, challenges: challenges,
		httpClient: newTelegramHTTPClient(60 * time.Second),
		baseURL: "https://api.telegram.org",
	}
	if len(relay) >= 2 { s.relayURL, s.relaySecret = relay[0], relay[1] }
	return s
}

func (t *TelegramBotSender) callBotAPI(ctx context.Context, method string, params any) ([]byte, error) {
	var req *http.Request
	var err error
	if t.relayURL != "" && t.relaySecret != "" {
		payload, marshalErr := json.Marshal(map[string]any{"kind":"bot_api","method":method,"params":params,"relay_secret":t.relaySecret})
		if marshalErr != nil { return nil, marshalErr }
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, t.relayURL, bytes.NewReader(payload))
	} else {
		payload, marshalErr := json.Marshal(params)
		if marshalErr != nil { return nil, marshalErr }
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, t.baseURL+"/bot"+t.token+"/"+method, bytes.NewReader(payload))
	}
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.httpClient.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

type telegramBotSendMessageRequest struct {
	ChatID int64  `json:"chat_id"`
	Text   string `json:"text"`
}

type telegramBotAPIResponse struct {
	OK          bool   `json:"ok"`
	Description string `json:"description"`
}

func (t *TelegramBotSender) newDeepLink(ctx context.Context, phone string) (string, error) {
	random := make([]byte, 32)
	if _, err := rand.Read(random); err != nil {
		return "", fmt.Errorf("otp: generate Telegram link challenge: %w", err)
	}
	token := base64.RawURLEncoding.EncodeToString(random)
	if err := t.challenges.CreateLinkChallenge(ctx, phone, token, time.Now().Add(telegramLinkChallengeTTL)); err != nil {
		return "", fmt.Errorf("otp: persist Telegram link challenge: %w", err)
	}
	return "https://t.me/" + t.botUsername + "?start=" + token, nil
}

func (t *TelegramBotSender) Send(ctx context.Context, phone, code string) error {
	chatID, found, err := t.lookup.ChatIDForPhone(ctx, phone)
	if err != nil {
		return fmt.Errorf("otp: Telegram chat lookup: %w", err)
	}
	if !found {
		deepLink, err := t.newDeepLink(ctx, phone)
		if err != nil {
			return err
		}
		return apperr.New(apperr.CodeTelegramNotLinked, map[string]any{"deep_link": deepLink})
	}

	respBody, err := t.callBotAPI(ctx, "sendMessage", telegramBotSendMessageRequest{
		ChatID: chatID,
		Text: fmt.Sprintf("YouShop: рамзи тасдиқи шумо %s аст. Онро ба ҳеҷ кас нагӯед.", code),
	})
	if err != nil { return fmt.Errorf("otp: Telegram bot request failed: %w", err) }
	var parsed telegramBotAPIResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return fmt.Errorf("otp: parse Telegram bot response: %w", err)
	}
	if !parsed.OK { return fmt.Errorf("otp: Telegram bot send failed: %s", parsed.Description) }
	return nil
}
