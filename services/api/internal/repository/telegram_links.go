package repository

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"time"
)

// TelegramLinkRepository provides access to telegram_links: the mapping a
// user builds by opening the verification bot and pressing Start, which
// otp.TelegramBotSender (internal/pkg/otp/telegrambot.go) then reads to
// know which Telegram chat to deliver a phone's OTP code to.
type TelegramLinkRepository struct{}

// NewTelegramLinkRepository builds a TelegramLinkRepository.
func NewTelegramLinkRepository() *TelegramLinkRepository { return &TelegramLinkRepository{} }

// ChatIDForPhone returns the linked Telegram chat ID for phone, or
// found=false if the user hasn't opened the bot yet.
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

// Upsert records (or updates) which chat a phone number is linked to, e.g.
// on every `/start` the verification bot receives.
func (r *TelegramLinkRepository) Upsert(ctx context.Context, q Querier, phone string, chatID int64, username string) error {
	_, err := q.Exec(ctx, `
		INSERT INTO telegram_links (phone, chat_id, telegram_username, linked_at)
		VALUES ($1, $2, $3, now())
		ON CONFLICT (phone) DO UPDATE SET chat_id = $2, telegram_username = $3, linked_at = now()`,
		phone, chatID, username)
	if err != nil {
		return fmt.Errorf("repository: upsert telegram link: %w", err)
	}
	return nil
}

// CreateChallenge stores a short-lived, one-time challenge. Only its hash
// is persisted; the opaque token itself travels in the Telegram deep link.
func (r *TelegramLinkRepository) CreateChallenge(ctx context.Context, q Querier, phone, token string, expiresAt time.Time) error {
	sum := sha256.Sum256([]byte(token))
	_, err := q.Exec(ctx, `
		INSERT INTO telegram_link_challenges (token_hash, phone, expires_at)
		VALUES ($1, $2, $3)`, hex.EncodeToString(sum[:]), phone, expiresAt)
	if err != nil {
		return fmt.Errorf("repository: create Telegram link challenge: %w", err)
	}
	return nil
}

// ConsumeChallenge atomically consumes a valid challenge and links its
// phone to the Telegram chat that opened it. Expired, replayed, or forged
// tokens cannot create or overwrite a phone link.
func (r *TelegramLinkRepository) ConsumeChallenge(ctx context.Context, q Querier, token string, chatID int64, username string) error {
	sum := sha256.Sum256([]byte(token))
	hash := hex.EncodeToString(sum[:])
	var phone string
	err := q.QueryRow(ctx, `
		WITH challenge AS (
			UPDATE telegram_link_challenges
			SET consumed_at = now()
			WHERE token_hash = $1 AND consumed_at IS NULL AND expires_at > now()
			RETURNING phone
		)
		INSERT INTO telegram_links (phone, chat_id, telegram_username, linked_at)
		SELECT phone, $2, $3, now() FROM challenge
		ON CONFLICT (phone) DO UPDATE
		SET chat_id = EXCLUDED.chat_id,
		    telegram_username = EXCLUDED.telegram_username,
		    linked_at = now()
		RETURNING phone`, hash, chatID, username).Scan(&phone)
	if isNoRows(err) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("repository: consume Telegram link challenge: %w", err)
	}
	return nil
}

// TelegramLinkLookupAdapter binds a TelegramLinkRepository to a fixed
// Querier for OTP chat lookup, challenge creation, and one-time challenge
// consumption by the Telegram update poller.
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

func (a *TelegramLinkLookupAdapter) ConsumeLinkChallenge(ctx context.Context, token string, chatID int64, username string) error {
	return a.Repo.ConsumeChallenge(ctx, a.DB, token, chatID, username)
}
