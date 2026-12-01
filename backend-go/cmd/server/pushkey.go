package main

import (
	"fmt"
	"io"

	"starterkit/internal/platform/push"
)

// pushKey writes a new key for pushing notifications to browsers, as a line for the environment.
func pushKey(out io.Writer) error {
	key, err := push.NewKey()
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(out, "WEB_PUSH_PRIVATE_KEY=%s\n", key)
	return err
}
