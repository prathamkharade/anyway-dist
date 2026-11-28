package notify

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type SMS struct {
	To   string // E.164, e.g. +919876543210
	Body string // full text (log, Twilio, Vonage)
	// Vars are the template variables for template-based providers (MSG91 / Indian DLT),
	// e.g. {"otp": "123456"}. In India the text itself is fixed by the approved DLT template.
	Vars map[string]string `json:",omitempty"`
}

type SMSSender interface {
	Send(ctx context.Context, m SMS) error
}

// Cost tip: SMS is the most expensive channel (and SIM-swap prone). Prefer
// email codes/magic links and passkeys; use SMS only where the product needs a
// verified phone number.

// LogSMS prints messages instead of sending (development / tests).
// Reveal prints the text (development only); in production the code is a secret and the
// number is personal data, so only the fact that a message was due is logged.
type LogSMS struct {
	Log    *slog.Logger
	Reveal bool
}

func (l LogSMS) Send(_ context.Context, m SMS) error {
	if l.Reveal {
		l.Log.Info("sms (log driver, not sent)", "to", m.To, "body", m.Body)
		return nil
	}
	l.Log.Info("sms (log driver, not sent)", "chars", len(m.Body))
	return nil
}

var httpClient = &http.Client{Timeout: 20 * time.Second}

// Twilio Messages API.
type Twilio struct{ SID, Token, From string }

func (t Twilio) Send(ctx context.Context, m SMS) error {
	form := url.Values{"To": {m.To}, "From": {t.From}, "Body": {m.Body}}
	u := "https://api.twilio.com/2010-04-01/Accounts/" + url.PathEscape(t.SID) + "/Messages.json"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	req.SetBasicAuth(t.SID, t.Token)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	return doJSON(req, http.StatusCreated, http.StatusOK)
}

// Vonage (Nexmo) SMS API.
type Vonage struct{ Key, Secret, From string }

func (v Vonage) Send(ctx context.Context, m SMS) error {
	body, _ := json.Marshal(map[string]string{
		"api_key": v.Key, "api_secret": v.Secret, "from": v.From,
		"to": strings.TrimPrefix(m.To, "+"), "text": m.Body,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://rest.nexmo.com/sms/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		Messages []struct {
			Status    string `json:"status"`
			ErrorText string `json:"error-text"`
		} `json:"messages"`
	}
	if err := json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out); err != nil {
		return err
	}
	if len(out.Messages) == 0 || out.Messages[0].Status != "0" {
		if len(out.Messages) > 0 {
			return fmt.Errorf("notify: vonage: %s", out.Messages[0].ErrorText)
		}
		return fmt.Errorf("notify: vonage: empty response")
	}
	return nil
}

// MSG91 Flow API (India). The flow template in the MSG91 panel holds the DLT-approved text,
// DLT template id and sender id; we only send the variables (e.g. ##otp##).
// Docs: https://docs.msg91.com/ → "Send SMS" (Flow API v5).
type MSG91 struct {
	AuthKey, TemplateID string
	Endpoint            string // tests only; default https://control.msg91.com/api/v5/flow
}

func (g MSG91) Send(ctx context.Context, m SMS) error {
	recipient := map[string]string{"mobiles": strings.TrimPrefix(m.To, "+")} // 91XXXXXXXXXX
	for k, v := range m.Vars {
		if k != "mobiles" {
			recipient[k] = v
		}
	}
	body, _ := json.Marshal(map[string]any{"template_id": g.TemplateID, "short_url": "0", "recipients": []map[string]string{recipient}})
	u := g.Endpoint
	if u == "" {
		u = "https://control.msg91.com/api/v5/flow"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("authkey", g.AuthKey)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	var out struct {
		Type    string `json:"type"`
		Message string `json:"message"`
	}
	_ = json.NewDecoder(io.LimitReader(res.Body, 1<<16)).Decode(&out)
	if res.StatusCode != http.StatusOK || out.Type != "success" {
		return fmt.Errorf("notify: msg91 returned %d: %s", res.StatusCode, out.Message)
	}
	return nil
}

func doJSON(req *http.Request, ok ...int) error {
	res, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	for _, c := range ok {
		if res.StatusCode == c {
			return nil
		}
	}
	b, _ := io.ReadAll(io.LimitReader(res.Body, 512))
	return fmt.Errorf("notify: %s returned %d: %s", req.URL.Host, res.StatusCode, b)
}

// SMSConfig holds every provider's credentials; only the selected provider's are used.
type SMSConfig struct {
	Provider, From                string
	TwilioSID, TwilioToken        string
	VonageKey, VonageSecret       string
	MSG91AuthKey, MSG91TemplateID string
	RevealLog                     bool // log driver prints the message (development only)
}

// NewSMS picks a provider from config values.
func NewSMS(c SMSConfig, log *slog.Logger) SMSSender {
	switch c.Provider {
	case "msg91":
		return MSG91{AuthKey: c.MSG91AuthKey, TemplateID: c.MSG91TemplateID}
	case "twilio":
		return Twilio{SID: c.TwilioSID, Token: c.TwilioToken, From: c.From}
	case "vonage":
		return Vonage{Key: c.VonageKey, Secret: c.VonageSecret, From: c.From}
	default:
		return LogSMS{Log: log, Reveal: c.RevealLog}
	}
}
