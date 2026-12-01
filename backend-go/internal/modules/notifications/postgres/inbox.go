package postgres

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"starterkit/internal/modules/notifications"
)

// Inbox stores notifications and choices in PostgreSQL.
type Inbox struct{ *Repository }

// Insert implements notifications.Inbox.
func (r Inbox) Insert(ctx context.Context, n notifications.Notification) error {
	return r.queries(ctx).InsertNotification(ctx, InsertNotificationParams{
		ID: n.ID, UserID: n.UserID, TeamID: n.TeamID, Category: string(n.Category), EventType: string(n.Event),
		Title: n.Title, Body: n.Body, Link: n.Link,
	})
}

// List implements notifications.Inbox. The query is written here as its filters vary; every value goes as a parameter.
func (r Inbox) List(ctx context.Context, userID uuid.UUID, q notifications.Query) ([]notifications.Notification, int, error) {
	conditions := []string{"user_id = $1", "deleted_at IS NULL"}
	values := []any{userID}
	value := func(v any) string {
		values = append(values, v)
		return "$" + strconv.Itoa(len(values))
	}
	switch q.Status {
	case "":
		conditions = append(conditions, "archived_at IS NULL")
	case "unread":
		conditions = append(conditions, "archived_at IS NULL", "read_at IS NULL")
	case "read":
		conditions = append(conditions, "archived_at IS NULL", "read_at IS NOT NULL")
	case "archived":
		conditions = append(conditions, "archived_at IS NOT NULL")
	case "all":
	default:
		return nil, 0, fmt.Errorf("unknown status %q", q.Status)
	}
	if q.Category != "" {
		conditions = append(conditions, "category = "+value(q.Category))
	}
	if q.Search != "" {
		pattern := value("%" + strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(q.Search) + "%")
		conditions = append(conditions, "(title ILIKE "+pattern+" OR body ILIKE "+pattern+")")
	}
	from := " FROM notifications WHERE " + strings.Join(conditions, " AND ")
	conn := r.db.Conn(ctx)
	var total int
	if err := conn.QueryRow(ctx, "SELECT count(*)"+from, values...).Scan(&total); err != nil {
		return nil, 0, err
	}
	order := " ORDER BY created_at, id"
	if q.Descending {
		order = " ORDER BY created_at DESC, id DESC"
	}
	rows, err := conn.Query(ctx, "SELECT id, user_id, team_id, category, event_type, title, body, link, read_at, archived_at, created_at"+
		from+order+" LIMIT "+value(q.Limit)+" OFFSET "+value(q.Offset), values...)
	if err != nil {
		return nil, 0, err
	}
	out, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (notifications.Notification, error) {
		var n notifications.Notification
		err := row.Scan(&n.ID, &n.UserID, &n.TeamID, &n.Category, &n.Event, &n.Title, &n.Body, &n.Link, &n.ReadAt, &n.ArchivedAt, &n.CreatedAt)
		return n, err
	})
	return out, total, err
}

// Unread implements notifications.Inbox.
func (r Inbox) Unread(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := r.queries(ctx).CountUnread(ctx, userID)
	return int(n), err
}

var errUnknownChange = errors.New("unknown change")

// Change implements notifications.Inbox.
func (r Inbox) Change(ctx context.Context, userID uuid.UUID, change notifications.Change, ids []uuid.UUID) (int, error) {
	q := r.queries(ctx)
	var n int64
	var err error
	switch change {
	case notifications.MarkRead:
		n, err = q.MarkRead(ctx, MarkReadParams{UserID: userID, Ids: ids})
	case notifications.MarkUnread:
		n, err = q.MarkUnread(ctx, MarkUnreadParams{UserID: userID, Ids: ids})
	case notifications.Archive:
		n, err = q.Archive(ctx, ArchiveParams{UserID: userID, Ids: ids})
	case notifications.Restore:
		n, err = q.Unarchive(ctx, UnarchiveParams{UserID: userID, Ids: ids})
	case notifications.Delete:
		n, err = q.DeleteNotifications(ctx, DeleteNotificationsParams{UserID: userID, Ids: ids})
	default:
		return 0, errUnknownChange
	}
	return int(n), err
}

// ReadAll implements notifications.Inbox.
func (r Inbox) ReadAll(ctx context.Context, userID uuid.UUID) (int, error) {
	n, err := r.queries(ctx).MarkAllRead(ctx, userID)
	return int(n), err
}

// Preferences implements notifications.Inbox.
func (r Inbox) Preferences(ctx context.Context, userID uuid.UUID) ([]notifications.Preference, error) {
	rows, err := r.queries(ctx).ListPreferences(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]notifications.Preference, len(rows))
	for i, row := range rows {
		out[i] = notifications.Preference{
			Category: notifications.Category(row.Category), Channel: notifications.Channel(row.Channel), Enabled: row.Enabled,
		}
	}
	return out, nil
}

// SetPreference implements notifications.Inbox.
func (r Inbox) SetPreference(ctx context.Context, userID uuid.UUID, p notifications.Preference) error {
	return r.queries(ctx).SetPreference(ctx, SetPreferenceParams{
		UserID: userID, Category: string(p.Category), Channel: string(p.Channel), Enabled: p.Enabled,
	})
}

// Erase implements notifications.Inbox.
func (r Inbox) Erase(ctx context.Context, userID uuid.UUID) error {
	if err := r.queries(ctx).DeleteDevicesOfUser(ctx, userID); err != nil {
		return err
	}
	if err := r.queries(ctx).EraseNotifications(ctx, userID); err != nil {
		return err
	}
	return r.queries(ctx).ErasePreferences(ctx, userID)
}

// Prune implements notifications.Inbox.
func (i Inbox) Prune(ctx context.Context, before, deletedBefore time.Time) (int64, error) {
	return i.queries(ctx).PruneNotifications(ctx, PruneNotificationsParams{Before: before, DeletedBefore: deletedBefore})
}
