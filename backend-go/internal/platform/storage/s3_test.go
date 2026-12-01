package storage

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// The worked examples of the signature's description for S3, with the keys it publishes for them.
func TestSignsAsTheStandardShows(t *testing.T) {
	s, err := NewS3(S3Options{
		Endpoint: "https://s3.amazonaws.com", Region: "us-east-1", Bucket: "examplebucket",
		AccessKey: "AKIAIOSFODNN7EXAMPLE", SecretKey: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY",
	})
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC)
	for name, example := range map[string]struct {
		method, key, body string
		headers           map[string]string
		signature         string
	}{
		"reading part of an object": {
			method: "GET", key: "test.txt", headers: map[string]string{"Range": "bytes=0-9"},
			signature: "f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41",
		},
		"writing an object with a name to be escaped": {
			method: "PUT", key: "test$file.text", body: "Welcome to Amazon S3.",
			headers:   map[string]string{"Date": "Fri, 24 May 2013 00:00:00 GMT", "X-Amz-Storage-Class": "REDUCED_REDUNDANCY"},
			signature: "98ad721746da40c64f1a55b78f14c238d841ea1380cd77a1b5971af0ece108bd",
		},
	} {
		r, err := http.NewRequest(example.method, s.address(example.key).String(), nil)
		if err != nil {
			t.Fatal(err)
		}
		for k, v := range example.headers {
			r.Header.Set(k, v)
		}
		s.sign(r, []byte(example.body), at)
		if got := r.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature="+example.signature) {
			t.Errorf("%s: %s", name, got)
		}
	}
}

func TestAddresses(t *testing.T) {
	options := S3Options{Endpoint: "https://storage.example.com", Region: "auto", Bucket: "files", AccessKey: "a", SecretKey: "b"}
	virtual, err := NewS3(options)
	if err != nil {
		t.Fatal(err)
	}
	if got := virtual.address("avatar/a.jpg").String(); got != "https://files.storage.example.com/avatar/a.jpg" {
		t.Error(got)
	}
	options.PathStyle, options.Prefix = true, "live/"
	path, err := NewS3(options)
	if err != nil {
		t.Fatal(err)
	}
	if got := path.address("avatar/a.jpg").String(); got != "https://storage.example.com/files/live/avatar/a.jpg" {
		t.Error(got)
	}
	if got := path.address("").String(); got != "https://storage.example.com/files" {
		t.Error(got)
	}
	for _, bad := range []S3Options{
		{Region: "r", Bucket: "b", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "storage.example.com", Region: "r", Bucket: "b", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "https://example.com/path", Region: "r", Bucket: "b", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "https://example.com", Bucket: "b", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "https://example.com", Region: "r", AccessKey: "a", SecretKey: "s"},
		{Endpoint: "https://example.com", Region: "r", Bucket: "b", SecretKey: "s"},
	} {
		if _, err := NewS3(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
}

func TestTriesAgainOnlyWhereItMayHelp(t *testing.T) {
	var calls int
	var answers []int
	service := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		status := answers[min(calls, len(answers)-1)]
		calls++
		if r.Method == http.MethodPut && string(body) != "data" {
			status = 400
		}
		w.WriteHeader(status)
		switch status {
		case 404:
			_, _ = w.Write([]byte(`<Error><Code>NoSuchKey</Code></Error>`))
		case 403:
			_, _ = w.Write([]byte(`<Error><Code>SignatureDoesNotMatch</Code><StringToSign>very secret</StringToSign></Error>`))
		}
	}))
	defer service.Close()
	s, err := NewS3(S3Options{Endpoint: service.URL, Region: "r", Bucket: "b", AccessKey: "a", SecretKey: "the-secret", PathStyle: true})
	if err != nil {
		t.Fatal(err)
	}
	s.pause = func(context.Context, time.Duration) error { return nil }
	ctx := context.Background()
	ask := func(statuses []int, work func() error) (int, error) {
		calls, answers = 0, statuses
		err := work()
		return calls, err
	}
	put := func() error { return s.Put(ctx, "avatar/a.jpg", []byte("data")) }

	if n, err := ask([]int{503, 429, 200}, put); n != 3 || err != nil {
		t.Errorf("a fault that passes: %d %v", n, err)
	}
	if n, err := ask([]int{500}, put); n != 3 || err == nil {
		t.Errorf("a fault that stays: %d %v", n, err)
	}
	n, err := ask([]int{403}, put)
	if n != 1 || err == nil || !strings.Contains(err.Error(), "SignatureDoesNotMatch") {
		t.Errorf("a refusal: %d %v", n, err)
	}
	if err != nil && (strings.Contains(err.Error(), "secret")) {
		t.Errorf("the refusal repeats what it should not: %v", err)
	}
	if n, err := ask([]int{307}, put); n != 1 || err == nil {
		t.Errorf("sent elsewhere: %d %v", n, err)
	}
	if _, err := ask([]int{404}, func() error { _, err := s.Open(ctx, "avatar/a.jpg"); return err }); !errors.Is(err, ErrNotFound) {
		t.Errorf("nothing there: %v", err)
	}
	if _, err := ask([]int{404}, func() error { return s.Delete(ctx, "avatar/a.jpg") }); err != nil {
		t.Errorf("deleting nothing: %v", err)
	}
	if _, err := ask([]int{403}, func() error { _, err := s.Open(ctx, "avatar/a.jpg"); return err }); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("not allowed is not absent: %v", err)
	}
	service.Close()
	if err := s.Check(ctx); err == nil {
		t.Error("a service that is gone is ready")
	}
}
