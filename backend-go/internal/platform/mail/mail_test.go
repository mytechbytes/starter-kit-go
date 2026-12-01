package mail

import (
	"io"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
)

func TestComposeKeepsTextOutOfHeaders(t *testing.T) {
	from := &mail.Address{Name: "App", Address: "no-reply@example.com"}
	to := &mail.Address{Address: "sam@example.com"}
	raw, err := compose(from, to, Message{Subject: "Hello\r\nBcc: other@example.com", Text: "A link: https://x.test/#token=abc=def — ok"})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if parsed.Header.Get("Bcc") != "" {
		t.Error("a header was injected")
	}
	body, err := io.ReadAll(quotedprintable.NewReader(parsed.Body))
	if err != nil || string(body) != "A link: https://x.test/#token=abc=def — ok" {
		t.Errorf("body = %q, %v", body, err)
	}
}
