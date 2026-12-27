// Package telegrambot receives verification-bot updates via long polling.
// A deep link only starts a short-lived challenge; a phone is linked only
// after Telegram confirms that the user shared their own contact.
package telegrambot

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net"
	"regexp"
	"strings"
	"time"
)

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

type LinkStore interface {
	BeginLinkChallenge(ctx context.Context, token string, chatID int64) error
	ConfirmPhoneContact(ctx context.Context, chatID int64, phone, username string) error
}

type Poller struct {
	token      string
	store      LinkStore
	httpClient *http.Client
	baseURL    string
	relayURL   string
	relaySecret string
}

func NewPoller(token string, store LinkStore, relay ...string) *Poller {
	p := &Poller{
		token: token, store: store,
		httpClient: newTelegramHTTPClient(70 * time.Second),
		baseURL: "https://api.telegram.org",
	}
	if len(relay) >= 2 { p.relayURL, p.relaySecret = relay[0], relay[1] }
	return p
}

func (p *Poller) callBotAPI(ctx context.Context, method string, params any) ([]byte, error) {
	var req *http.Request
	var err error
	if p.relayURL != "" && p.relaySecret != "" {
		payload, marshalErr := json.Marshal(map[string]any{"kind":"bot_api","method":method,"params":params,"relay_secret":p.relaySecret})
		if marshalErr != nil { return nil, marshalErr }
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, p.relayURL, strings.NewReader(string(payload)))
	} else {
		payload, marshalErr := json.Marshal(params)
		if marshalErr != nil { return nil, marshalErr }
		req, err = http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/bot"+p.token+"/"+method, strings.NewReader(string(payload)))
	}
	if err != nil { return nil, err }
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.httpClient.Do(req)
	if err != nil { return nil, err }
	defer resp.Body.Close()
	return io.ReadAll(resp.Body)
}

type telegramContact struct {
	PhoneNumber string `json:"phone_number"`
	UserID      int64  `json:"user_id"`
}

type telegramUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
		From struct {
			ID       int64  `json:"id"`
			Username string `json:"username"`
		} `json:"from"`
		Contact *telegramContact `json:"contact"`
	} `json:"message"`
}

type getUpdatesResponse struct {
	OK     bool             `json:"ok"`
	Result []telegramUpdate `json:"result"`
}

// ClearWebhook switches the dedicated verification bot to long polling.
	// Telegram rejects getUpdates with 409 Conflict while a webhook is active.
func (p *Poller) ClearWebhook(ctx context.Context) error {
	body, err := p.callBotAPI(ctx, "deleteWebhook", map[string]any{"drop_pending_updates": false})
	if err != nil {
		return fmt.Errorf("deleteWebhook request failed: %w", err)
	}
	var parsed struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return fmt.Errorf("parse deleteWebhook response: %w", err)
	}
	if !parsed.OK {
		return fmt.Errorf("Telegram deleteWebhook failed: %s", parsed.Description)
	}
	return nil
}

func (p *Poller) Run(ctx context.Context) {
	var offset int64
	for {
		select {
		case <-ctx.Done():
			return
		default:
		}
		updates, err := p.getUpdates(ctx, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			log.Printf("telegrambot: getUpdates: %v", err)
			select {
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Second):
			}
			continue
		}
		for _, update := range updates {
			offset = update.UpdateID + 1
			p.handleUpdate(ctx, update)
		}
	}
}

func (p *Poller) getUpdates(ctx context.Context, offset int64) ([]telegramUpdate, error) {
	body, err := p.callBotAPI(ctx, "getUpdates", map[string]any{"offset": offset, "timeout": 30, "allowed_updates": []string{"message"}})
	if err != nil { return nil, err }
	var parsed getUpdatesResponse
	if err := json.Unmarshal(body, &parsed); err != nil {
		return nil, fmt.Errorf("parse Telegram updates: %w", err)
	}
	if !parsed.OK { return nil, fmt.Errorf("Telegram API returned ok=false: %s", string(body)) }
	return parsed.Result, nil
}

var supportedPhone = regexp.MustCompile(`^\+992\d{9}$|^\+7\d{10}$`)

func normalizeContactPhone(raw string) (string, bool) {
	phone := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(raw))
	if !strings.HasPrefix(phone, "+") {
		phone = "+" + phone
	}
	return phone, supportedPhone.MatchString(phone)
}

func (p *Poller) handleUpdate(ctx context.Context, update telegramUpdate) {
	if update.Message == nil {
		return
	}
	message := update.Message

	// Telegram's request_contact button only proves ownership when the
	// contact.user_id equals the sender's Telegram user ID.
	if message.Contact != nil {
		if message.From.ID == 0 || message.Contact.UserID == 0 || message.Contact.UserID != message.From.ID {
			p.reply(ctx, message.Chat.ID, "Барои тасдиқ, тугмаи «Мубодилаи рақами худам»-ро пахш кунед. Рақами дигарон қабул намешавад.")
			return
		}
		phone, valid := normalizeContactPhone(message.Contact.PhoneNumber)
		if !valid {
			p.reply(ctx, message.Chat.ID, "Ин рақам дастгирӣ намешавад. Рақами +992 ё +7-ро аз барномаи YouShop истифода баред.")
			return
		}
		if err := p.store.ConfirmPhoneContact(ctx, message.Chat.ID, phone, message.From.Username); err != nil {
			log.Printf("telegrambot: confirm shared contact: %v", err)
			p.reply(ctx, message.Chat.ID, "Рақами шумо тасдиқ нашуд. Пайванди YouShop метавонад мӯҳлаташ гузашта бошад; аз барнома пайванди нав гиред.")
			return
		}
		p.sendMessage(ctx, message.Chat.ID,
			"✅ Рақами телефони шумо тасдиқ шуд. Ба YouShop баргардед ва тугмаи «Гирифтани рамз»-ро пахш кунед.",
			map[string]any{"remove_keyboard": true})
		return
	}

	text := strings.TrimSpace(message.Text)
	parts := strings.Fields(text)
	if len(parts) == 0 {
		return
	}
	command := strings.SplitN(parts[0], "@", 2)[0]
	if command != "/start" {
		return
	}
	if len(parts) == 1 {
		p.reply(ctx, message.Chat.ID, "Барои тасдиқи рақам, пайванди YouShop-ро кушоед. Агар аллакай кушодаед, тугмаи мубодилаи рақами худро пахш кунед.")
		return
	}
	if len(parts) != 2 || len(parts[1]) < 32 || len(parts[1]) > 64 {
		p.reply(ctx, message.Chat.ID, "Пайванди тасдиқ нодуруст аст. Аз барномаи YouShop пайванди нав гиред.")
		return
	}
	if err := p.store.BeginLinkChallenge(ctx, parts[1], message.Chat.ID); err != nil {
		log.Printf("telegrambot: begin link challenge: %v", err)
		p.reply(ctx, message.Chat.ID, "Пайванди тасдиқ истифода шудааст ё мӯҳлаташ гузаштааст. Аз YouShop пайванди нав гиред.")
		return
	}
	p.sendMessage(ctx, message.Chat.ID,
		"Барои тасдиқи рақами телефон, тугмаи поёнро пахш карда рақами шахсии худро мубодила кунед. Рақами шумо бояд бо рақами воридкардаатон дар YouShop мувофиқат кунад.",
		map[string]any{
			"keyboard": [][]map[string]any{{
				{"text": "📱 Мубодилаи рақами худам", "request_contact": true},
			}},
			"resize_keyboard": true,
			"one_time_keyboard": true,
		})
}

func (p *Poller) reply(ctx context.Context, chatID int64, text string) {
	p.sendMessage(ctx, chatID, text, nil)
}

func (p *Poller) sendMessage(ctx context.Context, chatID int64, text string, replyMarkup any) {
	payload := map[string]any{"chat_id": chatID, "text": text}
	if replyMarkup != nil {
		payload["reply_markup"] = replyMarkup
	}
	_, err := p.callBotAPI(ctx, "sendMessage", payload)
	if err != nil { log.Printf("telegrambot: reply to %d failed: %v", chatID, err) }
}
