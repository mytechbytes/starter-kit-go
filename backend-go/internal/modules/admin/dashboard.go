package admin

// The figures of the dashboard. Each part is given to those who may see what it counts, and is null for others.

import (
	"context"
	"math"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards the dashboard and its parts.
const (
	ReadDashboard rbac.Permission = "platform:dashboard.dashboard.read"
	ReadTeams     rbac.Permission = "platform:teams.team.read"
	RestoreTeams  rbac.Permission = "platform:teams.team.restore"
	ReadAudit     rbac.Permission = "platform:audit.log.read"
)

// How the parts the application depends on are doing.
const (
	Healthy  = "ok"
	Degraded = "degraded"
	Down     = "down"
)

// HealthItem is one thing the application depends on.
type HealthItem struct {
	Name   string `json:"name"`
	Status string `json:"status"`
	// Detail says what is wrong, in general words.
	Detail string `json:"detail"`
}

// Monitor looks at what the application depends on.
type Monitor interface {
	Health(context.Context) []HealthItem
}

// DayCount is a day with a count.
type DayCount struct {
	Date  string `json:"date"`
	Value int    `json:"value"`
}

// Comparison is a day's count beside that of the same day of the period before.
type Comparison struct {
	Date     string `json:"date"`
	Current  int    `json:"current"`
	Previous int    `json:"previous"`
}

// Growth is how a total moved over the period.
type Growth struct {
	// Total at each day's end.
	Trend []int `json:"trend"`
	// Change is how many more or fewer were added than in the period before, in percent.
	Change float64 `json:"change"`
}

// Overview is the whole dashboard.
type Overview struct {
	Days   int
	Counts Counts
	Users  Growth
	Teams  Growth
	// Registrations compares new accounts day by day.
	Registrations []Comparison
	SignIns       struct {
		Total  int
		Change float64
		Days   []DayCount
	}
	// Figures are the modules' parts, by key: nil where there is nothing to show, or nothing the caller may see.
	Figures map[string]any
	// These are nil for someone who may not see them.
	Recent   []Person
	Activity []Entry
	Largest  []TeamSize
	Health   []HealthItem
}

// Figure is a module's part of the overview.
type Figure struct {
	// Key names it in the answer.
	Key string
	// Needs is what one must hold to see it.
	Needs rbac.Permission
	// Read returns it, or nil where there is nothing to show, as while the module is switched off.
	Read func(context.Context) (any, error)
}

// Dashboard builds the overview.
type Dashboard struct {
	Reader Reader
	Access interface {
		PlatformPermissions(context.Context, uuid.UUID) ([]rbac.Permission, error)
	}
	Monitor Monitor
	// Figures are the modules' parts.
	Figures []Figure
	// Now is the clock; time.Now if nil.
	Now func() time.Time
}

// Periods are the spans the dashboard offers, in days.
var Periods = map[string]int{"7d": 7, "30d": 30, "90d": 90}

// quiet are actions too common to be worth showing as recent activity.
var quiet = []string{"session.started", "sessions.ended"}

func change(now, before int) float64 {
	if before == 0 {
		if now == 0 {
			return 0
		}
		return 100
	}
	return math.Round(float64(now-before)/float64(before)*1000) / 10
}

// spread lays counts over the days from a first one, with zero where there is none.
func spread(counts []Day, first time.Time, days int) []int {
	out := make([]int, days)
	for _, c := range counts {
		if i := int(c.Day.Sub(first).Hours() / 24); i >= 0 && i < days {
			out[i] = c.Count
		}
	}
	return out
}

func sum(values []int) (total int) {
	for _, v := range values {
		total += v
	}
	return total
}

// growth turns what was added each day, over two periods, into totals and a change.
func growth(total int, twice []int) Growth {
	days := len(twice) / 2
	current := twice[days:]
	g := Growth{Trend: make([]int, days), Change: change(sum(current), sum(twice[:days]))}
	running := total - sum(current)
	for i, added := range current {
		running += added
		g.Trend[i] = running
	}
	return g
}

// Overview returns the figures of the last so many days.
func (d *Dashboard) Overview(ctx context.Context, days int) (Overview, error) {
	who, ok := principal.From(ctx)
	if !ok {
		return Overview{}, httpx.Unauthorized()
	}
	held, err := d.Access.PlatformPermissions(ctx, who.UserID)
	if err != nil {
		return Overview{}, err
	}
	may := rbac.NewSet(held)
	now := time.Now
	if d.Now != nil {
		now = d.Now
	}
	y, m, day := now().UTC().Date()
	today := time.Date(y, m, day, 0, 0, 0, 0, time.UTC)
	since := today.AddDate(0, 0, 1-days)
	before := since.AddDate(0, 0, -days)

	out := Overview{Days: days}
	if out.Counts, err = d.Reader.Counts(ctx, since); err != nil {
		return out, err
	}
	registered, err := d.Reader.NewUsers(ctx, before)
	if err != nil {
		return out, err
	}
	made, err := d.Reader.NewTeams(ctx, before)
	if err != nil {
		return out, err
	}
	signIns, err := d.Reader.SignIns(ctx, before)
	if err != nil {
		return out, err
	}
	newUsers, newTeams, entered := spread(registered, before, 2*days), spread(made, before, 2*days), spread(signIns, before, 2*days)
	out.Users, out.Teams = growth(out.Counts.Users, newUsers), growth(out.Counts.Teams, newTeams)
	for i := range days {
		date := since.AddDate(0, 0, i).Format(time.DateOnly)
		out.Registrations = append(out.Registrations, Comparison{Date: date, Current: newUsers[days+i], Previous: newUsers[i]})
		out.SignIns.Days = append(out.SignIns.Days, DayCount{Date: date, Value: entered[days+i]})
	}
	out.SignIns.Total = sum(entered[days:])
	out.SignIns.Change = change(out.SignIns.Total, sum(entered[:days]))

	out.Figures = map[string]any{}
	for _, figure := range d.Figures {
		out.Figures[figure.Key] = nil
		if may.Has(figure.Needs) {
			if out.Figures[figure.Key], err = figure.Read(ctx); err != nil {
				return out, err
			}
		}
	}
	page := func(size int, sort string) database.Paging {
		return database.Paging{Sort: sort, Descending: true, Limit: size}
	}
	if may.Has(ReadUsers) {
		if out.Recent, _, err = d.Reader.People(ctx, PeopleQuery{Paging: page(5, "createdAt")}); err != nil {
			return out, err
		}
		if out.Recent == nil {
			out.Recent = []Person{}
		}
	}
	if may.Has(ReadAudit) {
		if out.Activity, _, err = d.Reader.Entries(ctx, AuditQuery{Paging: page(8, "at"), Without: quiet}); err != nil {
			return out, err
		}
		if out.Activity == nil {
			out.Activity = []Entry{}
		}
	}
	if may.Has(ReadTeams) {
		if out.Largest, err = d.Reader.LargestTeams(ctx, 5); err != nil {
			return out, err
		}
		if out.Largest == nil {
			out.Largest = []TeamSize{}
		}
	}
	out.Health = d.Monitor.Health(ctx)
	return out, nil
}
