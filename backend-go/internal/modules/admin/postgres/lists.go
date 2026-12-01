package postgres

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/admin"
	"starterkit/internal/modules/users"
	"starterkit/internal/platform/database"
)

const peopleRows = `SELECT * FROM (
	SELECT u.id, u.email, u.email_verified_at, u.phone, u.status, u.last_active_at, u.created_at,
	       p.first_name, p.last_name, p.display_name, p.designation, p.avatar_file_id,
	       r.id AS role_id, COALESCE(r.name, '') AS role_name
	FROM users u
	JOIN user_profiles p ON p.user_id = u.id
	LEFT JOIN user_roles ur ON ur.user_id = u.id
	LEFT JOIN roles r ON r.id = ur.role_id
	WHERE u.deleted_at IS NULL
) AS people`

// People implements admin.Reader.
func (r *Repository) People(ctx context.Context, q admin.PeopleQuery) ([]admin.Person, int, error) {
	w := &database.Where{}
	if q.Status != "" {
		w.Add("status = " + w.Value(q.Status))
	}
	if q.RoleID != nil {
		w.Add("role_id = " + w.Value(*q.RoleID))
	}
	w.Search(q.Search, "display_name", "COALESCE(email, '')", "COALESCE(phone, '')")
	return database.QueryPage(ctx, r.db.Conn(ctx), peopleRows, w, map[string]string{
		"": "lower(display_name)", "name": "lower(display_name)", "email": "lower(email)", "roleName": "lower(role_name)",
		"status": "status", "lastActiveAt": "last_active_at", "createdAt": "created_at",
	}, q.Paging, func(row pgx.CollectableRow) (admin.Person, error) {
		var p admin.Person
		var status string
		err := row.Scan(&p.ID, &p.Email, &p.EmailVerifiedAt, &p.Phone, &status, &p.LastActiveAt, &p.CreatedAt, &p.FirstName,
			&p.LastName, &p.DisplayName, &p.Designation, &p.AvatarID, &p.RoleID, &p.RoleName)
		p.Status = users.Status(status)
		return p, err
	})
}

// A target is named from the table of its kind. A deleted team or account keeps its row, so most can still be named.
const entryQuery = `SELECT * FROM (
	SELECT a.id, a.created_at, a.category, a.action, a.actor_user_id, COALESCE(actor.display_name, '') AS actor_name,
	       COALESCE(au.email, '') AS actor_email, a.target_type, a.target_id,
	       COALESCE(CASE a.target_type
	           WHEN 'user' THEN (SELECT display_name FROM user_profiles WHERE user_id = a.target_id)
	           WHEN 'team' THEN (SELECT name FROM teams WHERE id = a.target_id)
	           WHEN 'role' THEN (SELECT name FROM roles WHERE id = a.target_id)
	           /*modules*/
	       END, '') AS target_name,
	       a.team_id, COALESCE(t.name, '') AS team_name, COALESCE(host(a.ip), '') AS ip, COALESCE(a.user_agent, '') AS user_agent,
	       a.metadata
	FROM audit_logs a
	LEFT JOIN users au ON au.id = a.actor_user_id
	LEFT JOIN user_profiles actor ON actor.user_id = a.actor_user_id
	LEFT JOIN teams t ON t.id = a.team_id
) AS entries`

// Entries implements admin.Reader.
func (r *Repository) Entries(ctx context.Context, q admin.AuditQuery) ([]admin.Entry, int, error) {
	w := &database.Where{}
	if q.Category != "" {
		w.Add("category = " + w.Value(q.Category))
	}
	if q.ActorID != nil {
		w.Add("actor_user_id = " + w.Value(*q.ActorID))
	}
	if q.TeamID != nil {
		w.Add("team_id = " + w.Value(*q.TeamID))
	}
	if q.UserID != nil {
		id := w.Value(*q.UserID)
		w.Add("(actor_user_id = " + id + " OR (target_type = 'user' AND target_id = " + id + "))")
	}
	if !q.From.IsZero() {
		w.Add("created_at >= " + w.Value(q.From))
	}
	if !q.Before.IsZero() {
		w.Add("created_at < " + w.Value(q.Before))
	}
	if len(q.Without) > 0 {
		w.Add("action <> ALL(" + w.Value(q.Without) + ")")
	}
	w.Search(q.Search, "action", "actor_name", "actor_email", "target_name", "team_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), r.entryRows, w, map[string]string{"": "created_at", "at": "created_at"}, q.Paging,
		func(row pgx.CollectableRow) (admin.Entry, error) {
			var e admin.Entry
			var email string
			err := row.Scan(&e.ID, &e.At, &e.Category, &e.Action, &e.ActorID, &e.ActorName, &email, &e.TargetType, &e.TargetID,
				&e.TargetName, &e.TeamID, &e.TeamName, &e.IP, &e.UserAgent, &e.Metadata)
			return e, err
		})
}

// Memberships implements admin.Reader.
func (r *Repository) Memberships(ctx context.Context, userID uuid.UUID) ([]admin.Membership, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT m.id, t.id, t.name, COALESCE(ro.name, ''), m.status, t.owner_user_id = m.user_id, t.is_personal, m.joined_at,
		       t.archived_at
		FROM team_members m
		JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
		LEFT JOIN team_member_roles mr ON mr.member_id = m.id
		LEFT JOIN roles ro ON ro.id = mr.role_id
		WHERE m.user_id = $1 AND m.status <> 'removed'
		ORDER BY t.is_personal DESC, lower(t.name), t.id`, userID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (admin.Membership, error) {
		var m admin.Membership
		err := row.Scan(&m.MemberID, &m.TeamID, &m.TeamName, &m.RoleName, &m.Status, &m.IsOwner, &m.IsPersonal, &m.JoinedAt, &m.ArchivedAt)
		return m, err
	})
}

const teamQuery = `SELECT * FROM (
	SELECT t.id, t.name, COALESCE(t.description, '') AS description, t.owner_user_id, COALESCE(o.display_name, '') AS owner_name,
	       COALESCE(u.email, '') AS owner_email,
	       (SELECT count(*) FROM team_members m WHERE m.team_id = t.id AND m.status = 'active') AS members,
	       t.is_personal, /*plan*/ AS plan_name, t.archived_at, t.created_at
	FROM teams t
	LEFT JOIN users u ON u.id = t.owner_user_id
	LEFT JOIN user_profiles o ON o.user_id = t.owner_user_id
	WHERE t.deleted_at IS NULL
) AS teams`

// Teams implements admin.Reader.
func (r *Repository) Teams(ctx context.Context, q admin.TeamQuery) ([]admin.Team, int, error) {
	w := &database.Where{}
	if q.ID != nil {
		w.Add("id = " + w.Value(*q.ID))
	}
	switch q.Status {
	case "active":
		w.Add("archived_at IS NULL")
	case "archived":
		w.Add("archived_at IS NOT NULL")
	}
	w.Search(q.Search, "name", "owner_name", "owner_email")
	return database.QueryPage(ctx, r.db.Conn(ctx), r.teamRows, w, map[string]string{
		"": "lower(name)", "name": "lower(name)", "members": "members", "createdAt": "created_at",
	}, q.Paging, func(row pgx.CollectableRow) (admin.Team, error) {
		var t admin.Team
		err := row.Scan(&t.ID, &t.Name, &t.Description, &t.OwnerID, &t.OwnerName, &t.OwnerEmail, &t.Members, &t.IsPersonal,
			&t.PlanName, &t.ArchivedAt, &t.CreatedAt)
		return t, err
	})
}

// Holders implements admin.Reader: who has a platform role, or if team is true the memberships of teams.
func (r *Repository) Holders(ctx context.Context, team bool, q admin.HolderQuery) ([]admin.Holder, int, error) {
	w := &database.Where{}
	query := `SELECT * FROM (
		SELECT u.id, u.id AS user_id, p.display_name AS name, u.email, u.status, NULL::uuid AS team_id, '' AS team_name,
		       NULL::uuid AS member_id, ur.role_id
		FROM user_roles ur
		JOIN users u ON u.id = ur.user_id AND u.deleted_at IS NULL
		JOIN user_profiles p ON p.user_id = u.id
	) AS holders`
	if team {
		query = `SELECT * FROM (
			SELECT m.id, u.id AS user_id, p.display_name AS name, u.email, m.status, t.id AS team_id, t.name AS team_name,
			       m.id AS member_id, mr.role_id
			FROM team_members m
			JOIN teams t ON t.id = m.team_id AND t.deleted_at IS NULL
			JOIN users u ON u.id = m.user_id AND u.deleted_at IS NULL
			JOIN user_profiles p ON p.user_id = u.id
			LEFT JOIN team_member_roles mr ON mr.member_id = m.id
			WHERE m.status <> 'removed'
		) AS holders`
	}
	if q.RoleID != nil {
		w.Add("role_id = " + w.Value(*q.RoleID))
	}
	if q.TeamID != nil {
		w.Add("team_id = " + w.Value(*q.TeamID))
	}
	w.Search(q.Search, "name", "COALESCE(email, '')", "team_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), query, w, map[string]string{
		"": "lower(name)", "name": "lower(name)", "team": "lower(team_name)",
	}, q.Paging, func(row pgx.CollectableRow) (admin.Holder, error) {
		var h admin.Holder
		var id uuid.UUID
		var role *uuid.UUID
		err := row.Scan(&id, &h.UserID, &h.Name, &h.Email, &h.Status, &h.TeamID, &h.TeamName, &h.MemberID, &role)
		return h, err
	})
}

// Registration implements admin.Reader.
func (r *Repository) Registration(ctx context.Context, userID uuid.UUID) (admin.Registration, error) {
	var out admin.Registration
	err := r.db.Conn(ctx).QueryRow(ctx, `
		SELECT u.email_verified_at, u.phone_verified_at,
		       COALESCE(adder.display_name, ''), i.created_at, CASE WHEN i.accepted_at IS NULL AND i.revoked_at IS NULL THEN i.expires_at END,
		       i.accepted_at
		FROM users u
		LEFT JOIN LATERAL (
			SELECT invited_by, created_at, expires_at, accepted_at, revoked_at FROM user_invitations
			WHERE user_id = u.id ORDER BY created_at DESC, id DESC LIMIT 1
		) i ON true
		LEFT JOIN user_profiles adder ON adder.user_id = i.invited_by
		WHERE u.id = $1`, userID).Scan(&out.EmailVerifiedAt, &out.PhoneVerifiedAt, &out.AddedBy, &out.InvitedAt,
		&out.InvitationExpiresAt, &out.AcceptedAt)
	if err != nil {
		return out, err
	}
	err = r.db.Conn(ctx).QueryRow(ctx, `
		SELECT method, created_at FROM login_history WHERE user_id = $1 AND success ORDER BY created_at, id LIMIT 1`,
		userID).Scan(&out.FirstMethod, &out.FirstSignInAt)
	if errors.Is(err, pgx.ErrNoRows) {
		err = nil
	}
	return out, err
}

// Counts implements admin.Reader.
func (r *Repository) Counts(ctx context.Context, since time.Time) (admin.Counts, error) {
	var c admin.Counts
	err := r.db.Conn(ctx).QueryRow(ctx, `
		SELECT (SELECT count(*) FROM users WHERE deleted_at IS NULL),
		       (SELECT count(*) FROM users WHERE deleted_at IS NULL AND status = 'active' AND last_active_at >= $1),
		       (SELECT count(*) FROM teams WHERE deleted_at IS NULL AND NOT is_personal),
		       (SELECT count(*) FROM team_invitations i JOIN teams t ON t.id = i.team_id AND t.deleted_at IS NULL
		        WHERE i.status = 'pending' AND i.expires_at > now())
		     + (SELECT count(*) FROM user_invitations i JOIN users u ON u.id = i.user_id AND u.deleted_at IS NULL
		        WHERE i.accepted_at IS NULL AND i.revoked_at IS NULL AND i.expires_at > now())`,
		since).Scan(&c.Users, &c.Active, &c.Teams, &c.Invitations)
	return c, err
}

// days counts rows by the UTC day of a column. The table and condition are fixed text from the program.
func (r *Repository) days(ctx context.Context, from string, since time.Time) ([]admin.Day, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT (created_at AT TIME ZONE 'UTC')::date AS day, count(*) FROM `+from+` AND created_at >= $1 GROUP BY day ORDER BY day`, since)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (admin.Day, error) {
		var d admin.Day
		err := row.Scan(&d.Day, &d.Count)
		return d, err
	})
}

// NewUsers implements admin.Reader.
func (r *Repository) NewUsers(ctx context.Context, since time.Time) ([]admin.Day, error) {
	return r.days(ctx, "users WHERE deleted_at IS NULL", since)
}

// NewTeams implements admin.Reader.
func (r *Repository) NewTeams(ctx context.Context, since time.Time) ([]admin.Day, error) {
	return r.days(ctx, "teams WHERE deleted_at IS NULL AND NOT is_personal", since)
}

// SignIns implements admin.Reader.
func (r *Repository) SignIns(ctx context.Context, since time.Time) ([]admin.Day, error) {
	return r.days(ctx, "login_history WHERE success", since)
}

// LargestTeams implements admin.Reader.
func (r *Repository) LargestTeams(ctx context.Context, limit int) ([]admin.TeamSize, error) {
	rows, err := r.db.Conn(ctx).Query(ctx, `
		SELECT t.id, t.name, count(m.id) AS members
		FROM teams t
		JOIN team_members m ON m.team_id = t.id AND m.status = 'active'
		WHERE t.deleted_at IS NULL AND NOT t.is_personal
		GROUP BY t.id, t.name
		ORDER BY members DESC, lower(t.name), t.id
		LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (admin.TeamSize, error) {
		var t admin.TeamSize
		err := row.Scan(&t.ID, &t.Name, &t.Members)
		return t, err
	})
}

// Delivery implements admin.Reader.
func (r *Repository) Delivery(ctx context.Context) (admin.Delivery, error) {
	var d admin.Delivery
	err := r.db.Conn(ctx).QueryRow(ctx, `
		SELECT count(*) FILTER (WHERE status IN ('pending', 'sending') AND next_attempt_at < now() - interval '5 minutes'),
		       count(*) FILTER (WHERE status = 'failed' AND updated_at > now() - interval '1 day')
		FROM notification_deliveries
		WHERE status IN ('pending', 'sending', 'failed')`).Scan(&d.Waiting, &d.Failed)
	return d, err
}

const deletedRows = `SELECT * FROM (
	SELECT u.id, p.display_name, u.email, u.phone, COALESCE(r.name, '') AS role_name, u.status, u.deleted_at
	FROM users u
	JOIN user_profiles p ON p.user_id = u.id
	LEFT JOIN user_roles ur ON ur.user_id = u.id
	LEFT JOIN roles r ON r.id = ur.role_id
	WHERE u.deleted_at IS NOT NULL AND u.erased_at IS NULL
) AS deleted`

// DeletedPeople implements admin.Reader.
func (r *Repository) DeletedPeople(ctx context.Context, q admin.DeletedQuery) ([]admin.DeletedPerson, int, error) {
	w := &database.Where{}
	w.Search(q.Search, "display_name", "COALESCE(email, '')", "COALESCE(phone, '')")
	return database.QueryPage(ctx, r.db.Conn(ctx), deletedRows, w, map[string]string{
		"": "deleted_at", "deletedAt": "deleted_at", "name": "lower(display_name)",
	}, q.Paging, func(row pgx.CollectableRow) (admin.DeletedPerson, error) {
		var p admin.DeletedPerson
		err := row.Scan(&p.ID, &p.Name, &p.Email, &p.Phone, &p.RoleName, &p.Status, &p.DeletedAt)
		return p, err
	})
}

const deletedTeamRows = `SELECT * FROM (
	SELECT t.id, t.name, COALESCE(p.display_name, '') AS owner_name,
	       (SELECT count(*) FROM team_members m JOIN users mu ON mu.id = m.user_id AND mu.deleted_at IS NULL
	        WHERE m.team_id = t.id AND m.status <> 'removed') AS members,
	       t.deleted_at, u.deleted_at IS NULL AS restorable
	FROM teams t
	JOIN users u ON u.id = t.owner_user_id
	LEFT JOIN user_profiles p ON p.user_id = t.owner_user_id
	WHERE t.deleted_at IS NOT NULL AND NOT t.is_personal
) AS deleted_teams`

// DeletedTeams implements admin.Reader.
func (r *Repository) DeletedTeams(ctx context.Context, q admin.DeletedQuery) ([]admin.DeletedTeam, int, error) {
	w := &database.Where{}
	w.Search(q.Search, "name", "owner_name")
	return database.QueryPage(ctx, r.db.Conn(ctx), deletedTeamRows, w, map[string]string{
		"": "deleted_at", "deletedAt": "deleted_at", "name": "lower(name)",
	}, q.Paging, func(row pgx.CollectableRow) (admin.DeletedTeam, error) {
		var t admin.DeletedTeam
		err := row.Scan(&t.ID, &t.Name, &t.OwnerName, &t.Members, &t.DeletedAt, &t.Restorable)
		return t, err
	})
}

const deliveryRows = `SELECT * FROM (
	SELECT d.id, d.created_at, d.channel, d.destination, d.event_type, COALESCE(p.display_name, '') AS user_name, d.user_id,
	       d.status, d.attempts, COALESCE(d.last_error, '') AS last_error, d.sent_at
	FROM notification_deliveries d
	LEFT JOIN user_profiles p ON p.user_id = d.user_id
) AS deliveries`

// Deliveries implements admin.Reader.
func (r *Repository) Deliveries(ctx context.Context, q admin.DeliveryQuery) ([]admin.SentMessage, int, error) {
	w := &database.Where{}
	if q.Status != "" {
		w.Add("status = " + w.Value(q.Status))
	}
	if q.Channel != "" {
		w.Add("channel = " + w.Value(q.Channel))
	}
	w.Search(q.Search, "destination", "user_name", "event_type")
	return database.QueryPage(ctx, r.db.Conn(ctx), deliveryRows, w, map[string]string{"": "created_at", "createdAt": "created_at"}, q.Paging,
		func(row pgx.CollectableRow) (admin.SentMessage, error) {
			var m admin.SentMessage
			err := row.Scan(&m.ID, &m.CreatedAt, &m.Channel, &m.Destination, &m.Event, &m.UserName, &m.UserID, &m.Status,
				&m.Attempts, &m.LastError, &m.SentAt)
			return m, err
		})
}
