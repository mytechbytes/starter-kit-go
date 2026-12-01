// The lists are written here rather than generated: their order and filters vary with the request. Every value goes as
// a parameter, and every name that goes into the text comes from a fixed table.
package postgres

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/teams"
)

// where collects the conditions of a query and the values they compare with.
type where struct {
	conditions []string
	values     []any
}

// value adds a value and returns its place in the text.
func (w *where) value(v any) string {
	w.values = append(w.values, v)
	return "$" + strconv.Itoa(len(w.values))
}

func (w *where) add(condition string) { w.conditions = append(w.conditions, condition) }

// search matches the words as typed: the characters that mean something to LIKE are taken literally.
func (w *where) search(text string, columns ...string) {
	if text == "" {
		return
	}
	pattern := w.value("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(text) + "%")
	parts := make([]string, len(columns))
	for i, column := range columns {
		parts[i] = column + " ILIKE " + pattern
	}
	w.add("(" + strings.Join(parts, " OR ") + ")")
}

func (w *where) String() string {
	if len(w.conditions) == 0 {
		return ""
	}
	return " WHERE " + strings.Join(w.conditions, " AND ")
}

// page reads one page of rows and how many there are in all. The query ends before ORDER BY; sorts maps the names a
// caller may ask for to expressions.
func page[T any](ctx context.Context, r *Repository, query string, w *where, sorts map[string]string, sort string,
	descending bool, limit, offset int, scan func(pgx.CollectableRow) (T, error)) ([]T, int, error) {
	conn := r.db.Conn(ctx)
	var total int
	if err := conn.QueryRow(ctx, "SELECT count(*) FROM ("+query+w.String()+") AS counted", w.values...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order, ok := sorts[sort]
	if !ok {
		order = sorts[""]
	}
	if descending {
		order += " DESC"
	}
	text := query + w.String() + " ORDER BY " + order + " NULLS LAST, id LIMIT " + w.value(limit) + " OFFSET " + w.value(offset)
	rows, err := conn.Query(ctx, text, w.values...)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, scan)
	return out, total, err
}

// Summaries implements teams.Repository.
func (r *Repository) Summaries(ctx context.Context, userID uuid.UUID, q teams.SummaryQuery) ([]teams.Summary, int, error) {
	w := &where{}
	user := w.value(userID)
	query := `SELECT * FROM (
		SELECT t.id, t.name, t.slug, t.description, t.owner_user_id, t.is_personal, t.logo_file_id, t.archived_at,
		       t.created_at, t.settings, m.id AS member_id, m.joined_at, mr.role_id, COALESCE(ro.name, '') AS role_name,
		       COALESCE(op.display_name, '') AS owner_name,
		       (SELECT count(*) FROM team_members c JOIN users cu ON cu.id = c.user_id
		        WHERE c.team_id = t.id AND c.status = 'active' AND cu.deleted_at IS NULL) AS members
		FROM team_members m
		JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
		LEFT JOIN team_member_roles mr ON mr.member_id = m.id
		LEFT JOIN roles ro ON ro.id = mr.role_id
		LEFT JOIN user_profiles op ON op.user_id = t.owner_user_id
		WHERE m.user_id = ` + user + ` AND m.status = 'active'
	) AS mine`
	if q.TeamID != nil {
		w.add("id = " + w.value(*q.TeamID))
	}
	w.search(q.Search, "name", "COALESCE(description, '')")
	switch q.Status {
	case "active":
		w.add("archived_at IS NULL")
	case "archived":
		w.add("archived_at IS NOT NULL")
	}
	sorts := map[string]string{"": "lower(name)", "name": "lower(name)", "createdAt": "created_at"}
	return page(ctx, r, query, w, sorts, q.Sort, q.Descending, q.Limit, q.Offset, func(row pgx.CollectableRow) (teams.Summary, error) {
		var (
			s   teams.Summary
			raw GetTeamRow
		)
		if err := row.Scan(&raw.ID, &raw.Name, &raw.Slug, &raw.Description, &raw.OwnerUserID, &raw.IsPersonal, &raw.LogoFileID,
			&raw.ArchivedAt, &raw.CreatedAt, &raw.Settings, &s.MemberID, &s.JoinedAt, &s.RoleID, &s.RoleName, &s.OwnerName,
			&s.Members); err != nil {
			return s, err
		}
		var err error
		s.Team, err = team(raw)
		return s, err
	})
}

// People implements teams.Repository.
func (r *Repository) People(ctx context.Context, teamID uuid.UUID, q teams.PeopleQuery) ([]teams.Person, int, error) {
	w := &where{}
	id := w.value(teamID)
	query := `SELECT * FROM (
		SELECT m.id, false AS invitation, m.user_id, p.display_name AS name, u.email, p.avatar_file_id, m.status,
		       mr.role_id, COALESCE(ro.name, '') AS role_name, t.owner_user_id = m.user_id AS is_owner, m.joined_at,
		       NULL::timestamptz AS expires_at, m.suspended_at, m.removed_at, COALESCE(a.display_name, '') AS added_by,
		       u.last_active_at
		FROM team_members m
		JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
		JOIN users u ON u.id = m.user_id AND u.deleted_at IS NULL
		JOIN user_profiles p ON p.user_id = u.id
		LEFT JOIN team_member_roles mr ON mr.member_id = m.id
		LEFT JOIN roles ro ON ro.id = mr.role_id
		LEFT JOIN user_profiles a ON a.user_id = m.added_by
		WHERE m.team_id = ` + id + `
		UNION ALL
		SELECT i.id, true, NULL, '', i.email, NULL, CASE WHEN i.expires_at <= now() THEN 'expired' ELSE 'invited' END,
		       i.role_id, COALESCE(ro.name, ''), false, NULL, i.expires_at, NULL, NULL, COALESCE(a.display_name, ''), NULL
		FROM team_invitations i
		JOIN teams t ON t.id = i.team_id AND t.deleted_at IS NULL
		LEFT JOIN roles ro ON ro.id = i.role_id
		LEFT JOIN user_profiles a ON a.user_id = i.invited_by
		WHERE i.team_id = ` + id + ` AND i.status = 'pending'
	) AS people`
	if q.MemberID != nil {
		// A membership is asked for by its own id; an invitation is never one.
		w.add("id = " + w.value(*q.MemberID))
		w.add("NOT invitation")
	} else if q.Status == "" {
		w.add("status <> 'removed'")
	} else {
		w.add("status = " + w.value(q.Status))
	}
	if q.RoleID != nil {
		w.add("role_id = " + w.value(*q.RoleID))
	}
	// An invitation has no name, so its address stands for one.
	w.search(q.Search, "name", "COALESCE(email, '')")
	const name = "lower(COALESCE(NULLIF(name, ''), email))"
	sorts := map[string]string{"": name, "name": name, "role": "lower(role_name)", "status": "status", "joinedAt": "joined_at"}
	return page(ctx, r, query, w, sorts, q.Sort, q.Descending, q.Limit, q.Offset, func(row pgx.CollectableRow) (teams.Person, error) {
		var p teams.Person
		err := row.Scan(&p.ID, &p.Invitation, &p.UserID, &p.Name, &p.Email, &p.AvatarID, &p.Status, &p.RoleID, &p.RoleName,
			&p.IsOwner, &p.JoinedAt, &p.ExpiresAt, &p.SuspendedAt, &p.RemovedAt, &p.AddedBy, &p.LastActiveAt)
		return p, err
	})
}

// Invitations implements teams.Repository.
func (r *Repository) Invitations(ctx context.Context, teamID uuid.UUID, q teams.PeopleQuery) ([]teams.InvitationDetail, int, error) {
	w := &where{}
	id := w.value(teamID)
	query := `SELECT * FROM (
		SELECT i.id, i.team_id, i.email, i.role_id, i.status, i.invited_by, i.expires_at, i.sent_count, i.last_sent_at,
		       i.created_at, COALESCE(ro.name, '') AS role_name, COALESCE(a.display_name, '') AS invited_name,
		       i.responded_at,
		       CASE WHEN i.status = 'pending' AND i.expires_at <= now() THEN 'expired' ELSE i.status END AS standing
		FROM team_invitations i
		JOIN teams t ON t.id = i.team_id AND t.deleted_at IS NULL
		LEFT JOIN roles ro ON ro.id = i.role_id
		LEFT JOIN user_profiles a ON a.user_id = i.invited_by
		WHERE i.team_id = ` + id + `
	) AS invitations`
	if q.InvitationID != nil {
		w.add("id = " + w.value(*q.InvitationID))
	}
	if q.Status != "" {
		w.add("standing = " + w.value(q.Status))
	}
	if q.RoleID != nil {
		w.add("role_id = " + w.value(*q.RoleID))
	}
	w.search(q.Search, "email")
	sorts := map[string]string{"": "created_at", "createdAt": "created_at", "email": "email", "expiresAt": "expires_at", "status": "standing"}
	return page(ctx, r, query, w, sorts, q.Sort, q.Descending, q.Limit, q.Offset, func(row pgx.CollectableRow) (teams.InvitationDetail, error) {
		var (
			d        teams.InvitationDetail
			raw      GetInvitationRow
			standing string
		)
		if err := row.Scan(&raw.ID, &raw.TeamID, &raw.Email, &raw.RoleID, &raw.Status, &raw.InvitedBy, &raw.ExpiresAt, &raw.SentCount,
			&raw.LastSentAt, &raw.CreatedAt, &d.RoleName, &d.InvitedName, &d.RespondedAt, &standing); err != nil {
			return d, err
		}
		d.Invitation = invitation(raw)
		return d, nil
	})
}
