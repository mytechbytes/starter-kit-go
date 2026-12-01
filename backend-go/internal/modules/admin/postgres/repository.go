package postgres

import (
	"context"
	"maps"
	"slices"
	"strings"

	"github.com/google/uuid"

	"starterkit/internal/platform/database"
)

// Repository keeps settings in PostgreSQL, and reads what administrators look at.
type Repository struct {
	db *database.DB
	// The lists of the audit log and of teams, with what modules put in them.
	entryRows, teamRows string
}

// NewRepository returns a Repository. Until Show is called its lists name nothing a module keeps.
func NewRepository(db *database.DB) *Repository {
	r := &Repository{db: db}
	r.Show(nil, "")
	return r
}

// Show adds what modules keep to the lists: how the audit log names a target of each of their types, and the query that
// gives the name of a team's plan ("" where no module keeps plans). Both are queries written in the program, as
// module.Module describes them. Call it before the lists are read.
func (r *Repository) Show(targetNames map[string]string, teamPlan string) {
	var named strings.Builder
	for _, kind := range slices.Sorted(maps.Keys(targetNames)) {
		named.WriteString("\n\tWHEN '" + kind + "' THEN (" + targetNames[kind] + ")")
	}
	r.entryRows = strings.Replace(entryQuery, "/*modules*/", named.String(), 1)
	plan := "''::text"
	if teamPlan != "" {
		plan = "COALESCE((" + teamPlan + "), '')"
	}
	r.teamRows = strings.Replace(teamQuery, "/*plan*/", plan, 1)
}

// Get implements admin.Repository.
func (r *Repository) Get(ctx context.Context, key string) ([]byte, error) {
	return New(r.db.Conn(ctx)).GetSetting(ctx, key)
}

// Set implements admin.Repository.
func (r *Repository) Set(ctx context.Context, key string, value []byte, by uuid.UUID) error {
	return New(r.db.Conn(ctx)).SetSetting(ctx, SetSettingParams{Key: key, Value: value, UpdatedBy: by})
}
