package config

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base64"
	"encoding/pem"
	"strings"
	"testing"

	"starterkit/internal/platform/push"
)

func env(values map[string]string) func(string) string {
	return func(name string) string { return values[name] }
}

func valid() map[string]string {
	return map[string]string{
		"DATABASE_URL":   "postgres://localhost/app",
		"REDIS_URL":      "redis://localhost:6379/0",
		"APP_ORIGIN":     "https://app.example.com/",
		"AUTH_SECRET":    strings.Repeat("s", 32),
		"ENCRYPTION_KEY": strings.Repeat("ab", 32),
		"SMTP_HOST":      "mail.example.com",
		"MAIL_FROM":      "Starter Kit <no-reply@example.com>",
	}
}

func TestLoadDefaultsToProduction(t *testing.T) {
	c, err := Load(env(valid()))
	if err != nil {
		t.Fatal(err)
	}
	if !c.IsProduction() {
		t.Errorf("env = %q, want production", c.Env)
	}
	if c.AppOrigin != "https://app.example.com" {
		t.Errorf("origin = %q, want the trailing slash removed", c.AppOrigin)
	}
}

func TestLoadReportsEveryMissingValue(t *testing.T) {
	_, err := Load(env(nil))
	if err == nil {
		t.Fatal("want an error")
	}
	for _, name := range []string{"DATABASE_URL", "REDIS_URL", "APP_ORIGIN", "AUTH_SECRET", "ENCRYPTION_KEY", "SMTP_HOST", "MAIL_FROM"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not name %s", err, name)
		}
	}
}

func TestLoadRejects(t *testing.T) {
	cases := map[string]struct{ name, value string }{
		"plain http in production": {"APP_ORIGIN", "http://app.example.com"},
		"origin with a path":       {"APP_ORIGIN", "https://app.example.com/app"},
		"unknown environment":      {"APP_ENV", "staging"},
		"bad proxy range":          {"TRUSTED_PROXIES", "10.0.0.1"},
		"bad log level":            {"LOG_LEVEL", "loud"},
		"bad timeout":              {"SHUTDOWN_TIMEOUT", "-1s"},
		"short secret":             {"AUTH_SECRET", "short"},
		"short encryption key":     {"ENCRYPTION_KEY", "abcd"},
		"mail without encryption":  {"SMTP_TLS", "none"},
		"development SMS":          {"SMS_PROVIDER", "mailpit"},
		"unknown SMS provider":     {"SMS_PROVIDER", "pigeon"},
		"bad country":              {"SMS_ALLOWED_COUNTRIES", "India"},
		"bad sender":               {"MAIL_FROM", "nobody"},
	}
	for label, c := range cases {
		t.Run(label, func(t *testing.T) {
			values := valid()
			values[c.name] = c.value
			if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), c.name) {
				t.Errorf("error = %v, want one naming %s", err, c.name)
			}
		})
	}
}

func TestLoadAllowsHTTPInDevelopment(t *testing.T) {
	values := valid()
	values["APP_ENV"] = "development"
	values["APP_ORIGIN"] = "http://localhost:5180"
	values["TRUSTED_PROXIES"] = "10.0.0.0/8, 127.0.0.1/32"
	c, err := Load(env(values))
	if err != nil {
		t.Fatal(err)
	}
	if len(c.TrustedProxies) != 2 {
		t.Errorf("trusted proxies = %v", c.TrustedProxies)
	}
}

func TestProvidersNeedAllTheirVariables(t *testing.T) {
	values := valid()
	values["GOOGLE_CLIENT_ID"] = "id"
	if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), "GOOGLE_CLIENT_SECRET") {
		t.Errorf("error = %v, want one naming the missing secret", err)
	}
	values["GOOGLE_CLIENT_SECRET"] = "secret"
	c, err := Load(env(values))
	if err != nil {
		t.Fatal(err)
	}
	if c.Providers.Google == nil || c.Providers.Microsoft != nil || c.Providers.Apple != nil {
		t.Errorf("providers = %+v, want Google only", c.Providers)
	}
}

func TestAppleKey(t *testing.T) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	file := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	for name, form := range map[string]string{
		"as it is":          file,
		"with escaped ends": strings.ReplaceAll(file, "\n", `\n`),
		"in base64":         base64.StdEncoding.EncodeToString([]byte(file)),
	} {
		got, err := parseAppleKey(form)
		if err != nil || !got.Equal(key) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := parseAppleKey("not a key"); err == nil {
		t.Error("nonsense was accepted")
	}
}

func TestWatchingSettings(t *testing.T) {
	with := func(extra map[string]string) (Config, error) {
		values := map[string]string{
			"APP_ENV": "production", "APP_ORIGIN": "https://app.example.com", "DATABASE_URL": "postgres://u@h/d", "REDIS_URL": "redis://h:1/0",
			"AUTH_SECRET": strings.Repeat("s", 32), "ENCRYPTION_KEY": strings.Repeat("ab", 32), "SMTP_HOST": "mail.example.com",
			"MAIL_FROM": "no-reply@example.com",
		}
		for k, v := range extra {
			values[k] = v
		}
		return Load(env(values))
	}
	plain, err := with(nil)
	if err != nil || plain.MetricsAddr != "" || plain.ErrorDSN != nil || plain.TraceEndpoint != "" || plain.TraceRatio != 0.1 {
		t.Fatalf("nothing is watched from outside unless asked: %+v %v", plain, err)
	}
	set, err := with(map[string]string{
		"APP_VERSION": "1.2.3", "METRICS_ADDR": ":9090", "ERROR_REPORTING_DSN": "https://key@errors.example.com/4",
		"OTEL_EXPORTER_OTLP_ENDPOINT": "http://collector:4318", "TRACE_SAMPLE_RATIO": "1",
	})
	if err != nil || set.Release != "1.2.3" || set.ErrorDSN == nil || set.TraceRatio != 1 {
		t.Fatalf("%+v %v", set, err)
	}
	for name, value := range map[string]string{
		"METRICS_ADDR": "9090", "ERROR_REPORTING_DSN": "http://key@errors.example.com/4", "OTEL_EXPORTER_OTLP_ENDPOINT": "collector:4318",
		"TRACE_SAMPLE_RATIO": "2",
	} {
		if _, err := with(map[string]string{name: value}); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%s: %v", name, value, err)
		} else if strings.Contains(err.Error(), "key@") {
			t.Errorf("the refusal repeats the key: %v", err)
		}
	}
	if _, err := with(map[string]string{"METRICS_ADDR": ":8080"}); err == nil {
		t.Error("metrics on the address requests come to")
	}
}

func TestPushSettings(t *testing.T) {
	with := func(environment string, extra map[string]string) (Config, error) {
		values := valid()
		values["APP_ENV"] = environment
		if environment == "production" {
			values["APP_ORIGIN"], values["SMTP_TLS"] = "https://app.example.com", "starttls"
		}
		for k, v := range extra {
			values[k] = v
		}
		return Load(env(values))
	}
	if plain, err := with("production", nil); err != nil || plain.Push != nil {
		t.Fatalf("nothing is pushed unless asked: %+v %v", plain.Push, err)
	}
	key, err := push.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	good := map[string]string{"WEB_PUSH_PRIVATE_KEY": key, "WEB_PUSH_SUBJECT": "mailto:ops@example.com"}
	set, err := with("production", good)
	if err != nil || set.Push == nil || set.Push.Keys.Public == "" || set.Push.AllowPrivate {
		t.Fatalf("%+v %v", set.Push, err)
	}
	for name, extra := range map[string]map[string]string{
		"WEB_PUSH_PRIVATE_KEY":   {"WEB_PUSH_PRIVATE_KEY": "not-a-key", "WEB_PUSH_SUBJECT": "mailto:ops@example.com"},
		"WEB_PUSH_SUBJECT":       {"WEB_PUSH_PRIVATE_KEY": key},
		"WEB_PUSH_ALLOW_PRIVATE": {"WEB_PUSH_PRIVATE_KEY": key, "WEB_PUSH_SUBJECT": "mailto:ops@example.com", "WEB_PUSH_ALLOW_PRIVATE": "true"},
	} {
		if _, err := with("production", extra); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: %v", name, err)
		} else if strings.Contains(err.Error(), key) || strings.Contains(err.Error(), "not-a-key") {
			t.Errorf("the refusal repeats the key: %v", err)
		}
	}
	good["WEB_PUSH_SUBJECT"] = "ops@example.com"
	if _, err := with("production", good); err == nil {
		t.Error("an address without mailto: was taken")
	}
	good["WEB_PUSH_SUBJECT"], good["WEB_PUSH_ALLOW_PRIVATE"] = "mailto:ops@example.com", "true"
	if local, err := with("development", good); err != nil || !local.Push.AllowPrivate {
		t.Errorf("%v", err)
	}
}

func TestStorageSettings(t *testing.T) {
	with := func(extra map[string]string) (Config, error) {
		values := valid()
		for k, v := range extra {
			values[k] = v
		}
		return Load(env(values))
	}
	plain, err := with(nil)
	if err != nil || plain.S3Files || plain.S3 != nil || plain.StoragePath == "" {
		t.Fatalf("files are on a disk unless said otherwise: %+v %v", plain.S3, err)
	}
	bucket := map[string]string{
		"S3_REGION": "eu-west-1", "S3_BUCKET": "files", "S3_ACCESS_KEY_ID": "id", "S3_SECRET_ACCESS_KEY": "a secret ",
	}
	// A bucket can stand ready, for copying, before it is used.
	ready, err := with(bucket)
	if err != nil || ready.S3Files || ready.S3 == nil || ready.S3.Endpoint != "https://s3.eu-west-1.amazonaws.com" || ready.S3.PathStyle {
		t.Fatalf("%+v %v", ready.S3, err)
	}
	bucket["STORAGE_DRIVER"], bucket["S3_ENDPOINT"], bucket["S3_PATH_STYLE"], bucket["S3_PREFIX"] = "s3", "https://store.example.com/", "true", "live/v1/"
	used, err := with(bucket)
	if err != nil || !used.S3Files || used.S3.Endpoint != "https://store.example.com" || !used.S3.PathStyle || used.S3.SecretKey != "a secret " || used.S3.Prefix != "live/v1/" {
		t.Fatalf("%+v %v", used.S3, err)
	}
	for name, value := range map[string]string{
		"STORAGE_DRIVER": "cloud", "S3_ENDPOINT": "store.example.com", "S3_PATH_STYLE": "yes", "S3_PREFIX": "/live", "S3_BUCKET": " ",
		"S3_REGION": " ", "S3_ACCESS_KEY_ID": " ", "S3_SECRET_ACCESS_KEY": "",
	} {
		changed := map[string]string{}
		for k, v := range bucket {
			changed[k] = v
		}
		changed[name] = value
		if _, err := with(changed); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s=%q: %v", name, value, err)
		} else if strings.Contains(err.Error(), "a secret") {
			t.Errorf("the refusal repeats the secret: %v", err)
		}
	}
	// Without a bucket the choice of s3 names all that is missing.
	if _, err := with(map[string]string{"STORAGE_DRIVER": "s3"}); err == nil || !strings.Contains(err.Error(), "S3_BUCKET") {
		t.Errorf("%v", err)
	}
	production := map[string]string{"APP_ENV": "production", "APP_ORIGIN": "https://app.example.com", "SMTP_TLS": "starttls", "S3_ENDPOINT": "http://store:7070"}
	for k, v := range bucket {
		if _, set := production[k]; !set {
			production[k] = v
		}
	}
	if _, err := with(production); err == nil || !strings.Contains(err.Error(), "S3_ENDPOINT") {
		t.Errorf("plain http in production: %v", err)
	}
}

func TestOtherEncryptionKeys(t *testing.T) {
	values := valid()
	values["ENCRYPTION_OTHER_KEYS"] = " " + strings.Repeat("cd", 32) + ", " + strings.Repeat("ef", 32) + ","
	c, err := Load(env(values))
	if err != nil || len(c.OtherKeys) != 2 || c.OtherKeys[0][0] != 0xcd || c.OtherKeys[1][0] != 0xef {
		t.Fatalf("%v %v", c.OtherKeys, err)
	}
	almost := strings.Repeat("cd", 31)
	values["ENCRYPTION_OTHER_KEYS"] = almost
	if _, err := Load(env(values)); err == nil || !strings.Contains(err.Error(), "ENCRYPTION_OTHER_KEYS") || strings.Contains(err.Error(), almost) {
		t.Errorf("%v", err)
	}
}

func TestRazorpaySettings(t *testing.T) {
	with := func(environment string, extra map[string]string) (Config, error) {
		values := valid()
		values["APP_ENV"] = environment
		for k, v := range extra {
			values[k] = v
		}
		return Load(env(values))
	}
	all := map[string]string{"RAZORPAY_KEY_ID": "id", "RAZORPAY_KEY_SECRET": "secret", "RAZORPAY_WEBHOOK_SECRET": "hook"}
	if c, err := with("production", nil); err != nil || c.Razorpay != nil {
		t.Errorf("without an account: %+v %v", c.Razorpay, err)
	}
	c, err := with("production", all)
	if err != nil || c.Razorpay == nil || c.Razorpay.URL != "https://api.razorpay.com" || c.Razorpay.WebhookSecret != "hook" {
		t.Fatalf("%+v %v", c.Razorpay, err)
	}
	if _, err := with("production", map[string]string{"RAZORPAY_KEY_ID": "id"}); err == nil || !strings.Contains(err.Error(), "RAZORPAY_WEBHOOK_SECRET") {
		t.Errorf("part of an account: %v", err)
	}
	// Charging saved cards is for accounts allowed to, and is off unless said.
	if c, err := with("production", all); err != nil || c.Razorpay.Recurring {
		t.Errorf("recurring by default: %v", err)
	}
	all["RAZORPAY_RECURRING"] = "true"
	if c, err := with("production", all); err != nil || !c.Razorpay.Recurring {
		t.Errorf("recurring: %v", err)
	}
	all["RAZORPAY_RECURRING"] = "yes"
	if _, err := with("production", all); err == nil || !strings.Contains(err.Error(), "RAZORPAY_RECURRING") {
		t.Errorf("recurring said badly: %v", err)
	}
	delete(all, "RAZORPAY_RECURRING")
	all["RAZORPAY_API_URL"] = "http://localhost:5599"
	if c, err := with("development", all); err != nil || c.Razorpay.URL != "http://localhost:5599" {
		t.Errorf("a stand-in: %v", err)
	}
	// The key goes wherever this points.
	if _, err := with("production", all); err == nil || !strings.Contains(err.Error(), "RAZORPAY_API_URL") {
		t.Errorf("another address in production: %v", err)
	}
}

func TestTurnstileSettings(t *testing.T) {
	with := func(environment string, extra map[string]string) (Config, error) {
		values := valid()
		values["APP_ENV"] = environment
		for k, v := range extra {
			values[k] = v
		}
		return Load(env(values))
	}
	if c, err := with("production", nil); err != nil || c.Turnstile != nil {
		t.Errorf("without keys: %+v %v", c.Turnstile, err)
	}
	keys := map[string]string{"TURNSTILE_SITE_KEY": "0x4AAAAAAAexample", "TURNSTILE_SECRET_KEY": "0x4AAAAAAAsecret-example"}
	if c, err := with("production", keys); err != nil || c.Turnstile == nil || c.Turnstile.VerifyURL != "" {
		t.Fatalf("%+v %v", c.Turnstile, err)
	}
	if _, err := with("production", map[string]string{"TURNSTILE_SITE_KEY": "x"}); err == nil || !strings.Contains(err.Error(), "TURNSTILE_SECRET_KEY") {
		t.Errorf("part of them: %v", err)
	}
	// Cloudflare's published test keys pass or fail everyone.
	for _, test := range []map[string]string{
		{"TURNSTILE_SITE_KEY": "1x00000000000000000000AA", "TURNSTILE_SECRET_KEY": "0x4AAAAAAAsecret-example"},
		{"TURNSTILE_SITE_KEY": "0x4AAAAAAAexample", "TURNSTILE_SECRET_KEY": "1x0000000000000000000000000000000AA"},
		{"TURNSTILE_SITE_KEY": "3x00000000000000000000FF", "TURNSTILE_SECRET_KEY": "2x0000000000000000000000000000000AA"},
	} {
		if _, err := with("production", test); err == nil || !strings.Contains(err.Error(), "test keys") {
			t.Errorf("%v in production: %v", test, err)
		}
		if _, err := with("development", test); err != nil {
			t.Errorf("%v in development: %v", test, err)
		}
	}
	keys["TURNSTILE_VERIFY_URL"] = "http://localhost:5598/verify"
	if _, err := with("production", keys); err == nil || !strings.Contains(err.Error(), "TURNSTILE_VERIFY_URL") {
		t.Errorf("another checker in production: %v", err)
	}
}
