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
	"time"

	"tajikshop/api/internal/pkg/apperr"
)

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
func TelegramBotReachable(token string, timeout time.Duration) bool {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, "https://api.telegram.org/bot"+token+"/getMe", nil)
	if err != nil {
		return false
	}
	resp, err := client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	return resp.StatusCode >= 200 && resp.StatusCode < 300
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
}

func NewTelegramBotSender(token, botUsername string, lookup ChatIDLookup, challenges LinkChallengeIssuer) *TelegramBotSender {
	return &TelegramBotSender{
		token: token, botUsername: botUsername, lookup: lookup, challenges: challenges,
		httpClient: &http.Client{Timeout: 8 * time.Second},
		baseURL: "https://api.telegram.org",
	}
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

	body, err := json.Marshal(telegramBotSendMessageRequest{
		ChatID: chatID,
		Text: fmt.Sprintf("YouShop: рамзи тасдиқи шумо %s аст. Онро ба ҳеҷ кас нагӯед.", code),
	})
	if err != nil {
		return fmt.Errorf("otp: marshal Telegram bot request: %w", err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		t.baseURL+"/bot"+t.token+"/sendMessage", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("otp: build Telegram bot request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := t.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("otp: Telegram bot request failed: %w", err)
	}
	defer resp.Body.Close()
	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("otp: read Telegram bot response: %w", err)
	}
	var parsed telegramBotAPIResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return fmt.Errorf("otp: parse Telegram bot response: %w", err)
	}
	if !parsed.OK {
		return fmt.Errorf("otp: Telegram bot send failed: %s", parsed.Description)
	}
	return nil
}
