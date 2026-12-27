package repository

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// TelegramLinkRepository stores phone-to-Telegram-chat links only after
// the user explicitly shares their own Telegram contact and the contact
// matches the phone number entered in YouShop.
type TelegramLinkRepository struct { phoneHashKey []byte }

// NewTelegramLinkRepository builds a TelegramLinkRepository.
func NewTelegramLinkRepository(secret string) *TelegramLinkRepository { return &TelegramLinkRepository{phoneHashKey: []byte(secret)} }

func (r *TelegramLinkRepository) hashPhone(phone string) string {
	mac := hmac.New(sha256.New, r.phoneHashKey)
	_, _ = mac.Write([]byte(phone))
	return hex.EncodeToString(mac.Sum(nil))
}

// ChatIDForPhone returns the linked Telegram chat ID for phone, or
// found=false if the user hasn't completed contact confirmation.
func (r *TelegramLinkRepository) ChatIDForPhone(ctx context.Context, q Querier, phone string) (chatID int64, found bool, err error) {
	row := q.QueryRow(ctx, `SELECT chat_id FROM telegram_links WHERE phone = $1`, phone)
	if err := row.Scan(&chatID); err != nil {
		if isNoRows(err) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("repository: telegram link lookup: %w", err)
	}
	return chatID, true, nil
}

// CreateChallenge stores a short-lived, one-time challenge. Only its hash
// is persisted; the opaque token itself travels in the Telegram deep link.
func (r *TelegramLinkRepository) CreateChallenge(ctx context.Context, q Querier, phone, token string, expiresAt time.Time) error {
	tokenSum := sha256.Sum256([]byte(token))
	phoneHash := r.hashPhone(phone)
	_, err := q.Exec(ctx, `
		WITH invalidated AS (
			UPDATE telegram_link_challenges
			SET consumed_at = now()
			WHERE phone_hash = $2 AND consumed_at IS NULL
		)
		INSERT INTO telegram_link_challenges (token_hash, phone_hash, expires_at)
		VALUES ($1, $2, $3)`, hex.EncodeToString(tokenSum[:]), phoneHash, expiresAt)
	if err != nil {
		return fmt.Errorf("repository: create Telegram link challenge: %w", err)
	}
	return nil
}

// BeginChallenge binds a one-time challenge to the Telegram chat that
// opened the bot. It does not link the phone yet: the user must explicitly
// share their own Telegram contact and the number must match.
func (r *TelegramLinkRepository) BeginChallenge(ctx context.Context, q Querier, token string, chatID int64) error {
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	var phoneHash string
	err := q.QueryRow(ctx, `
		UPDATE telegram_link_challenges
		SET chat_id = $2
		WHERE token_hash = $1 AND consumed_at IS NULL
		  AND expires_at > now() AND (chat_id IS NULL OR chat_id = $2)
		RETURNING phone_hash`, hash, chatID).Scan(&phoneHash)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("repository: begin Telegram link challenge: %w", err)
	}
	return nil
}

// ConfirmContact consumes a challenge only when the Telegram user explicitly
// shared their own contact and its E.164 phone matches the number entered in
// the app. This prevents a user from claiming someone else's phone number.
func (r *TelegramLinkRepository) ConfirmContact(ctx context.Context, q Querier, chatID int64, phone, username string) error {
	phoneHash := r.hashPhone(phone)
	var linkedPhone string
	err := q.QueryRow(ctx, `
		WITH challenge AS (
			UPDATE telegram_link_challenges
			SET consumed_at = now()
			WHERE chat_id = $1 AND phone_hash = $2 AND consumed_at IS NULL
			  AND expires_at > now()
			RETURNING phone_hash
		)
		INSERT INTO telegram_links (phone, chat_id, telegram_username, linked_at)
		SELECT $3, $1, $4, now() FROM challenge
		ON CONFLICT (phone) DO UPDATE
		SET chat_id = EXCLUDED.chat_id,
		    telegram_username = EXCLUDED.telegram_username,
		    linked_at = now()
		RETURNING phone`, chatID, phoneHash, phone, username).Scan(&linkedPhone)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("repository: confirm Telegram contact: %w", err)
	}
	return nil
}

// TelegramLinkLookupAdapter binds a TelegramLinkRepository to a fixed
// Querier for OTP chat lookup, challenge creation, challenge binding, and
// contact-confirmed phone linking by the Telegram update poller.
type TelegramLinkLookupAdapter struct {
	Repo *TelegramLinkRepository
	DB   Querier
}

// NewTelegramLinkLookupAdapter builds a TelegramLinkLookupAdapter.
func NewTelegramLinkLookupAdapter(repo *TelegramLinkRepository, db Querier) *TelegramLinkLookupAdapter {
	return &TelegramLinkLookupAdapter{Repo: repo, DB: db}
}

func (a *TelegramLinkLookupAdapter) ChatIDForPhone(ctx context.Context, phone string) (int64, bool, error) {
	return a.Repo.ChatIDForPhone(ctx, a.DB, phone)
}

func (a *TelegramLinkLookupAdapter) CreateLinkChallenge(ctx context.Context, phone, token string, expiresAt time.Time) error {
	return a.Repo.CreateChallenge(ctx, a.DB, phone, token, expiresAt)
}

func (a *TelegramLinkLookupAdapter) BeginLinkChallenge(ctx context.Context, token string, chatID int64) error {
	return a.Repo.BeginChallenge(ctx, a.DB, token, chatID)
}

func (a *TelegramLinkLookupAdapter) ConfirmPhoneContact(ctx context.Context, chatID int64, phone, username string) error {
	return a.Repo.ConfirmContact(ctx, a.DB, chatID, phone, username)
}
