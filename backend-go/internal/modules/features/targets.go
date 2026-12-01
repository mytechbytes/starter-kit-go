// Targets: a flag that was added can be on for some teams only, those named, those on a plan named, and a share of all
// teams. The features built into the program are for everyone or nobody.

package features

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
)

// MaxTargets is how many teams, or plans, a flag can name.
const MaxTargets = 100

// Audience is who a flag is on for. Unless Targeted, that is everyone.
type Audience struct {
	Targeted bool
	Plans    []uuid.UUID
	Teams    []uuid.UUID
	// Percent is the share of all teams that have it besides those named. A team that has it keeps it as the share
	// grows.
	Percent int
}

// TeamPlans says which plans there are, and which one a team is on, if any.
type TeamPlans interface {
	PlanOf(ctx context.Context, teamID uuid.UUID) (uuid.UUID, bool, error)
	// Choices lists the plans a flag can name.
	Choices(context.Context) ([]Choice, error)
}

// Choice is a plan or a team that can be named.
type Choice struct {
	ID   uuid.UUID
	Name string
}

// SetPlans tells the flags how to find a team's plan. Without it, no team is on any.
func (s *Service) SetPlans(plans TeamPlans) { s.plans = plans }

// bucket places a team, for one flag, somewhere from 0 to 99. Each flag has its own order, so that the same teams are
// not always first.
func bucket(key string, teamID uuid.UUID) int {
	sum := sha256.Sum256(append([]byte(key+"\x00"), teamID[:]...))
	return int(binary.BigEndian.Uint32(sum[:4]) % 100)
}

func (s *Service) includes(ctx context.Context, flag Flag, teamID uuid.UUID) (bool, error) {
	switch {
	case !flag.Enabled:
		return false, nil
	case !flag.Targeted, slices.Contains(flag.Teams, teamID), bucket(flag.Key, teamID) < flag.Percent:
		return true, nil
	case len(flag.Plans) == 0 || s.plans == nil:
		return false, nil
	}
	plan, on, err := s.plans.PlanOf(ctx, teamID)
	return on && slices.Contains(flag.Plans, plan), err
}

// EnabledFor reports whether a feature is on for a team.
func (s *Service) EnabledFor(ctx context.Context, key string, teamID uuid.UUID) (bool, error) {
	all, err := s.All(ctx)
	if err != nil {
		return false, err
	}
	i := slices.IndexFunc(all, func(f Flag) bool { return f.Key == key })
	if i < 0 {
		return false, nil
	}
	return s.includes(ctx, all[i], teamID)
}

// ForTeam says of every feature whether it is on for a team.
func (s *Service) ForTeam(ctx context.Context, teamID uuid.UUID) (map[string]bool, error) {
	all, err := s.All(ctx)
	if err != nil {
		return nil, err
	}
	out := make(map[string]bool, len(all))
	for _, flag := range all {
		if out[flag.Key], err = s.includes(ctx, flag, teamID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Choices lists the plans, and the teams whose names hold the words, that a flag can name.
func (s *Service) Choices(ctx context.Context, words string) (plans, teams []Choice, err error) {
	words = strings.TrimSpace(words)
	if utf8.RuneCountInString(words) > 100 {
		words = string([]rune(words)[:100])
	}
	if teams, err = s.repository.Teams(ctx, words); err != nil || s.plans == nil {
		return nil, teams, err
	}
	plans, err = s.plans.Choices(ctx)
	return plans, teams, err
}

func checkAudience(a *Audience, problems map[string]string) {
	unique := func(ids []uuid.UUID) []uuid.UUID {
		out := []uuid.UUID{}
		for _, id := range ids {
			if !slices.Contains(out, id) {
				out = append(out, id)
			}
		}
		return out
	}
	a.Plans, a.Teams = unique(a.Plans), unique(a.Teams)
	if len(a.Plans) > MaxTargets || len(a.Teams) > MaxTargets {
		problems["audience"] = "Name at most 100 plans and 100 teams."
	}
	if a.Percent < 0 || a.Percent > 100 {
		problems["audience.percent"] = "Choose from 0 to 100 percent."
	}
	if !a.Targeted {
		a.Plans, a.Teams, a.Percent = []uuid.UUID{}, []uuid.UUID{}, 0
	}
}

func (a Audience) equal(b Audience) bool {
	return a.Targeted == b.Targeted && a.Percent == b.Percent && slices.Equal(a.Plans, b.Plans) && slices.Equal(a.Teams, b.Teams)
}
