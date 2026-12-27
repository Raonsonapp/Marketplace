package telegrambot

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

type fakeLinkStore struct {
	begunToken string
	begunChat  int64
	phone      string
	confirmedChat int64
	beginErr error
	confirmErr error
}

func (f *fakeLinkStore) BeginLinkChallenge(_ context.Context, token string, chatID int64) error {
	f.begunToken, f.begunChat = token, chatID
	return f.beginErr
}

func (f *fakeLinkStore) ConfirmPhoneContact(_ context.Context, chatID int64, phone, _ string) error {
	f.confirmedChat, f.phone = chatID, phone
	return f.confirmErr
}

func newTestPoller(t *testing.T, store *fakeLinkStore) (*Poller, *map[string]any) {
	t.Helper()
	var body map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&body)
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "result": map[string]any{}})
	}))
	t.Cleanup(server.Close)
	poller := NewPoller("test-token", store)
	poller.baseURL = server.URL
	return poller, &body
}

func TestPollerStartBeginsChallengeAndRequestsContact(t *testing.T) {
	store := &fakeLinkStore{}
	poller, sent := newTestPoller(t, store)
	poller.handleUpdate(context.Background(), telegramUpdate{
		Message: &struct {
			Text string `json:"text"`
			Chat struct { ID int64 `json:"id"` } `json:"chat"`
			From struct { ID int64 `json:"id"`; Username string `json:"username"` } `json:"from"`
			Contact *telegramContact `json:"contact"`
		}{
			Text: "/start ABCDEFGHIJKLMNOPQRSTUVWXYZ1234567890abcd",
			Chat: struct { ID int64 `json:"id"` }{ID: 123},
			From: struct { ID int64 `json:"id"`; Username string `json:"username"` }{ID: 456, Username: "testuser"},
		},
	})
	if store.begunChat != 123 || store.begunToken == "" {
		t.Fatalf("challenge not bound to chat: %+v", store)
	}
	markup, ok := (*sent)["reply_markup"].(map[string]any)
	if !ok {
		t.Fatalf("expected contact keyboard, got %#v", *sent)
	}
	keyboard, ok := markup["keyboard"].([]any)
	if !ok || len(keyboard) == 0 {
		t.Fatalf("expected request_contact keyboard, got %#v", markup)
	}
	row, ok := keyboard[0].([]any)
	if !ok || len(row) == 0 {
		t.Fatalf("expected contact keyboard row, got %#v", keyboard)
	}
	button, ok := row[0].(map[string]any)
	if !ok || button["request_contact"] != true {
		t.Fatalf("expected request_contact button, got %#v", row)
	}
}

func TestPollerRejectsContactNotOwnedBySender(t *testing.T) {
	store := &fakeLinkStore{}
	poller, _ := newTestPoller(t, store)
	poller.handleUpdate(context.Background(), telegramUpdate{
		Message: &struct {
			Text string `json:"text"`
			Chat struct { ID int64 `json:"id"` } `json:"chat"`
			From struct { ID int64 `json:"id"`; Username string `json:"username"` } `json:"from"`
			Contact *telegramContact `json:"contact"`
		}{
			Chat: struct { ID int64 `json:"id"` }{ID: 123},
			From: struct { ID int64 `json:"id"`; Username string `json:"username"` }{ID: 456},
			Contact: &telegramContact{PhoneNumber: "+992901234567", UserID: 999},
		},
	})
	if store.phone != "" {
		t.Fatalf("unowned contact was linked: %+v", store)
	}
}

func TestPollerConfirmsOwnSupportedContact(t *testing.T) {
	store := &fakeLinkStore{}
	poller, _ := newTestPoller(t, store)
	poller.handleUpdate(context.Background(), telegramUpdate{
		Message: &struct {
			Text string `json:"text"`
			Chat struct { ID int64 `json:"id"` } `json:"chat"`
			From struct { ID int64 `json:"id"`; Username string `json:"username"` } `json:"from"`
			Contact *telegramContact `json:"contact"`
		}{
			Chat: struct { ID int64 `json:"id"` }{ID: 123},
			From: struct { ID int64 `json:"id"`; Username string `json:"username"` }{ID: 456, Username: "testuser"},
			Contact: &telegramContact{PhoneNumber: "+992 90 123 45 67", UserID: 456},
		},
	})
	if store.confirmedChat != 123 || store.phone != "+992901234567" {
		t.Fatalf("own contact was not normalized and linked: %+v", store)
	}
}
