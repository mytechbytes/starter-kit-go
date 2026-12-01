// What a team's plan lets it have. A limit stops adding: it never takes away what a team has already, so lowering one
// leaves members, keys and the rest as they are.

package billing

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
)

// What a plan can limit.
const (
	// LimitMembers counts members, suspended ones included, and open invitations.
	LimitMembers = "members"
	// LimitAPIKeys counts keys that still work.
	LimitAPIKeys  = "apiKeys"
	LimitWebhooks = "webhooks"
	// LimitRoles counts the team's own roles, not those every team shares.
	LimitRoles = "roles"
	// LimitStorage is the megabytes the team's own files may take.
	LimitStorage = "storageMb"
	// LimitRequests counts the requests the team's API keys make in a calendar month, by UTC.
	LimitRequests = "apiRequests"
)

// megabyte is the unit storage is limited in.
const megabyte = 1 << 20

// Limited lists what can be limited, in the order screens show it.
var Limited = []string{LimitMembers, LimitAPIKeys, LimitWebhooks, LimitRoles, LimitStorage, LimitRequests}

// MaxLimit is the highest limit that can be set, save for those below; leave one out for none.
const MaxLimit = 100_000

// highest are the limits that count what comes in larger numbers.
var highest = map[string]int{LimitStorage: 1_000_000, LimitRequests: 1_000_000_000}

// Limits says how many of each a team may have. What is not named is not limited.
type Limits map[string]int

// noRoom is said when a limit is reached.
var noRoom = map[string]string{
	LimitMembers:  "This team's plan has no room for another member.",
	LimitAPIKeys:  "This team's plan has no room for another API key.",
	LimitWebhooks: "This team's plan has no room for another webhook.",
	LimitRoles:    "This team's plan has no room for another role.",
	LimitStorage:  "This team's plan has no room for a file of this size.",
	LimitRequests: "This team's plan has no API requests left this month.",
}

// checkLimits says what is wrong with limits, naming each field under prefix.
func checkLimits(limits Limits, prefix string, problems map[string]string) {
	for name, most := range limits {
		switch {
		case noRoom[name] == "":
			problems[prefix] = "There is no such limit."
		case name == LimitMembers && most < 1:
			// Its owner is one.
			problems[prefix+"."+name] = "Enter 1 or more."
		case most < 0 || most > top(name):
			problems[prefix+"."+name] = "Enter a number from 0 to " + grouped(top(name)) + "."
		}
	}
}

func top(name string) int {
	if most, ok := highest[name]; ok {
		return most
	}
	return MaxLimit
}

// grouped writes a whole number with its thousands apart.
func grouped(n int) string {
	text := strconv.Itoa(n)
	for i := len(text) - 3; i > 0; i -= 3 {
		text = text[:i] + "," + text[i:]
	}
	return text
}

// TeamLimits returns what limits a team now: those of the plan it is on, or those for teams on none. While billing is
// switched off nothing is limited.
func (s *Service) TeamLimits(ctx context.Context, teamID uuid.UUID) (Limits, error) {
	if s.o.Features != nil {
		on, err := s.o.Features.Enabled(ctx, Flag)
		if err != nil || !on {
			return Limits{}, err
		}
	}
	running, err := s.o.Repository.RunningSubscription(ctx, teamID)
	if errors.Is(err, ErrNotFound) {
		free := Limits{}
		return free, s.o.Repository.Setting(ctx, keyFreeLimits, &free)
	}
	if err != nil {
		return nil, err
	}
	// The plan as it is now: raising its limits helps those on it at once.
	plan, err := s.o.Repository.Plan(ctx, running.PlanID)
	return plan.Limits, err
}

// Room refuses one more of something to a team that has as many as its plan allows. `have` is how many it has. Ask in
// the transaction that adds, with the team held.
func (s *Service) Room(ctx context.Context, teamID uuid.UUID, what string, have int) error {
	limits, err := s.TeamLimits(ctx, teamID)
	if err != nil {
		return err
	}
	if most, limited := limits[what]; limited && have >= most {
		return httpx.Conflict(noRoom[what])
	}
	return nil
}

// Counts says how many of each a team has.
type Counts interface {
	Count(ctx context.Context, teamID uuid.UUID) (map[string]int, error)
}

// Usage is how much of something a team has, and may have.
type Usage struct {
	What string
	Used int
	// Limit is nil where there is none.
	Limit *int
}

// Used returns a team's usage of everything that can be limited.
func (s *Service) Used(ctx context.Context, teamID uuid.UUID) ([]Usage, error) {
	if s.o.Counts == nil {
		return []Usage{}, nil
	}
	limits, err := s.TeamLimits(ctx, teamID)
	if err != nil {
		return nil, err
	}
	counts, err := s.o.Counts.Count(ctx, teamID)
	if err != nil {
		return nil, err
	}
	requests, err := s.o.Repository.Requests(ctx, teamID, month(s.today()))
	if err != nil {
		return nil, err
	}
	counts[LimitRequests] = int(requests)
	out := make([]Usage, len(Limited))
	for i, what := range Limited {
		out[i] = Usage{What: what, Used: counts[what]}
		if most, limited := limits[what]; limited {
			out[i].Limit = &most
		}
	}
	return out, nil
}

// StorageRoom refuses a file that would take a team's files past what its plan allows: bytes is what they would come
// to. Ask in the transaction that adds, with the team held.
func (s *Service) StorageRoom(ctx context.Context, teamID uuid.UUID, bytes int64) error {
	limits, err := s.TeamLimits(ctx, teamID)
	if err != nil {
		return err
	}
	if most, limited := limits[LimitStorage]; limited && bytes > int64(most)*megabyte {
		return httpx.Conflict(noRoom[LimitStorage])
	}
	return nil
}

// Megabytes is how many megabytes bytes take, a part of one counting as one.
func Megabytes(bytes int64) int { return int((bytes + megabyte - 1) / megabyte) }

// month is the first day of a day's month.
func month(day time.Time) time.Time {
	return time.Date(day.Year(), day.Month(), 1, 0, 0, 0, 0, time.UTC)
}

// CountRequest counts a request made with a team's API key, and refuses it where the team's plan has none left this
// month. A refused request is not counted. While billing is switched off nothing is counted.
func (s *Service) CountRequest(ctx context.Context, teamID uuid.UUID) error {
	if s.o.Features != nil {
		on, err := s.o.Features.Enabled(ctx, Flag)
		if err != nil || !on {
			return err
		}
	}
	limits, err := s.TeamLimits(ctx, teamID)
	if err != nil {
		return err
	}
	var most *int
	if n, limited := limits[LimitRequests]; limited {
		most = &n
	}
	counted, err := s.o.Repository.AddRequest(ctx, teamID, month(s.today()), most)
	if err != nil || counted {
		return err
	}
	refusal := httpx.New(http.StatusTooManyRequests, httpx.CodePlanLimit, noRoom[LimitRequests])
	refusal.RetryAfter = month(s.today()).AddDate(0, 1, 0).Sub(s.now())
	return refusal
}

// PlanOf says which plan a team is on, if any: none while billing is switched off.
func (s *Service) PlanOf(ctx context.Context, teamID uuid.UUID) (uuid.UUID, bool, error) {
	if s.o.Features != nil {
		on, err := s.o.Features.Enabled(ctx, Flag)
		if err != nil || !on {
			return uuid.Nil, false, err
		}
	}
	running, err := s.Running(ctx, teamID)
	if err != nil || running == nil {
		return uuid.Nil, false, err
	}
	return running.PlanID, true, nil
}
