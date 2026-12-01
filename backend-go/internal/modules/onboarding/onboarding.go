// Package onboarding says what is left to do after joining: a short list for a person, and one for a team. Each step is
// done when the thing itself is done, worked out when asked; only putting a list away is kept.
package onboarding

import (
	"context"
	"slices"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/teams"
)

// The steps. The screens say each in words.
const (
	CompleteProfile = "profile"
	ProtectAccount  = "protect"
	JoinTeam        = "team"
	DescribeTeam    = "describe"
	AddLogo         = "logo"
	InvitePeople    = "invite"
)

// Step is one thing to do.
type Step struct {
	Key  string
	Done bool
}

// Checklist is the steps that concern the one asking, and whether they have put the list away.
type Checklist struct {
	Steps     []Step
	Dismissed bool
}

// Dismissal is a list put away: one's own where TeamID is nil.
type Dismissal struct {
	TeamID *uuid.UUID
	At     time.Time
}

// TeamFacts is what a team's steps are judged by.
type TeamFacts struct {
	Personal, Archived       bool
	Described, HasLogo       bool
	HasOthers, HasInvitation bool
}

// Repository keeps what was put away, and looks at teams.
type Repository interface {
	// Dismissed asks about one list; Dismissals returns every list a person put away.
	Dismissed(ctx context.Context, userID uuid.UUID, teamID *uuid.UUID) (bool, error)
	Dismissals(ctx context.Context, userID uuid.UUID) ([]Dismissal, error)
	Dismiss(ctx context.Context, userID uuid.UUID, teamID *uuid.UUID) error
	// InSharedTeam reports whether the person is an active member of a team that is not their personal one.
	InSharedTeam(ctx context.Context, userID uuid.UUID) (bool, error)
	Team(ctx context.Context, teamID uuid.UUID) (TeamFacts, error)
}

// Person answers what a person's own steps are judged by.
type Person interface {
	ProfileComplete(ctx context.Context, userID uuid.UUID) (bool, error)
	// Protected reports whether signing in takes more than a password or a code: two-step verification, or a passkey.
	Protected(ctx context.Context, userID uuid.UUID) (bool, error)
	MayCreateTeams(ctx context.Context, userID uuid.UUID) (bool, error)
}

// Service works the lists out.
type Service struct {
	Repository Repository
	Person     Person
}

// Mine is a person's own list.
func (s *Service) Mine(ctx context.Context, userID uuid.UUID) (Checklist, error) {
	var list Checklist
	complete, err := s.Person.ProfileComplete(ctx, userID)
	if err != nil {
		return list, err
	}
	protected, err := s.Person.Protected(ctx, userID)
	if err != nil {
		return list, err
	}
	list.Steps = []Step{{CompleteProfile, complete}, {ProtectAccount, protected}}
	// A team is suggested to those who are in one, or can make one: nobody else can act on it.
	inTeam, err := s.Repository.InSharedTeam(ctx, userID)
	if err != nil {
		return list, err
	}
	may := inTeam
	if !may {
		if may, err = s.Person.MayCreateTeams(ctx, userID); err != nil {
			return list, err
		}
	}
	if may {
		list.Steps = append(list.Steps, Step{JoinTeam, inTeam})
	}
	list.Dismissed, err = s.Repository.Dismissed(ctx, userID, nil)
	return list, err
}

// Team is a team's list as one member sees it: the steps their permissions let them take. A personal or archived team
// has none.
func (s *Service) Team(ctx context.Context, userID, teamID uuid.UUID, held rbac.Set) (Checklist, error) {
	list := Checklist{Steps: []Step{}}
	facts, err := s.Repository.Team(ctx, teamID)
	if err != nil || facts.Personal || facts.Archived {
		return list, err
	}
	if held.Has(teams.UpdateTeam) {
		list.Steps = append(list.Steps, Step{DescribeTeam, facts.Described}, Step{AddLogo, facts.HasLogo})
	}
	if slices.ContainsFunc([]rbac.Permission{teams.InviteMembers, teams.AddMembers}, held.Has) {
		list.Steps = append(list.Steps, Step{InvitePeople, facts.HasOthers || facts.HasInvitation})
	}
	list.Dismissed, err = s.Repository.Dismissed(ctx, userID, &teamID)
	return list, err
}

// Dismiss puts a list away for one person: their own where teamID is nil. Doing it again changes nothing.
func (s *Service) Dismiss(ctx context.Context, userID uuid.UUID, teamID *uuid.UUID) error {
	return s.Repository.Dismiss(ctx, userID, teamID)
}

// Dismissals lists what a person put away, for a copy of their data.
func (s *Service) Dismissals(ctx context.Context, userID uuid.UUID) ([]Dismissal, error) {
	return s.Repository.Dismissals(ctx, userID)
}
