package app_test

import (
	"strings"
	"testing"
)

func Test__Name__AnswersThoseSignedIn(t *testing.T) {
	needs(t, "__name__")
	a := withAcme(t)
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.get("/api/v1/__name__"))
	member := a.signedInAs(t, "member@example.com")
	if r := member.want(200, member.get("/api/v1/__name__")); !strings.Contains(r.raw, `"__name__"`) {
		t.Errorf("%s", r.raw)
	}
}
