package admin

// What administrators look at, read across the modules' tables in one place. Nothing here changes anything.

import (
	"context"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
)

// Person is an account in a list, with the platform role it holds.
type Person struct {
	users.Account
	RoleID   *uuid.UUID
	RoleName string
}

// PeopleQuery says which accounts, and in what order. Empty values do not narrow the list.
type PeopleQuery struct {
	database.Paging
	Search string
	Status string
	RoleID *uuid.UUID
}

// Entry is a recorded action as the audit log shows it.
type Entry struct {
	ID       uuid.UUID
	At       time.Time
	Category string
	Action   string
	// ActorID is nil for what the program did itself.
	ActorID    *uuid.UUID
	ActorName  string
	TargetType string
	TargetID   *uuid.UUID
	// TargetName is the person, team or role acted on, if it can still be named.
	TargetName string
	TeamID     *uuid.UUID
	TeamName   string
	IP         string
	UserAgent  string
	Metadata   []byte
}

// AuditQuery says which entries.
type AuditQuery struct {
	database.Paging
	Search   string
	Category string
	ActorID  *uuid.UUID
	TeamID   *uuid.UUID
	// UserID keeps to what a person did and what was done to their account.
	UserID *uuid.UUID
	// From and Before bound the time; zero values do not.
	From, Before time.Time
	// Without leaves out actions that say little, such as every sign-in.
	Without []string
}

// Membership is a person's place in a team.
type Membership struct {
	MemberID   uuid.UUID
	TeamID     uuid.UUID
	TeamName   string
	RoleName   string
	Status     string
	IsOwner    bool
	IsPersonal bool
	JoinedAt   *time.Time
	ArchivedAt *time.Time
}

// Team is a team as administrators list it.
type Team struct {
	ID          uuid.UUID
	Name        string
	Description string
	OwnerID     uuid.UUID
	OwnerName   string
	OwnerEmail  string
	Members     int
	IsPersonal  bool
	PlanName    string
	ArchivedAt  *time.Time
	CreatedAt   time.Time
}

// TeamQuery says which teams.
type TeamQuery struct {
	database.Paging
	Search string
	// Status is "", "active" or "archived".
	Status string
	// ID asks for one team.
	ID *uuid.UUID
}

// Holder is someone who has a role: for a team role, in one team.
type Holder struct {
	UserID   uuid.UUID
	Name     string
	Email    *string
	Status   string
	TeamID   *uuid.UUID
	TeamName string
	// MemberID is the membership, for a team role.
	MemberID *uuid.UUID
}

// HolderQuery says whose.
type HolderQuery struct {
	database.Paging
	Search string
	// RoleID keeps to those who have a role; TeamID to those in a team.
	RoleID *uuid.UUID
	TeamID *uuid.UUID
}

// Registration is how an account came to be.
type Registration struct {
	// AddedBy names the administrator who made the account, if one did.
	AddedBy             string
	InvitedAt           *time.Time
	InvitationExpiresAt *time.Time
	AcceptedAt          *time.Time
	// FirstMethod is how its person first signed in; empty if they never have.
	FirstMethod     string
	FirstSignInAt   *time.Time
	EmailVerifiedAt *time.Time
	PhoneVerifiedAt *time.Time
}

// Day is a count for one calendar day, in UTC.
type Day struct {
	Day   time.Time
	Count int
}

// Counts are the dashboard's figures.
type Counts struct {
	Users int
	// Active is how many have used the application since the period began.
	Active int
	// Teams leaves out personal ones.
	Teams int
	// Invitations are those waiting to be answered, to teams and to the application.
	Invitations int
}

// TeamSize is a team with how many are in it.
type TeamSize struct {
	ID      uuid.UUID
	Name    string
	Members int
}

// Delivery says how sending messages is going.
type Delivery struct {
	// Waiting have been due for more than five minutes; Failed were given up in the last day.
	Waiting, Failed int
}

// Reader reads what administrators look at.
type Reader interface {
	People(context.Context, PeopleQuery) ([]Person, int, error)
	Entries(context.Context, AuditQuery) ([]Entry, int, error)
	Memberships(ctx context.Context, userID uuid.UUID) ([]Membership, error)
	Teams(context.Context, TeamQuery) ([]Team, int, error)
	Holders(ctx context.Context, team bool, query HolderQuery) ([]Holder, int, error)
	Registration(ctx context.Context, userID uuid.UUID) (Registration, error)

	DeletedPeople(context.Context, DeletedQuery) ([]DeletedPerson, int, error)
	DeletedTeams(context.Context, DeletedQuery) ([]DeletedTeam, int, error)
	Deliveries(context.Context, DeliveryQuery) ([]SentMessage, int, error)

	Counts(ctx context.Context, since time.Time) (Counts, error)
	// NewUsers and SignIns count by day from a day on. UsersBefore and TeamsBefore count those already there.
	NewUsers(ctx context.Context, since time.Time) ([]Day, error)
	NewTeams(ctx context.Context, since time.Time) ([]Day, error)
	SignIns(ctx context.Context, since time.Time) ([]Day, error)
	LargestTeams(ctx context.Context, limit int) ([]TeamSize, error)
	Delivery(context.Context) (Delivery, error)
}

// DeletedPerson is an account that was deleted and not yet erased.
type DeletedPerson struct {
	ID           uuid.UUID
	Name         string
	Email, Phone *string
	RoleName     string
	Status       string
	DeletedAt    time.Time
}

// DeletedTeam is a team that was deleted and can perhaps be brought back. A person's own team goes with their account
// and is not one.
type DeletedTeam struct {
	ID        uuid.UUID
	Name      string
	OwnerName string
	// Members is how many would come back with it.
	Members   int
	DeletedAt time.Time
	// Restorable is false while the owner's account is deleted.
	Restorable bool
}

// DeletedQuery says which deleted accounts or teams.
type DeletedQuery struct {
	database.Paging
	Search string
}

// SentMessage is an email or text message the application sent or means to send. What it said is not kept readable.
type SentMessage struct {
	ID          uuid.UUID
	CreatedAt   time.Time
	Channel     string
	Destination string
	Event       string
	// UserName is empty for a message to someone without an account.
	UserName  string
	UserID    *uuid.UUID
	Status    string
	Attempts  int
	LastError string
	SentAt    *time.Time
}

// DeliveryQuery says which messages.
type DeliveryQuery struct {
	database.Paging
	Search  string
	Status  string
	Channel string
}
