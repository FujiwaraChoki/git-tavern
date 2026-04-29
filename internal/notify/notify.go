package notify

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/gittavern/gittavern/internal/store"
)

type Emailer struct {
	apiKey  string
	from    string
	baseURL string
	store   *store.Store
	client  *http.Client
}

type Email struct {
	To      string
	Subject string
	Text    string
	HTML    string
}

type Event struct {
	Type       string         `json:"type"`
	Repository string         `json:"repository"`
	Actor      string         `json:"actor"`
	Payload    map[string]any `json:"payload"`
	CreatedAt  time.Time      `json:"created_at"`
}

func NewEmailer(repoStore *store.Store) *Emailer {
	return &Emailer{
		apiKey:  os.Getenv("RESEND_API_KEY"),
		from:    envOr("GITTAVERN_EMAIL_FROM", "GitTavern <noreply@gittavern.dev>"),
		baseURL: envOr("GITTAVERN_BASE_URL", "http://127.0.0.1:8080"),
		store:   repoStore,
		client:  &http.Client{Timeout: 10 * time.Second},
	}
}

func (e *Emailer) Send(ctx context.Context, email Email) error {
	email.To = strings.TrimSpace(email.To)
	email.Subject = strings.TrimSpace(email.Subject)
	if email.To == "" || email.Subject == "" {
		return errors.New("email recipient and subject are required")
	}
	if e.apiKey == "" {
		_, err := e.store.RecordEmail(email.To, email.Subject, email.Text)
		return err
	}

	body := map[string]any{
		"from":    e.from,
		"to":      []string{email.To},
		"subject": email.Subject,
		"text":    email.Text,
	}
	if email.HTML != "" {
		body["html"] = email.HTML
	}
	data, err := json.Marshal(body)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(data))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+e.apiKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Idempotency-Key", fmt.Sprintf("gittavern-%x", sha256.Sum256(data)))

	resp, err := e.client.Do(req)
	if err != nil {
		_ = e.store.RecordEmailProviderResult(email.To, email.Subject, email.Text, "resend", "", "failed", err.Error())
		return err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		err := fmt.Errorf("resend returned %s: %s", resp.Status, strings.TrimSpace(string(respBody)))
		_ = e.store.RecordEmailProviderResult(email.To, email.Subject, email.Text, "resend", "", "failed", err.Error())
		return err
	}
	var out struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(respBody, &out)
	_ = e.store.RecordEmailProviderResult(email.To, email.Subject, email.Text, "resend", out.ID, "sent", "")
	return nil
}

func (e *Emailer) URL(path string) string {
	return strings.TrimRight(e.baseURL, "/") + path
}

func DeliverWebhooks(ctx context.Context, repoStore *store.Store, hooks []store.Webhook, event Event) {
	for _, hook := range hooks {
		if !eventEnabled(hook.Events, event.Type) {
			continue
		}
		hook := hook
		go func() {
			statusCode, responseBody, data, err := postWebhook(ctx, hook, event)
			errorMessage := ""
			if err != nil {
				errorMessage = err.Error()
			}
			_ = repoStore.RecordWebhookDelivery(hook.ID, event.Type, statusCode, err == nil, errorMessage, data, responseBody)
		}()
	}
}

func postWebhook(ctx context.Context, hook store.Webhook, event Event) (int, string, []byte, error) {
	data, err := json.Marshal(event)
	if err != nil {
		return 0, "", nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, hook.URL, bytes.NewReader(data))
	if err != nil {
		return 0, "", data, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "GitTavern-Webhooks/0.1")
	req.Header.Set("X-GitTavern-Event", event.Type)
	if hook.Secret != "" {
		mac := hmac.New(sha256.New, []byte(hook.Secret))
		_, _ = mac.Write(data)
		req.Header.Set("X-GitTavern-Signature-256", "sha256="+hex.EncodeToString(mac.Sum(nil)))
	}
	client := &http.Client{Timeout: 8 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return 0, "", data, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 8192))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp.StatusCode, strings.TrimSpace(string(respBody)), data, fmt.Errorf("webhook returned %s", resp.Status)
	}
	return resp.StatusCode, strings.TrimSpace(string(respBody)), data, nil
}

func eventEnabled(events []string, eventType string) bool {
	for _, event := range events {
		if event == "*" || event == eventType {
			return true
		}
	}
	return false
}

func envOr(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}
