package otp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"tajikshop/api/internal/pkg/apperr"
)

type fakeChatIDLookup struct {
	chatID int64
	found  bool
	err    error
}

func (f *fakeChatIDLookup) ChatIDForPhone(context.Context, string) (int64, bool, error) {
	return f.chatID, f.found, f.err
}

type fakeLinkChallengeIssuer struct {
	phone string
	token string
	expiry time.Time
}

func (f *fakeLinkChallengeIssuer) CreateLinkChallenge(_ context.Context, phone, token string, expiry time.Time) error {
	f.phone, f.token, f.expiry = phone, token, expiry
	return nil
}

func TestTelegramBotSender_NotLinkedUsesOpaqueSingleUseChallenge(t *testing.T) {
	challenges := &fakeLinkChallengeIssuer{}
	sender := NewTelegramBotSender("test-token", "VERIFICATIONYOUSHOPBOT",
		&fakeChatIDLookup{found: false}, challenges)

	err := sender.Send(context.Background(), "+992901234567", "042817")
	if err == nil {
		t.Fatal("expected an error when the phone has no linked chat")
	}
	ae, ok := apperr.As(err)
	if !ok || ae.Code != apperr.CodeTelegramNotLinked {
		t.Fatalf("expected CodeTelegramNotLinked, got %v", err)
	}
	link, ok := ae.Details["deep_link"].(string)
	if !ok || !strings.HasPrefix(link, "https://t.me/VERIFICATIONYOUSHOPBOT?start=") {
		t.Fatalf("unexpected deep link: %v", ae.Details["deep_link"])
	}
	if strings.Contains(link, "+992") || challenges.phone != "+992901234567" {
		t.Fatal("phone number must not be exposed in the Telegram start payload")
	}
	if len(challenges.token) < 32 || len(challenges.token) > 64 {
		t.Fatalf("challenge token length = %d, want Telegram-safe opaque token", len(challenges.token))
	}
	if !challenges.expiry.After(time.Now()) {
		t.Fatal("challenge must expire in the future")
	}
}

func TestTelegramBotSender_Linked(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body telegramBotSendMessageRequest
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Fatalf("decode request body: %v", err)
		}
		if body.ChatID != 12345 {
			t.Errorf("chat_id = %d, want 12345", body.ChatID)
		}
		_ = json.NewEncoder(w).Encode(telegramBotAPIResponse{OK: true})
	}))
	defer srv.Close()

	sender := NewTelegramBotSender("test-token", "VERIFICATIONYOUSHOPBOT",
		&fakeChatIDLookup{chatID: 12345, found: true}, &fakeLinkChallengeIssuer{})
	sender.baseURL = srv.URL
	if err := sender.Send(context.Background(), "+992901234567", "042817"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}
