package otp

import (
	"context"
	"testing"
)

type recordingSender struct {
	recipient string
	code string
}

func (r *recordingSender) Send(_ context.Context, recipient, code string) error {
	r.recipient, r.code = recipient, code
	return nil
}

func TestRoutingSenderSeparatesPhoneAndEmail(t *testing.T) {
	phone := &recordingSender{}
	email := &recordingSender{}
	sender := NewRoutingSender(phone, email)

	if err := sender.Send(context.Background(), "+992901234567", "123456"); err != nil {
		t.Fatal(err)
	}
	if phone.recipient != "+992901234567" || email.recipient != "" {
		t.Fatalf("phone route mismatch: phone=%+v email=%+v", phone, email)
	}

	if err := sender.Send(context.Background(), "person@example.com", "654321"); err != nil {
		t.Fatal(err)
	}
	if email.recipient != "person@example.com" || phone.code != "123456" {
		t.Fatalf("email route mismatch: phone=%+v email=%+v", phone, email)
	}
}
