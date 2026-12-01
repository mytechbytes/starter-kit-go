package sms

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// gateway stands in for a provider, noting what it is sent.
func gateway(t *testing.T, status int) (*httptest.Server, *[]string) {
	var seen []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = append(seen, r.Method+" "+r.URL.Path+" "+r.Header.Get("Authorization")+" "+string(body))
		w.WriteHeader(status)
		_, _ = w.Write(body) // as some do, in their refusals too
	}))
	t.Cleanup(server.Close)
	return server, &seen
}

func TestTwilio(t *testing.T) {
	server, seen := gateway(t, http.StatusCreated)
	sender := Twilio{Client: server.Client(), BaseURL: server.URL, AccountSID: "AC1", AuthToken: "secret", From: "+15550000000"}
	if err := sender.Send(context.Background(), "+919000000000", "Code 123456"); err != nil {
		t.Fatal(err)
	}
	want := "POST /2010-04-01/Accounts/AC1/Messages.json Basic QUMxOnNlY3JldA== Body=Code+123456&From=%2B15550000000&To=%2B919000000000"
	if (*seen)[0] != want {
		t.Errorf("sent %q\nwant %q", (*seen)[0], want)
	}
	sender.From = "MG123"
	_ = sender.Send(context.Background(), "+919000000000", "x")
	if !strings.Contains((*seen)[1], "MessagingServiceSid=MG123") || strings.Contains((*seen)[1], "From=") {
		t.Errorf("sent %q", (*seen)[1])
	}
}

func TestWebhook(t *testing.T) {
	server, seen := gateway(t, http.StatusOK)
	sender := Webhook{Client: server.Client(), URL: server.URL + "/send", Token: "t1"}
	if err := sender.Send(context.Background(), "+919000000000", "Code 123456"); err != nil {
		t.Fatal(err)
	}
	if want := `POST /send Bearer t1 {"message":"Code 123456","to":"+919000000000"}`; (*seen)[0] != want {
		t.Errorf("sent %q", (*seen)[0])
	}
}

func TestRefusalDoesNotRepeatTheMessage(t *testing.T) {
	server, _ := gateway(t, http.StatusBadRequest)
	err := Webhook{Client: server.Client(), URL: server.URL}.Send(context.Background(), "+919000000000", "Code 123456")
	if err == nil || strings.Contains(err.Error(), "123456") {
		t.Errorf("err = %v", err)
	}
}
