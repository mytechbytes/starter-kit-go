//go:build fasthash

// Weak hashing, for tests alone. Nearly every server test signs someone in, and at full cost, with the race detector
// watching, that is most of their running time. `make race` builds with this; nothing that runs for people may.

package security

import "testing"

const (
	memoryKiB  = 1024
	iterations = 1
)

// A program built this way by mistake does not start.
func init() {
	if !testing.Testing() {
		panic("built with the fasthash tag, which weakens password hashing: it is for tests only")
	}
}
