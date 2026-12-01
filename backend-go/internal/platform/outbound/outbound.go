// Package outbound is for requests to addresses that people using the application choose, such as a webhook or a
// browser's push service. Only https is spoken, redirects are not followed, and an address that leads into a private
// network is refused when connecting, so that nobody can have the server call into its own surroundings.
package outbound

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"syscall"
	"time"
)

// ErrRefused means an address may not be called.
var ErrRefused = errors.New("this address may not be called")

// maxAddress is longer than any address worth calling.
const maxAddress = 1000

// shared are addresses used between a provider and its customers, which are not the public internet either.
var shared = netip.MustParsePrefix("100.64.0.0/10")

// public reports whether an address belongs to the public internet.
func public(ip netip.Addr) bool {
	ip = ip.Unmap()
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !shared.Contains(ip)
}

// Check reports ErrRefused for an address that could never be called: what can be told without looking up its name,
// which is judged when it is connected to. Insecure allows plain http and private addresses, for a stand-in on a
// developer's machine.
func Check(address string, insecure bool) (*url.URL, error) {
	if len(address) > maxAddress || strings.TrimSpace(address) != address {
		return nil, ErrRefused
	}
	u, err := url.Parse(address)
	if err != nil || u.Hostname() == "" || u.User != nil || u.Fragment != "" {
		return nil, ErrRefused
	}
	if u.Scheme != "https" && !(insecure && u.Scheme == "http") {
		return nil, ErrRefused
	}
	if !insecure {
		host := strings.TrimSuffix(strings.ToLower(u.Hostname()), ".")
		if ip, err := netip.ParseAddr(host); (err == nil && !public(ip)) || host == "localhost" || strings.HasSuffix(host, ".localhost") {
			return nil, ErrRefused
		}
	}
	return u, nil
}

// refusePrivate runs once a name has been looked up, for the very address about to be connected to.
func refusePrivate(_, address string, _ syscall.RawConn) error {
	at, err := netip.ParseAddrPort(address)
	if err != nil || !public(at.Addr()) {
		return fmt.Errorf("%w: it leads into a private network", ErrRefused)
	}
	return nil
}

// Client makes the requests. It follows no redirect and gives up after timeout. No proxy of the environment is used:
// it would connect where this check cannot see.
func Client(timeout time.Duration, insecure bool) *http.Client {
	dialer := &net.Dialer{Timeout: 5 * time.Second}
	if !insecure {
		dialer.Control = refusePrivate
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			DialContext: dialer.DialContext, TLSHandshakeTimeout: 5 * time.Second, ForceAttemptHTTP2: true,
			MaxIdleConns: 20, IdleConnTimeout: time.Minute,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
