package app_test

import (
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"
)

type found struct {
	People []struct {
		ID                 uuid.UUID
		Name, Email, Phone string
		TeamID, MemberID   *uuid.UUID
		TeamName           string
	}
	Teams []struct {
		ID             uuid.UUID
		Name           string
		Administration bool
	}
	Invoices []struct {
		ID             uuid.UUID
		Number         *string
		TeamID         uuid.UUID
		TeamName       string
		Status         string
		Administration bool
	}
}

func (b *browser) search(words string) found {
	b.t.Helper()
	var f found
	b.want(200, b.get("/api/v1/search?q="+url.QueryEscape(words))).into(b.t, &f)
	return f
}

// all names everything found, for comparing.
func (f found) all() string {
	out := []string{}
	for _, p := range f.People {
		out = append(out, "person "+p.Name)
	}
	for _, t := range f.Teams {
		out = append(out, "team "+t.Name)
	}
	for _, i := range f.Invoices {
		number := "draft"
		if i.Number != nil {
			number = "numbered"
		}
		out = append(out, number+" invoice of "+i.TeamName)
	}
	return strings.Join(out, "; ")
}

// billedBoth gives Acme an issued invoice and a draft, and Globex an issued one.
func billedBoth(t *testing.T, a acme) *browser {
	t.Helper()
	admin := a.signedInAs(t, "admin@example.com")
	if !has("billing") {
		return admin
	}
	a.billed(t, admin, a.team)
	a.billed(t, admin, a.globex)
	admin.want(201, admin.post(billingAdmin+"/invoices", draft(a.team, 700)))
	return admin
}

func TestSearchFindsWhatEachPersonMaySee(t *testing.T) {
	needs(t, "search")
	a := withAcme(t)
	admin := billedBoth(t, a)
	owner := a.signedInAs(t, "owner@example.com")
	outsider := a.signedInAs(t, "outsider@example.com")

	// An administrator finds anyone, any team and any invoice, drafts among them.
	if got := admin.search("chris").all(); got != "person Chris Okafor; team Chris Okafor's team; team Globex" {
		t.Errorf("administrator, an owner's name: %q", got)
	}
	f := admin.search("acme")
	if len(f.Teams) != 1 || !f.Teams[0].Administration || has("billing") && (len(f.Invoices) != 2 || !f.Invoices[0].Administration) {
		t.Errorf("administrator, a team: %s", f.all())
	}
	if f := admin.search("jordan"); len(f.People) != 1 || f.People[0].TeamID != nil || f.People[0].MemberID != nil {
		t.Errorf("administrator, a person: %+v", f.People)
	}

	// Someone in a team finds its people, the team and its issued invoices, and nothing of another's.
	f = owner.search("acme")
	own := "team Acme"
	if has("billing") {
		own += "; numbered invoice of Acme"
	}
	if f.all() != own || f.Teams[0].Administration || has("billing") && f.Invoices[0].Administration {
		t.Errorf("owner, own team: %s %+v", f.all(), f)
	}
	for _, words := range []string{"globex", "chris", "outsider@example.com", "Okafor"} {
		if got := owner.search(words).all(); got != "" {
			t.Errorf("owner searching %q: %q", words, got)
		}
	}
	people := owner.search("jordan").People
	if len(people) != 1 || people[0].TeamID == nil || *people[0].TeamID != a.team || *people[0].MemberID != a.member || people[0].TeamName != "Acme" {
		t.Errorf("owner, a member: %+v", people)
	}
	for _, words := range []string{"acme", "jordan", "owner@example.com"} {
		if got := outsider.search(words).all(); got != "" {
			t.Errorf("outsider searching %q: %q", words, got)
		}
	}

	// A team's list of members shows no telephone numbers, so a number finds nobody through it.
	a.exec(t, `UPDATE users SET phone = '+919800000042' WHERE email = 'member@example.com'`)
	if got := owner.search("9800000042").all(); got != "" {
		t.Errorf("owner, a number: %q", got)
	}
	if f := admin.search("9800000042"); len(f.People) != 1 || f.People[0].Phone != "+919800000042" {
		t.Errorf("administrator, a number: %+v", f.People)
	}

	// Words are taken as typed, and one character searches for nothing.
	for _, words := range []string{"%%", "__", "a", " a ", "", strings.Repeat("a", 101)} {
		if got := admin.search(words).all(); got != "" {
			t.Errorf("%q: %q", words, got)
		}
	}
	anonymous := a.browser(t)
	anonymous.want(401, anonymous.get("/api/v1/search?q=acme"))
}

// The promise of this search: nothing is shown that cannot be opened. Every result of every sample account is opened.
func TestEverySearchResultCanBeOpened(t *testing.T) {
	needs(t, "search")
	needs(t, "billing")
	a := withAcme(t)
	billedBoth(t, a)
	owner := a.signedInAs(t, "owner@example.com")
	// A member who may read the invoices and not the members, and one who may do neither.
	reader := a.customRole(t, owner, "Invoice reader", "team:teams.team.read", "team:billing.invoice.read")
	owner.want(200, owner.patch(at(a.team, "/members/", a.member.String()), object{"roleId": reader}))
	a.platformRole(t, a.signedInAs(t, "superadmin@example.com"), "People reader", "outsider@example.com", "platform:users.user.read")

	results := 0
	for _, email := range []string{"superadmin@example.com", "admin@example.com", "owner@example.com", "teamadmin@example.com",
		"member@example.com", "outsider@example.com"} {
		b := a.signedInAs(t, email)
		for _, words := range []string{"ac", "glo", "al", "an", "ex", "or", "INV", "example.com"} {
			f := b.search(words)
			open := []string{}
			for _, p := range f.People {
				if p.TeamID == nil {
					open = append(open, "/api/v1/admin/users/"+p.ID.String())
				} else {
					open = append(open, at(*p.TeamID, "/members/", p.MemberID.String()))
				}
			}
			for _, team := range f.Teams {
				if team.Administration {
					open = append(open, "/api/v1/admin/teams/"+team.ID.String())
				} else {
					open = append(open, at(team.ID))
				}
			}
			for _, i := range f.Invoices {
				if i.Administration {
					open = append(open, invoiceAt(i.ID))
				} else {
					open = append(open, at(i.TeamID, "/billing/invoices/", i.ID.String()))
				}
			}
			for _, path := range open {
				if r := b.get(path); r.status != 200 {
					t.Errorf("%s searched %q and could not open %s: %d %s", email, words, path, r.status, r.raw)
				}
			}
			results += len(open)
		}
	}
	if results < 60 {
		t.Errorf("only %d results were opened: the searches no longer prove much", results)
	}

	// Each permission finds its own kind.
	member := a.signedInAs(t, "member@example.com")
	// Alex is in Acme, where this role shows no members, and in no other team of the member's.
	if got := member.search("alex").all(); got != "" {
		t.Errorf("without the members' permission: %q", got)
	}
	if got := member.search("acme").all(); got != "team Acme; numbered invoice of Acme" {
		t.Errorf("an invoice reader: %q", got)
	}
	peopleReader := a.signedInAs(t, "outsider@example.com")
	if got := peopleReader.search("jordan").all(); got != "person Jordan Lee" {
		t.Errorf("a people reader: %q", got)
	}
	if got := peopleReader.search("acme").all(); got != "" {
		t.Errorf("a people reader and another's team: %q", got)
	}

	// Leaving a team, or being suspended in it, ends what is found through it.
	owner.want(200, owner.post(at(a.team, "/members/", a.member.String(), "/suspend"), nil))
	if got := member.search("acme").all(); got != "" {
		t.Errorf("suspended: %q", got)
	}
}

func TestSearchLeavesOutWhatIsSwitchedOffOrDeleted(t *testing.T) {
	needs(t, "search")
	a := withAcme(t)
	admin := billedBoth(t, a)
	owner := a.signedInAs(t, "owner@example.com")
	root := a.signedInAs(t, "superadmin@example.com")

	if has("billing") {
		root.switchFeature("billing", false)
		for _, b := range []*browser{admin, owner} {
			if f := b.search("acme"); len(f.Invoices) != 0 || len(f.Teams) != 1 {
				t.Errorf("with billing off: %s", f.all())
			}
		}
		root.switchFeature("billing", true)
	}

	a.exec(t, `UPDATE teams SET deleted_at = now() WHERE id = $1`, a.globex)
	a.exec(t, `UPDATE users SET deleted_at = now() WHERE email = 'member@example.com'`)
	f := admin.search("globex")
	if len(f.Teams) != 0 {
		t.Errorf("a deleted team: %s", f.all())
	}
	for _, b := range []*browser{admin, owner} {
		if f := b.search("jordan"); len(f.People) != 0 {
			t.Errorf("a deleted account: %s", f.all())
		}
	}

	// At most five of a kind, those beginning with the words first.
	if got := admin.search("example.com").People; len(got) != 5 {
		t.Errorf("%d people", len(got))
	}
	names := []string{}
	for _, p := range admin.search("al").People {
		names = append(names, p.Name)
	}
	if len(names) < 2 || !slices.Equal(names[:2], []string{"Alex Foster", "Alina Reyes"}) {
		t.Errorf("order: %q", names)
	}
}

func TestSearchIsLimited(t *testing.T) {
	needs(t, "search")
	a := withAcme(t)
	owner := a.signedInAs(t, "owner@example.com")
	for range 120 {
		owner.search("acme")
	}
	r := owner.want(429, owner.get("/api/v1/search?q=acme"))
	if r.header.Get("Retry-After") == "" {
		t.Error("no Retry-After")
	}
}
