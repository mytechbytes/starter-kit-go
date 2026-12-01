// Package sms sends text messages. Add a gateway by implementing Sender and choosing it in New.
package sms

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"starterkit/internal/platform/config"
	"starterkit/internal/platform/mail"
)

// Sender delivers a text message to a number in international form, such as +919000000000.
type Sender interface {
	Send(ctx context.Context, to, text string) error
}

// New returns the configured sender, or nil if text messages are switched off.
func New(c config.SMS, email mail.Sender) (Sender, error) {
	client := &http.Client{Timeout: 15 * time.Second}
	switch c.Provider {
	case "":
		return nil, nil
	case "mailpit":
		return Mailbox{Mail: email}, nil
	case "twilio":
		return Twilio{Client: client, BaseURL: "https://api.twilio.com", AccountSID: c.TwilioAccountSID, AuthToken: c.TwilioAuthToken, From: c.TwilioFrom}, nil
	case "webhook":
		return Webhook{Client: client, URL: c.WebhookURL, Token: c.WebhookToken}, nil
	}
	return nil, fmt.Errorf("unknown SMS provider %q", c.Provider)
}

// Mailbox is for development only: it turns a text message into an email to <number>@sms.test, to be read in Mailpit.
type Mailbox struct{ Mail mail.Sender }

// Send implements Sender.
func (m Mailbox) Send(ctx context.Context, to, text string) error {
	return m.Mail.Send(ctx, mail.Message{To: strings.TrimPrefix(to, "+") + "@sms.test", Subject: "Text message to " + to, Text: text})
}

// Twilio sends through Twilio's Messages API.
type Twilio struct {
	Client                      *http.Client
	BaseURL                     string
	AccountSID, AuthToken, From string
}

// Send implements Sender.
func (t Twilio) Send(ctx context.Context, to, text string) error {
	form := url.Values{"To": {to}, "From": {t.From}, "Body": {text}}
	// A messaging service id may stand in place of a number.
	if strings.HasPrefix(t.From, "MG") {
		form.Del("From")
		form.Set("MessagingServiceSid", t.From)
	}
	address := t.BaseURL + "/2010-04-01/Accounts/" + url.PathEscape(t.AccountSID) + "/Messages.json"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, address, strings.NewReader(form.Encode()))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	request.SetBasicAuth(t.AccountSID, t.AuthToken)
	return do(t.Client, request)
}

// Webhook posts {"to", "message"} to an address of yours, which passes it to any gateway.
type Webhook struct {
	Client     *http.Client
	URL, Token string
}

// Send implements Sender.
func (w Webhook) Send(ctx context.Context, to, text string) error {
	body, err := json.Marshal(map[string]string{"to": to, "message": text})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, w.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	if w.Token != "" {
		request.Header.Set("Authorization", "Bearer "+w.Token)
	}
	return do(w.Client, request)
}

func do(client *http.Client, request *http.Request) error {
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("reach SMS gateway: %w", err)
	}
	defer func() { _ = response.Body.Close() }()
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		// The answer's text is left out: gateways repeat the message, which holds a code.
		return fmt.Errorf("SMS gateway answered %d", response.StatusCode)
	}
	return nil
}
