// Package config reads the environment once, at start, and refuses to run on a mistake.
package config

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"starterkit/internal/platform/push"
	"starterkit/internal/platform/report"
	"starterkit/internal/platform/storage"
)

// Environment says how strict the application is.
type Environment string

const (
	Development Environment = "development"
	Test        Environment = "test"
	Production  Environment = "production"
)

// Config is everything the application takes from outside. ENVIRONMENT_VARIABLES.md describes each variable.
type Config struct {
	Env             Environment
	HTTPAddr        string
	DatabaseURL     string
	RedisURL        string
	LogLevel        slog.Level
	AppOrigin       string
	TrustedProxies  []string
	ShutdownTimeout time.Duration
	// Release names the version running, in metrics, error reports and traces.
	Release string
	// MetricsAddr is where metrics are answered, on a port of their own that is not reachable from outside; empty for
	// nowhere.
	MetricsAddr string
	// ErrorDSN is where faults are reported; nil to report none.
	ErrorDSN *report.DSN
	// TraceEndpoint is an OpenTelemetry collector spoken to over HTTP; empty to trace nothing. TraceRatio is the share
	// of requests traced.
	TraceEndpoint string
	TraceRatio    float64
	// StoragePath is the folder uploaded files are kept in, unless S3Files says they are in a bucket.
	StoragePath string
	// S3 names a bucket of object storage; nil if none is set up. S3Files says uploaded files are kept there; otherwise
	// the bucket only stands ready for copying them to or from it.
	S3      *storage.S3Options
	S3Files bool

	// AuthSecret signs access tokens and keys the hashes of codes and identifiers.
	AuthSecret []byte
	// EncryptionKey protects what is stored encrypted. Losing it loses that data. OtherKeys can still open what they
	// protected, while the key is being changed.
	EncryptionKey []byte
	OtherKeys     [][]byte
	Mail          Mail
	SMS           SMS
	Providers     Providers
	// WebhooksAllowPrivate lets webhooks be sent to plain http and private addresses: for a stand-in while developing,
	// never in production.
	WebhooksAllowPrivate bool
	// Push is how notifications are pushed to browsers; nil to push none.
	Push *Push
	// Razorpay is nil where money is not taken online.
	Razorpay *Razorpay
	// Turnstile is nil where no check that a person is asking is set up.
	Turnstile *Turnstile
}

// Push is how notifications are pushed to browsers.
type Push struct {
	Keys push.Keys
	// Subject is how a push service reaches whoever runs this installation.
	Subject string
	// AllowPrivate lets browsers' push services be on a private network or speak plain http: for a stand-in while
	// developing, never in production.
	AllowPrivate bool
}

// Mail is how email is sent.
type Mail struct {
	Host, Username, Password string
	Port                     int
	// TLS is "starttls", "tls" or, outside production, "none".
	TLS  string
	From string
}

// SMS is how text messages are sent. With no provider, signing in by mobile number is not offered.
type SMS struct {
	Provider string // "", "mailpit", "twilio" or "webhook"
	// DefaultCountry is chosen at first on the screen, and AllowedCountries limit where codes are sent (all if empty).
	DefaultCountry   string
	AllowedCountries []string
	TwilioAccountSID string
	TwilioAuthToken  string
	TwilioFrom       string
	WebhookURL       string
	WebhookToken     string
}

// Turnstile is the CAPTCHA shown to make sure a person is asking.
type Turnstile struct {
	// SiteKey is public; Secret is the server's.
	SiteKey, Secret string
	// VerifyURL is empty for Cloudflare; only development points it elsewhere.
	VerifyURL string
}

// Razorpay is the account money is taken through online.
type Razorpay struct {
	KeyID, KeySecret string
	// WebhookSecret signs the provider's callbacks. It is not the key's secret.
	WebhookSecret string
	// URL is the API's address; only development points it elsewhere.
	URL string
	// Recurring says the account is enabled for recurring payments, so that teams may save a card to be charged.
	Recurring bool
}

// Providers are the identity providers people may sign in with. One without credentials is not offered.
type Providers struct {
	Google    *OAuthClient
	Microsoft *MicrosoftClient
	Apple     *AppleClient
}

// OAuthClient is this application's registration at a provider.
type OAuthClient struct {
	ClientID, ClientSecret string
}

// MicrosoftClient adds who may sign in: "common", "organizations", "consumers" or one tenant's id.
type MicrosoftClient struct {
	OAuthClient
	Tenant string
}

// AppleClient holds what Apple's signed client secret is made from.
type AppleClient struct {
	ClientID, TeamID, KeyID string
	PrivateKey              *ecdsa.PrivateKey
}

// testKey reports whether a Turnstile key is one of those Cloudflare publishes for tests.
func testKey(key string) bool {
	return len(key) > 20 && (key[0] == '1' || key[0] == '2' || key[0] == '3') && key[1:20] == "x000000000000000000"
}

// IsProduction reports whether development conveniences must be off.
func (c Config) IsProduction() bool { return c.Env == Production }

// Load builds a Config from getenv, reporting every problem found rather than only the first.
func Load(getenv func(string) string) (Config, error) {
	var problems []error
	fail := func(name, why string) { problems = append(problems, fmt.Errorf("%s %s", name, why)) }
	value := func(name, fallback string) string {
		if v := strings.TrimSpace(getenv(name)); v != "" {
			return v
		}
		return fallback
	}
	required := func(name string) string {
		v := value(name, "")
		if v == "" {
			fail(name, "is required")
		}
		return v
	}

	// Production unless said otherwise, so that forgetting the variable never loosens anything.
	c := Config{
		StoragePath: value("STORAGE_PATH", "./data/uploads"),
		Env:         Environment(value("APP_ENV", string(Production))),
		HTTPAddr:    value("HTTP_ADDR", ":8080"),
		DatabaseURL: required("DATABASE_URL"),
		RedisURL:    required("REDIS_URL"),
		AppOrigin:   strings.TrimRight(required("APP_ORIGIN"), "/"),
	}
	switch c.Env {
	case Development, Test, Production:
	default:
		fail("APP_ENV", "must be development, test or production")
	}

	if err := c.LogLevel.UnmarshalText([]byte(value("LOG_LEVEL", "info"))); err != nil {
		fail("LOG_LEVEL", "must be debug, info, warn or error")
	}

	if c.AppOrigin != "" {
		u, err := url.Parse(c.AppOrigin)
		switch {
		case err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil:
			fail("APP_ORIGIN", "must be an origin such as https://app.example.com")
		case c.IsProduction() && u.Scheme != "https":
			fail("APP_ORIGIN", "must use https in production")
		}
	}

	switch driver := value("STORAGE_DRIVER", "local"); driver {
	case "local":
	case "s3":
		c.S3Files = true
	default:
		fail("STORAGE_DRIVER", "must be local or s3")
	}
	if c.S3Files || value("S3_BUCKET", "") != "" {
		options := storage.S3Options{
			Region: required("S3_REGION"), Bucket: required("S3_BUCKET"), AccessKey: required("S3_ACCESS_KEY_ID"),
			// Taken as it is: a space can be part of a secret.
			SecretKey: getenv("S3_SECRET_ACCESS_KEY"), Prefix: value("S3_PREFIX", ""),
		}
		if options.SecretKey == "" {
			fail("S3_SECRET_ACCESS_KEY", "is required")
		}
		// Left out, the address of Amazon's service in the region.
		options.Endpoint = strings.TrimRight(value("S3_ENDPOINT", "https://s3."+options.Region+".amazonaws.com"), "/")
		if u, err := url.Parse(options.Endpoint); err != nil || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" ||
			(u.Scheme != "https" && (c.IsProduction() || u.Scheme != "http")) {
			fail("S3_ENDPOINT", "must be an address such as https://s3.example.com (https in production)")
		}
		switch style := value("S3_PATH_STYLE", "false"); style {
		case "true":
			options.PathStyle = true
		case "false":
		default:
			fail("S3_PATH_STYLE", "must be true or false")
		}
		if options.Prefix != "" && !prefixForm.MatchString(options.Prefix) {
			fail("S3_PREFIX", "must be folders such as production/, of letters, digits, \".\", \"_\" and \"-\"")
		}
		c.S3 = &options
	}

	for _, entry := range strings.Split(value("TRUSTED_PROXIES", ""), ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		if _, err := netip.ParsePrefix(entry); err != nil {
			fail("TRUSTED_PROXIES", fmt.Sprintf("holds %q, which is not an address range such as 10.0.0.0/8", entry))
			continue
		}
		c.TrustedProxies = append(c.TrustedProxies, entry)
	}

	if secret := required("AUTH_SECRET"); secret != "" {
		if len(secret) < 32 {
			fail("AUTH_SECRET", "must be at least 32 characters")
		}
		c.AuthSecret = []byte(secret)
	}
	if key := required("ENCRYPTION_KEY"); key != "" {
		decoded, err := hex.DecodeString(key)
		if err != nil || len(decoded) != 32 {
			fail("ENCRYPTION_KEY", "must be 64 hexadecimal characters (32 bytes)")
		}
		c.EncryptionKey = decoded
	}
	for _, entry := range strings.Split(value("ENCRYPTION_OTHER_KEYS", ""), ",") {
		if entry = strings.TrimSpace(entry); entry == "" {
			continue
		}
		decoded, err := hex.DecodeString(entry)
		if err != nil || len(decoded) != 32 {
			// Never repeated: it may be nearly a key.
			fail("ENCRYPTION_OTHER_KEYS", "must be keys of 64 hexadecimal characters, separated by commas")
			continue
		}
		c.OtherKeys = append(c.OtherKeys, decoded)
	}

	c.Mail = Mail{
		Host: required("SMTP_HOST"), Username: value("SMTP_USERNAME", ""), Password: getenv("SMTP_PASSWORD"),
		TLS: value("SMTP_TLS", "starttls"), From: required("MAIL_FROM"),
	}
	switch c.Mail.TLS {
	case "starttls", "tls":
	case "none":
		if c.IsProduction() {
			fail("SMTP_TLS", "must be starttls or tls in production")
		}
	default:
		fail("SMTP_TLS", "must be starttls, tls or none")
	}
	port, err := strconv.Atoi(value("SMTP_PORT", "587"))
	if err != nil || port < 1 || port > 65535 {
		fail("SMTP_PORT", "must be a port number")
	}
	c.Mail.Port = port
	if c.Mail.From != "" {
		if _, err := mail.ParseAddress(c.Mail.From); err != nil {
			fail("MAIL_FROM", "must be an address such as Starter Kit <no-reply@example.com>")
		}
	}

	c.SMS = SMS{
		Provider: value("SMS_PROVIDER", ""), DefaultCountry: strings.ToUpper(value("SMS_DEFAULT_COUNTRY", "US")),
		TwilioAccountSID: value("TWILIO_ACCOUNT_SID", ""), TwilioAuthToken: value("TWILIO_AUTH_TOKEN", ""), TwilioFrom: value("TWILIO_FROM", ""),
		WebhookURL: value("SMS_WEBHOOK_URL", ""), WebhookToken: value("SMS_WEBHOOK_TOKEN", ""),
	}
	if !isCountry(c.SMS.DefaultCountry) {
		fail("SMS_DEFAULT_COUNTRY", "must be a two-letter country code")
	}
	for _, code := range strings.Split(value("SMS_ALLOWED_COUNTRIES", ""), ",") {
		if code = strings.ToUpper(strings.TrimSpace(code)); code == "" {
			continue
		}
		if !isCountry(code) {
			fail("SMS_ALLOWED_COUNTRIES", fmt.Sprintf("holds %q, which is not a two-letter country code", code))
			continue
		}
		c.SMS.AllowedCountries = append(c.SMS.AllowedCountries, code)
	}
	switch c.SMS.Provider {
	case "":
	case "mailpit":
		// It hands text messages to a development mailbox, where anyone with access reads the codes.
		if c.IsProduction() {
			fail("SMS_PROVIDER", "cannot be mailpit in production")
		}
	case "twilio":
		required("TWILIO_ACCOUNT_SID")
		required("TWILIO_AUTH_TOKEN")
		required("TWILIO_FROM")
	case "webhook":
		if address := required("SMS_WEBHOOK_URL"); address != "" {
			u, err := url.Parse(address)
			if err != nil || u.Host == "" || (u.Scheme != "https" && (c.IsProduction() || u.Scheme != "http")) {
				fail("SMS_WEBHOOK_URL", "must be an https address")
			}
		}
	default:
		fail("SMS_PROVIDER", "must be empty, mailpit, twilio or webhook")
	}

	// A provider is configured by all of its variables or none of them: half of them is a mistake.
	group := func(names ...string) bool {
		set := 0
		for _, name := range names {
			if value(name, "") != "" {
				set++
			}
		}
		if set > 0 && set < len(names) {
			for _, name := range names {
				if value(name, "") == "" {
					fail(name, "is required, as "+strings.Join(names, ", ")+" go together")
				}
			}
		}
		return set == len(names)
	}
	const razorpayAPI = "https://api.razorpay.com"
	if group("RAZORPAY_KEY_ID", "RAZORPAY_KEY_SECRET", "RAZORPAY_WEBHOOK_SECRET") {
		account := &Razorpay{
			KeyID: value("RAZORPAY_KEY_ID", ""), KeySecret: value("RAZORPAY_KEY_SECRET", ""),
			WebhookSecret: value("RAZORPAY_WEBHOOK_SECRET", ""),
			URL:           strings.TrimRight(value("RAZORPAY_API_URL", razorpayAPI), "/"),
		}
		switch value("RAZORPAY_RECURRING", "false") {
		case "true":
			account.Recurring = true
		case "false":
		default:
			fail("RAZORPAY_RECURRING", "must be true or false")
		}
		u, err := url.Parse(account.URL)
		switch {
		case err != nil || u.Host == "" || u.Path != "" || u.User != nil || u.RawQuery != "" || (u.Scheme != "https" && u.Scheme != "http"):
			fail("RAZORPAY_API_URL", "must be an address such as "+razorpayAPI)
		case c.IsProduction() && account.URL != razorpayAPI:
			// The account's key is sent there.
			fail("RAZORPAY_API_URL", "must be left out in production")
		}
		c.Razorpay = account
	}
	if group("TURNSTILE_SITE_KEY", "TURNSTILE_SECRET_KEY") {
		widget := &Turnstile{
			SiteKey: value("TURNSTILE_SITE_KEY", ""), Secret: value("TURNSTILE_SECRET_KEY", ""), VerifyURL: value("TURNSTILE_VERIFY_URL", ""),
		}
		switch {
		case c.IsProduction() && widget.VerifyURL != "":
			// The secret is sent there, and its answer is believed.
			fail("TURNSTILE_VERIFY_URL", "must be left out in production")
		case c.IsProduction() && (testKey(widget.SiteKey) || testKey(widget.Secret)):
			fail("TURNSTILE_SITE_KEY", "and TURNSTILE_SECRET_KEY must not be Cloudflare's test keys in production: they let everything pass or fail")
		}
		if widget.VerifyURL != "" {
			if u, err := url.Parse(widget.VerifyURL); err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
				fail("TURNSTILE_VERIFY_URL", "must be an address")
			}
		}
		c.Turnstile = widget
	}
	if group("GOOGLE_CLIENT_ID", "GOOGLE_CLIENT_SECRET") {
		c.Providers.Google = &OAuthClient{ClientID: value("GOOGLE_CLIENT_ID", ""), ClientSecret: value("GOOGLE_CLIENT_SECRET", "")}
	}
	if group("MICROSOFT_CLIENT_ID", "MICROSOFT_CLIENT_SECRET") {
		tenant := value("MICROSOFT_TENANT", "common")
		if !tenantForm.MatchString(tenant) {
			fail("MICROSOFT_TENANT", "must be common, organizations, consumers or a tenant id")
		}
		c.Providers.Microsoft = &MicrosoftClient{
			OAuthClient: OAuthClient{ClientID: value("MICROSOFT_CLIENT_ID", ""), ClientSecret: value("MICROSOFT_CLIENT_SECRET", "")},
			Tenant:      tenant,
		}
	}
	if group("APPLE_CLIENT_ID", "APPLE_TEAM_ID", "APPLE_KEY_ID", "APPLE_PRIVATE_KEY") {
		key, err := parseAppleKey(value("APPLE_PRIVATE_KEY", ""))
		if err != nil {
			fail("APPLE_PRIVATE_KEY", "must be the contents of Apple's .p8 file, as it is or in base64")
		}
		c.Providers.Apple = &AppleClient{
			ClientID: value("APPLE_CLIENT_ID", ""), TeamID: value("APPLE_TEAM_ID", ""), KeyID: value("APPLE_KEY_ID", ""), PrivateKey: key,
		}
	}

	c.Release = value("APP_VERSION", "")
	if c.MetricsAddr = value("METRICS_ADDR", ""); c.MetricsAddr != "" {
		if _, port, err := net.SplitHostPort(c.MetricsAddr); err != nil || port == "" {
			fail("METRICS_ADDR", "must be an address to listen on, such as :9090")
		} else if c.MetricsAddr == c.HTTPAddr {
			fail("METRICS_ADDR", "must not be the address requests are answered on: metrics are not for everyone")
		}
	}
	if raw := value("ERROR_REPORTING_DSN", ""); raw != "" {
		dsn, err := report.ParseDSN(raw)
		switch {
		case err != nil:
			fail("ERROR_REPORTING_DSN", "is "+err.Error())
		case c.IsProduction() && !strings.HasPrefix(raw, "https://"):
			fail("ERROR_REPORTING_DSN", "must use https in production")
		default:
			c.ErrorDSN = &dsn
		}
	}
	if c.TraceEndpoint = value("OTEL_EXPORTER_OTLP_ENDPOINT", ""); c.TraceEndpoint != "" {
		u, err := url.Parse(c.TraceEndpoint)
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
			fail("OTEL_EXPORTER_OTLP_ENDPOINT", "must be an address such as http://collector:4318")
		}
	}
	ratio, err := strconv.ParseFloat(value("TRACE_SAMPLE_RATIO", "0.1"), 64)
	if err != nil || !(ratio >= 0 && ratio <= 1) {
		fail("TRACE_SAMPLE_RATIO", "must be a number from 0 to 1")
	}
	c.TraceRatio = ratio

	switch allow := value("WEBHOOKS_ALLOW_PRIVATE", "false"); {
	case allow != "true" && allow != "false":
		fail("WEBHOOKS_ALLOW_PRIVATE", "must be true or false")
	case allow == "true" && c.IsProduction():
		fail("WEBHOOKS_ALLOW_PRIVATE", "must not be true in production: team members could make the server call into your network")
	default:
		c.WebhooksAllowPrivate = allow == "true"
	}
	allowPrivate := value("WEB_PUSH_ALLOW_PRIVATE", "false")
	switch {
	case allowPrivate != "true" && allowPrivate != "false":
		fail("WEB_PUSH_ALLOW_PRIVATE", "must be true or false")
	case allowPrivate == "true" && c.IsProduction():
		fail("WEB_PUSH_ALLOW_PRIVATE", "must not be true in production: anyone signed in could make the server call into your network")
	}
	if private := value("WEB_PUSH_PRIVATE_KEY", ""); private != "" {
		keys, err := push.ParseKeys(private)
		if err != nil {
			fail("WEB_PUSH_PRIVATE_KEY", "must be a key made by \"server push-key\"")
		}
		subject := required("WEB_PUSH_SUBJECT")
		if subject != "" && !strings.HasPrefix(subject, "mailto:") && !strings.HasPrefix(subject, "https://") {
			fail("WEB_PUSH_SUBJECT", "must be mailto:you@example.com or an https address")
		}
		c.Push = &Push{Keys: keys, Subject: subject, AllowPrivate: allowPrivate == "true"}
	}

	timeout, err := time.ParseDuration(value("SHUTDOWN_TIMEOUT", "15s"))
	if err != nil || timeout <= 0 {
		fail("SHUTDOWN_TIMEOUT", "must be a positive duration such as 15s")
	}
	c.ShutdownTimeout = timeout

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("configuration: %w", errors.Join(problems...))
	}
	return c, nil
}

var (
	prefixForm  = regexp.MustCompile(`^([A-Za-z0-9][A-Za-z0-9._-]*/)+$`)
	countryForm = regexp.MustCompile(`^[A-Z]{2}$`)
	tenantForm  = regexp.MustCompile(`^(common|organizations|consumers|[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12})$`)
)

func isCountry(code string) bool { return countryForm.MatchString(code) }

// parseAppleKey reads the .p8 key. Variables hold one line poorly, so base64 of the file is accepted as well.
func parseAppleKey(value string) (*ecdsa.PrivateKey, error) {
	data := []byte(strings.ReplaceAll(value, `\n`, "\n"))
	if decoded, err := base64.StdEncoding.DecodeString(value); err == nil {
		data = decoded
	}
	block, _ := pem.Decode(data)
	if block == nil {
		return nil, errors.New("not a PEM key")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	key, ok := parsed.(*ecdsa.PrivateKey)
	if !ok {
		return nil, errors.New("not an elliptic curve key")
	}
	return key, nil
}
