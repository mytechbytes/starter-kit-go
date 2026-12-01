package webhooks_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"starterkit/internal/modules/integrations/webhooks"
	"starterkit/internal/shared/programs"
)

// The guide gives receivers an example to try their code against. It must be what the application itself sends, and
// the guide must name every event.
func TestTheGuideMatchesWhatIsSent(t *testing.T) {
	const (
		body   = `{"id":"019b7a1c-0000-7000-8000-000000000000","type":"webhook.ping"}`
		header = "t=1767225600,v1=b5f214a8d6b8a4c5992cfd8af5a64b6869c7bd925191c13d0fe487f1b311459f"
	)
	at := time.Unix(1767225600, 0)
	if got := webhooks.Sign("whsec_example", at, []byte(body)); got != header {
		t.Errorf("signed as %s", got)
	}
	if err := webhooks.Verify("whsec_example", header, []byte(body), at, time.Minute); err != nil {
		t.Error(err)
	}
	guide, err := os.ReadFile("../../../../docs/INTEGRATIONS.md")
	if err != nil {
		// The container the server is built in holds the backend alone.
		t.Skipf("no guide here: %v", err)
	}
	wanted := []string{body, header, webhooks.SignatureHeader, webhooks.Ping}
	for _, event := range webhooks.Events(programs.Offered{}) {
		wanted = append(wanted, event.Name)
	}
	for _, text := range wanted {
		if !strings.Contains(string(guide), text) {
			t.Errorf("the guide does not say %q", text)
		}
	}
}

func TestOtherThingsDoNotVerify(t *testing.T) {
	at := time.Unix(1767225600, 0)
	good := webhooks.Sign("secret", at, []byte("body"))
	for _, header := range []string{"", "t=1767225600", "v1=00", "t=x,v1=00", "t=1767225600,v1=zz", strings.Replace(good, "t=1767225600", "t=1767225601", 1)} {
		if webhooks.Verify("secret", header, []byte("body"), at, time.Minute) == nil {
			t.Errorf("%q was accepted", header)
		}
	}
	// A receiver is given every signature there is, and one that holds is enough.
	if err := webhooks.Verify("secret", good+",v1=00", []byte("body"), at, time.Minute); err != nil {
		t.Error(err)
	}
}
