package rbac

import (
	"slices"
	"testing"
)

func TestReachIsAboutThePlatformAlone(t *testing.T) {
	mine := NewSet([]Permission{"platform:users.user.read", "platform:users.user.update"})
	for name, c := range map[string]struct {
		theirs []Permission
		want   bool
	}{
		"nothing":                           {nil, true},
		"less":                              {[]Permission{"platform:users.user.read"}, true},
		"the same":                          {[]Permission{"platform:users.user.read", "platform:users.user.update"}, true},
		"more":                              {[]Permission{"platform:users.user.read", "platform:users.user.delete"}, false},
		"their own things give no power":    {[]Permission{"own:profile.profile.update"}, true},
		"nor do team permissions of theirs": {[]Permission{"team:teams.team.delete"}, true},
	} {
		if got := mine.Reaches(c.theirs); got != c.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}

func TestCoveringAsksForEveryOne(t *testing.T) {
	mine := NewSet([]Permission{"team:teams.team.read", "team:members.member.read"})
	if !mine.Covers([]Permission{"team:members.member.read"}) || mine.Covers([]Permission{"team:members.member.read", "team:teams.team.delete"}) {
		t.Error("covers wrongly")
	}
}

// A role is given what its permissions are no use without, and never anything that changes more.
func TestChosenPermissionsAreCompleted(t *testing.T) {
	for name, c := range map[string]struct{ chosen, want []Permission }{
		"nothing still sees the team": {nil, []Permission{viewTeam}},
		"inviting needs to see members and roles": {
			[]Permission{"team:members.member.invite"},
			[]Permission{ReadTeamRoles, "team:members.member.invite", viewMembers, viewTeam},
		},
		"removing needs to see members": {
			[]Permission{"team:members.member.remove"},
			[]Permission{"team:members.member.remove", viewMembers, viewTeam},
		},
		"editing roles needs to see them": {
			[]Permission{"team:authorization.role.update"},
			[]Permission{ReadTeamRoles, "team:authorization.role.update", viewTeam},
		},
	} {
		got := completed(c.chosen)
		slices.Sort(c.want)
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: %v, want %v", name, got, c.want)
		}
	}
}
