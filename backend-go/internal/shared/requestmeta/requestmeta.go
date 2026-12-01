// Package requestmeta carries what is known about a request, for logs and the audit trail.
package requestmeta

import (
	"context"
	"net/netip"
)

// Meta describes where a request came from. It is empty for work not started by a request.
type Meta struct {
	RequestID string
	IP        netip.Addr
	UserAgent string
	// Accepts is the Accept-Language header: the languages the caller reads.
	Accepts string
}

// Network is where a request came from as limits count it: an IPv4 address as it is, an IPv6 one by its first 64 bits.
// That is the least a connection is usually given, so changing addresses within it buys no further tries.
func (m Meta) Network() string {
	if ip := m.IP; ip.Is6() && !ip.Is4In6() {
		if prefix, err := ip.WithZone("").Prefix(64); err == nil {
			return prefix.String()
		}
	}
	return m.IP.Unmap().String()
}

type key struct{}

// With attaches m to ctx.
func With(ctx context.Context, m Meta) context.Context { return context.WithValue(ctx, key{}, m) }

// From returns the request's description.
func From(ctx context.Context) Meta {
	m, _ := ctx.Value(key{}).(Meta)
	return m
}
