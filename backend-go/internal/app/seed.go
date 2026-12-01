package app

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"starterkit/internal/module"
	"starterkit/internal/modules/teams"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
	"starterkit/internal/shared/principal"
)

// SampleUser is an account made for trying the application.
type SampleUser struct {
	Email, FirstName, LastName, JobTitle string
	PlatformRole                         string // a built-in role's key
}

// SampleTeam is a team made for trying the application.
type SampleTeam struct {
	Name, Description, Owner string
	// Members maps an email to a built-in team role's key.
	Members map[string]string
}

// SampleUsers cover each built-in role.
var SampleUsers = []SampleUser{
	{"superadmin@example.com", "Sam", "Taylor", "Platform lead", "super_admin"},
	{"admin@example.com", "Priya", "Menon", "Operations", "administrator"},
	{"owner@example.com", "Alex", "Foster", "Product manager", "user"},
	{"teamadmin@example.com", "Alina", "Reyes", "Engineering lead", "user"},
	{"member@example.com", "Jordan", "Lee", "Developer", "user"},
	{"outsider@example.com", "Chris", "Okafor", "Designer", "user"},
}

// SampleTeams are two, so that what one team's members can see of the other can be tried.
var SampleTeams = []SampleTeam{
	{Name: "Acme", Description: "The sample team.", Owner: "owner@example.com", Members: map[string]string{
		"teamadmin@example.com": "team_admin",
		"member@example.com":    "member",
	}},
	{Name: "Globex", Description: "A second team, apart from the first.", Owner: "outsider@example.com"},
}

// Seed adds the sample accounts and teams that are missing, all of them or none. Existing ones are left as they are.
// It returns the addresses of the accounts it made. Never run it on a real installation: the password is shared.
func Seed(ctx context.Context, db *database.DB, m Modules, password string) ([]string, error) {
	var made []string
	err := db.InTx(ctx, func(ctx context.Context) error {
		ids := make(map[string]uuid.UUID, len(SampleUsers))
		for _, sample := range SampleUsers {
			id, created, err := seedUser(ctx, m, sample, password)
			if err != nil {
				return fmt.Errorf("sample user %s: %w", sample.Email, err)
			}
			ids[sample.Email] = id
			if created {
				made = append(made, sample.Email)
			}
		}
		for _, sample := range SampleTeams {
			if err := seedTeam(ctx, m, sample, ids); err != nil {
				return fmt.Errorf("sample team %s: %w", sample.Name, err)
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return made, nil
}

func seedUser(ctx context.Context, m Modules, sample SampleUser, password string) (uuid.UUID, bool, error) {
	existing, err := m.Users.FindByEmail(ctx, sample.Email)
	if err == nil {
		return existing.ID, false, nil
	}
	if !errors.Is(err, users.ErrNotFound) {
		return uuid.Nil, false, err
	}
	account, err := m.Users.Create(ctx, users.NewAccount{
		Email: sample.Email, EmailVerified: true, Status: users.Active,
		FirstName: sample.FirstName, LastName: sample.LastName, Designation: sample.JobTitle,
	})
	if err != nil {
		return uuid.Nil, false, err
	}
	if err := m.Passwords.Set(ctx, account.ID, password); err != nil {
		return uuid.Nil, false, err
	}
	role, err := m.Authorizer.RoleByKey(ctx, sample.PlatformRole)
	if err != nil {
		return uuid.Nil, false, err
	}
	if err := m.Authorizer.AssignPlatformRole(ctx, account.ID, role.ID, nil); err != nil {
		return uuid.Nil, false, err
	}
	_, err = m.Teams.Create(ctx, teams.NewTeam{Name: account.DisplayName + "'s team", OwnerID: account.ID, IsPersonal: true})
	return account.ID, true, err
}

func seedTeam(ctx context.Context, m Modules, sample SampleTeam, ids map[string]uuid.UUID) error {
	owner := ids[sample.Owner]
	team, err := m.Teams.FindByOwnerAndName(ctx, owner, sample.Name)
	if errors.Is(err, teams.ErrNotFound) {
		team, err = m.Teams.Create(ctx, teams.NewTeam{Name: sample.Name, Description: sample.Description, OwnerID: owner})
	}
	if err != nil {
		return err
	}
	for email, key := range sample.Members {
		// A membership of any standing is left as it is.
		exists, err := m.Teams.HasMembership(ctx, team.ID, ids[email])
		if err != nil {
			return err
		}
		if exists {
			continue
		}
		role, err := m.Authorizer.RoleByKey(ctx, key)
		if err != nil {
			return err
		}
		if err := m.Teams.AddMember(ctx, team.ID, ids[email], role.ID, &owner); err != nil {
			return err
		}
	}
	return nil
}

// SeedModules adds each module's sample records, hung on the first sample user and team. Run it after Seed. Running it
// again does nothing twice.
func SeedModules(ctx context.Context, db *database.DB, m Modules) error {
	admin, err := m.Users.FindByEmail(ctx, SampleUsers[0].Email)
	if err != nil {
		return err
	}
	owner, err := m.Users.FindByEmail(ctx, SampleTeams[0].Owner)
	if err != nil {
		return err
	}
	team, err := m.Teams.FindByOwnerAndName(ctx, owner.ID, SampleTeams[0].Name)
	if errors.Is(err, teams.ErrNotFound) {
		return nil // renamed or deleted since: there is nobody to hang them on
	}
	if err != nil {
		return err
	}
	ctx = principal.With(ctx, principal.Principal{UserID: admin.ID})
	sample := module.Sample{DB: db, Administrator: admin.ID, Team: team.ID, TeamInUse: team.ArchivedAt == nil}
	for _, part := range m.Added {
		if part.Sample == nil {
			continue
		}
		if err := part.Sample(ctx, sample); err != nil {
			return err
		}
	}
	return nil
}
