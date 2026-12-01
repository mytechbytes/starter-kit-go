package webhooks

import (
	"maps"
	"slices"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/shared/programs"
)

// Event is something that happens in a team that another system can be told of. Its name is that of the audit log's
// action.
type Event struct {
	Name string
	// Needs is what a person must be able to see in the team to have it sent somewhere.
	Needs rbac.Permission
}

const (
	seeTeam    rbac.Permission = "team:teams.team.read"
	seeMembers rbac.Permission = "team:members.member.read"
)

// Ping is sent when someone tries a webhook out. It needs no choosing.
const Ping = "webhook.ping"

// teamEvents is every event of a team itself, in the order screens show them. Adding one here is all it takes for it
// to be offered: it is sent when that action is recorded for a team.
var teamEvents = []Event{
	{"team.updated", seeTeam},
	{"team.archived", seeTeam},
	{"team.restored", seeTeam},
	{"team.ownership_transferred", seeMembers},
	{"team.member_added", seeMembers},
	{"team.member_role_changed", seeMembers},
	{"team.member_suspended", seeMembers},
	{"team.member_reactivated", seeMembers},
	{"team.member_removed", seeMembers},
	{"team.member_left", seeMembers},
	{"team.member_invited", seeMembers},
	{"team.invitation_accepted", seeMembers},
	{"team.invitation_rejected", seeMembers},
	{"team.invitation_cancelled", seeMembers},
}

// teamDetails are the details of a team's records that are passed on. Nothing else is: a record may hold names, reasons
// and other things people wrote, which a receiver can ask the API for if it may.
var teamDetails = []string{"roleId", "from", "byAdministrator"}

// Events returns every event: a team's own, then those the application's other parts offer.
func Events(more programs.Offered) []Event {
	out := slices.Clone(teamEvents)
	for _, e := range more.Events {
		out = append(out, Event{Name: e.Name, Needs: rbac.Permission(e.Needs)})
	}
	return out
}

func (s *Service) events() []Event { return Events(s.Offered) }

func (s *Service) eventNamed(name string) (Event, bool) {
	all := s.events()
	i := slices.IndexFunc(all, func(e Event) bool { return e.Name == name })
	if i < 0 {
		return Event{}, false
	}
	return all[i], true
}

func (s *Service) passedOn(metadata map[string]any) map[string]any {
	out := maps.Clone(metadata)
	if out == nil {
		out = map[string]any{}
	}
	maps.DeleteFunc(out, func(name string, _ any) bool {
		return !slices.Contains(teamDetails, name) && !slices.Contains(s.Offered.Details, name)
	})
	return out
}
