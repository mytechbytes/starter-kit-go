// Package postgres looks up what a search asks for.
package postgres

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/search"
	"starterkit/internal/platform/database"
)

// Repository implements search.Repository.
type Repository struct{ db *database.DB }

// NewRepository returns a Repository.
func NewRepository(db *database.DB) *Repository { return &Repository{db: db} }

// People implements search.Repository.
func (r *Repository) People(ctx context.Context, words string, most int) ([]search.Person, error) {
	const query = `SELECT * FROM (
		SELECT u.id, p.display_name AS name, COALESCE(u.email, '') AS email, COALESCE(u.phone, '') AS phone
		FROM users u
		JOIN user_profiles p ON p.user_id = u.id
		WHERE u.deleted_at IS NULL
	) AS people`
	return database.Find(ctx, r.db, query, &database.Where{}, words, "name", most, func(row pgx.CollectableRow) (search.Person, error) {
		var p search.Person
		return p, row.Scan(&p.ID, &p.Name, &p.Email, &p.Phone)
	}, "name", "email", "phone")
}

// Members implements search.Repository. A person in several of the teams is returned once, with the first of them by
// name. Telephone numbers are not searched: a team's list of members does not show them.
func (r *Repository) Members(ctx context.Context, words string, teams []uuid.UUID, most int) ([]search.Person, error) {
	w := &database.Where{}
	in := w.Value(teams)
	// The words are matched before one membership of each person is kept, in the rows around.
	query := `SELECT * FROM (
		SELECT DISTINCT ON (u.id) u.id, p.display_name AS name, COALESCE(u.email, '') AS email, t.id AS team_id,
		       m.id AS member_id, t.name AS team_name
		FROM team_members m
		JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
		JOIN users u ON u.id = m.user_id AND u.deleted_at IS NULL
		JOIN user_profiles p ON p.user_id = u.id
		WHERE m.team_id = ANY(` + in + `) AND m.status <> 'removed'
		ORDER BY u.id, t.is_personal, lower(t.name), t.id
	) AS people`
	return database.Find(ctx, r.db, query, w, words, "name", most, func(row pgx.CollectableRow) (search.Person, error) {
		var p search.Person
		return p, row.Scan(&p.ID, &p.Name, &p.Email, &p.TeamID, &p.MemberID, &p.TeamName)
	}, "name", "email")
}

const teamRows = `SELECT * FROM (
	SELECT t.id, t.name, COALESCE(o.display_name, '') AS owner_name, COALESCE(u.email, '') AS owner_email, t.is_personal,
	       t.archived_at IS NOT NULL AS archived
	FROM teams t
	LEFT JOIN users u ON u.id = t.owner_user_id
	LEFT JOIN user_profiles o ON o.user_id = t.owner_user_id
	WHERE t.deleted_at IS NULL
) AS teams`

func scanTeam(row pgx.CollectableRow) (search.Team, error) {
	var t search.Team
	var email string
	return t, row.Scan(&t.ID, &t.Name, &t.OwnerName, &email, &t.Personal, &t.Archived)
}

// Teams implements search.Repository: by name or owner, as the administrators' list of teams.
func (r *Repository) Teams(ctx context.Context, words string, most int) ([]search.Team, error) {
	return database.Find(ctx, r.db, teamRows, &database.Where{}, words, "name", most, scanTeam, "name", "owner_name", "owner_email")
}

// TeamsAmong implements search.Repository: by name, as one's own list of teams.
func (r *Repository) TeamsAmong(ctx context.Context, words string, teams []uuid.UUID, most int) ([]search.Team, error) {
	w := &database.Where{}
	w.Add("id = ANY(" + w.Value(teams) + ")")
	return database.Find(ctx, r.db, teamRows, w, words, "name", most, scanTeam, "name")
}
