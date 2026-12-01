package storage

// Object storage that speaks the S3 protocol: Amazon S3 and the many services like it. Requests are signed as AWS
// Signature Version 4 describes, for the four things asked of a bucket here.

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
)

// S3Options say which bucket, and as whom.
type S3Options struct {
	// Endpoint is the service's address, such as "https://s3.eu-west-1.amazonaws.com".
	Endpoint string
	Region   string
	Bucket   string
	// AccessKey and SecretKey need leave to get, put and delete objects in the bucket, and to list it.
	AccessKey, SecretKey string
	// PathStyle puts the bucket in the path (endpoint/bucket/key) rather than in the host's name
	// (bucket.endpoint/key). Stand-ins and some services need it.
	PathStyle bool
	// Prefix goes before every key, such as "production/", so that a bucket can be shared. Empty for none.
	Prefix string
}

// S3 keeps files in a bucket.
type S3 struct {
	o      S3Options
	base   *url.URL
	client *http.Client
	now    func() time.Time
	// pause waits between tries.
	pause func(context.Context, time.Duration) error
}

// maxObject is more than any file the application keeps; reading stops there.
const maxObject = 32 << 20

// tries is how often a request is made before giving up. Every one asked here may safely be made again.
const tries = 3

// NewS3 returns a Store on a bucket. It asks the service nothing yet: Check does.
func NewS3(o S3Options) (*S3, error) {
	base, err := url.Parse(o.Endpoint)
	if err != nil || base.Host == "" || (base.Scheme != "https" && base.Scheme != "http") || strings.Trim(base.Path, "/") != "" {
		return nil, errors.New("file storage: the endpoint must be an address such as https://s3.example.com")
	}
	if o.Bucket == "" || o.Region == "" || o.AccessKey == "" || o.SecretKey == "" {
		return nil, errors.New("file storage: a bucket, a region and both keys are needed")
	}
	if !o.PathStyle {
		base.Host = o.Bucket + "." + base.Host
	}
	base.Path = ""
	return &S3{
		o: o, base: base, now: time.Now,
		client: &http.Client{
			Timeout: 30 * time.Second,
			// A signature is for one host: following elsewhere would only be refused, less clearly.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		pause: func(ctx context.Context, d time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
				return nil
			}
		},
	}, nil
}

// address is where an object is, or the bucket itself for an empty key.
func (s *S3) address(key string) *url.URL {
	u := *s.base
	path := "/"
	if s.o.PathStyle {
		path += s.o.Bucket
		if key != "" {
			path += "/"
		}
	}
	if key != "" {
		path += s.o.Prefix + key
	}
	u.Path = path
	// Sent exactly as signed.
	u.RawPath = escapePath(path)
	return &u
}

// escapePath writes a path as a signature counts it: everything but letters, digits, "-", "_", ".", "~" and "/" as
// percent and two capitals.
func escapePath(path string) string {
	var b strings.Builder
	for _, c := range []byte(path) {
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '-', c == '_', c == '.', c == '~', c == '/':
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "%%%02X", c)
		}
	}
	return b.String()
}

func hashed(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func keyed(key []byte, data string) []byte {
	h := hmac.New(sha256.New, key)
	h.Write([]byte(data))
	return h.Sum(nil)
}

// sign adds the date, the body's hash and the Authorization header. Every header on the request is signed, and the
// host. The requests made here have no query.
func (s *S3) sign(r *http.Request, body []byte, at time.Time) {
	stamp := at.UTC().Format("20060102T150405Z")
	day := stamp[:8]
	payload := hashed(body)
	r.Header.Set("X-Amz-Date", stamp)
	r.Header.Set("X-Amz-Content-Sha256", payload)

	values := map[string]string{"host": r.URL.Host}
	for name, held := range r.Header {
		values[strings.ToLower(name)] = strings.TrimSpace(strings.Join(held, ","))
	}
	names := make([]string, 0, len(values))
	for name := range values {
		names = append(names, name)
	}
	slices.Sort(names)
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + values[name] + "\n")
	}
	signed := strings.Join(names, ";")
	canonical := strings.Join([]string{r.Method, r.URL.EscapedPath(), r.URL.RawQuery, headers.String(), signed, payload}, "\n")
	scope := day + "/" + s.o.Region + "/s3/aws4_request"
	toSign := strings.Join([]string{"AWS4-HMAC-SHA256", stamp, scope, hashed([]byte(canonical))}, "\n")
	key := keyed(keyed(keyed(keyed([]byte("AWS4"+s.o.SecretKey), day), s.o.Region), "s3"), "aws4_request")
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+s.o.AccessKey+"/"+scope+
		",SignedHeaders="+signed+",Signature="+hex.EncodeToString(keyed(key, toSign)))
}

// refusal is what the service says is wrong.
type refusal struct {
	status int
	Code   string `xml:"Code"`
	reason string
}

func (r *refusal) Error() string {
	said := r.Code
	if said == "" {
		said = r.reason
	}
	return fmt.Sprintf("file storage answered %d %s", r.status, said)
}

// do makes a request, trying again after a fault of the network or the service. The answer's body is the caller's to
// close. An answer that is not a success is returned as a *refusal.
func (s *S3) do(ctx context.Context, method, key string, body []byte) (*http.Response, error) {
	for try := 1; ; try++ {
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		r, err := http.NewRequestWithContext(ctx, method, s.address(key).String(), reader)
		if err != nil {
			return nil, err
		}
		s.sign(r, body, s.now())
		response, err := s.client.Do(r)
		if err == nil {
			if response.StatusCode >= 200 && response.StatusCode < 300 {
				return response, nil
			}
			said := &refusal{status: response.StatusCode, reason: http.StatusText(response.StatusCode)}
			// A body that is not the service's usual XML leaves the status to speak.
			_ = xml.NewDecoder(io.LimitReader(response.Body, 64<<10)).Decode(said)
			_ = response.Body.Close()
			if response.StatusCode < 500 && response.StatusCode != http.StatusTooManyRequests {
				return nil, said
			}
			err = said
		}
		if try == tries || ctx.Err() != nil {
			return nil, fmt.Errorf("file storage: %w", err)
		}
		if werr := s.pause(ctx, time.Duration(try*try)*200*time.Millisecond); werr != nil {
			return nil, werr
		}
	}
}

// absent reports whether an answer means there is no such object. A bucket that is not there is a fault, not an
// absent file.
func absent(err error) bool {
	var said *refusal
	return errors.As(err, &said) && said.status == http.StatusNotFound && said.Code != "NoSuchBucket"
}

func (s *S3) check(key string) error {
	if !keyForm.MatchString(key) {
		return fmt.Errorf("%q is not a storage key", key)
	}
	return nil
}

// Put implements Store. An object appears whole or not at all.
func (s *S3) Put(ctx context.Context, key string, data []byte) error {
	if err := s.check(key); err != nil {
		return err
	}
	if data == nil {
		data = []byte{}
	}
	response, err := s.do(ctx, http.MethodPut, key, data)
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// content is a file read from the bucket.
type content struct{ *bytes.Reader }

func (content) Close() error { return nil }

// Open implements Store. The whole file is read: the application's files are pictures of a few megabytes at most.
func (s *S3) Open(ctx context.Context, key string) (io.ReadSeekCloser, error) {
	if err := s.check(key); err != nil {
		return nil, err
	}
	response, err := s.do(ctx, http.MethodGet, key, nil)
	if absent(err) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = response.Body.Close() }()
	data, err := io.ReadAll(io.LimitReader(response.Body, maxObject+1))
	if err != nil {
		return nil, fmt.Errorf("file storage: %w", err)
	}
	if len(data) > maxObject {
		return nil, errors.New("file storage: the object is larger than any file kept here")
	}
	return content{bytes.NewReader(data)}, nil
}

// Delete implements Store.
func (s *S3) Delete(ctx context.Context, key string) error {
	if err := s.check(key); err != nil {
		return err
	}
	response, err := s.do(ctx, http.MethodDelete, key, nil)
	if absent(err) {
		return nil
	}
	if err != nil {
		return err
	}
	return response.Body.Close()
}

// Size implements Store.
func (s *S3) Size(ctx context.Context, key string) (int64, error) {
	if err := s.check(key); err != nil {
		return 0, err
	}
	response, err := s.do(ctx, http.MethodHead, key, nil)
	// The answer to HEAD has no body to say what is missing.
	if absent(err) {
		return 0, ErrNotFound
	}
	if err != nil {
		return 0, err
	}
	return response.ContentLength, response.Body.Close()
}

// Check implements Store: the bucket is there and the keys may use it.
func (s *S3) Check(ctx context.Context) error {
	response, err := s.do(ctx, http.MethodHead, "", nil)
	if err != nil {
		return err
	}
	return response.Body.Close()
}
