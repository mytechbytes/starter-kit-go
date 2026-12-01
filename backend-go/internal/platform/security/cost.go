//go:build !fasthash

package security

// What it costs to try one password.
const (
	memoryKiB  = 64 * 1024
	iterations = 3
)
