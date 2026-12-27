package otp

import (
	"context"
	"strings"

	"tajikshop/api/internal/pkg/apperr"
)

// RoutingSender keeps phone and email OTP delivery independent while the
// same OTPManager owns code generation, hashing, expiry, and verification.
type RoutingSender struct {
	phone Sender
	email Sender
}

func NewRoutingSender(phoneSender, emailSender Sender) *RoutingSender {
	return &RoutingSender{phone: phoneSender, email: emailSender}
}

func (r *RoutingSender) Send(ctx context.Context, recipient, code string) error {
	if strings.HasPrefix(recipient, "+") {
		if r.phone == nil {
			return apperr.New(apperr.CodeOTPDeliveryUnavailable, nil)
		}
		return r.phone.Send(ctx, recipient, code)
	}
	if r.email == nil {
		return apperr.New(apperr.CodeOTPDeliveryUnavailable, nil)
	}
	return r.email.Send(ctx, recipient, code)
}

// UnavailableSender is used in production when no real phone-delivery
// provider is configured. It prevents OTP codes from being written to logs.
type UnavailableSender struct{}

func NewUnavailableSender() *UnavailableSender { return &UnavailableSender{} }

func (UnavailableSender) Send(context.Context, string, string) error {
	return apperr.New(apperr.CodeOTPDeliveryUnavailable, nil)
}
