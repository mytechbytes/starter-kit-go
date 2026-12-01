package app

import (
	"context"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/security"
	"starterkit/internal/modules/users"
)

// exportRows bounds the longer lists of a copy of a person's data.
const exportRows = 10_000

// exportSections gathers what is known about a person, for the copy they can download: the core's here, and what each
// optional module gives as its Export. Whatever starts keeping something about people adds it.
func exportSections(m Modules, securityHandler security.Handler) []users.Section {
	sections := []users.Section{
		{Name: "signInMethods", Read: func(ctx context.Context, id uuid.UUID) (any, error) { return m.Auth.Connections(ctx, id) }},
		{Name: "passkeys", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			held, err := m.Auth.PasskeysOf(ctx, id)
			out := make([]map[string]any, len(held))
			for i, p := range held {
				out[i] = map[string]any{"name": p.Name, "synced": p.Synced, "addedAt": p.CreatedAt, "lastUsedAt": p.LastUsedAt}
			}
			return out, err
		}},
		{Name: "consents", Read: func(ctx context.Context, id uuid.UUID) (any, error) { return m.Auth.Consents(ctx, id) }},
		{Name: "sessions", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			sessions, err := m.Sessions.Sessions(ctx, id)
			return security.Views(sessions, uuid.Nil), err
		}},
		{Name: "signIns", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			attempts, _, err := m.Sessions.Logins(ctx, id, nil, false, exportRows, 0)
			return security.LoginViews(attempts), err
		}},
		{Name: "securityActivity", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			events, _, err := m.Audit.SecurityEvents(ctx, id, false, exportRows, 0)
			return securityHandler.EventViews(events), err
		}},
		{Name: "notifications", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			list, _, err := m.Center.List(ctx, id, notifications.Query{Status: "all", Limit: exportRows})
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, len(list))
			for i, n := range list {
				out[i] = map[string]any{
					"title": n.Title, "body": n.Body, "category": n.Category, "createdAt": n.CreatedAt, "readAt": n.ReadAt,
					"archivedAt": n.ArchivedAt,
				}
			}
			return out, nil
		}},
		{Name: "notificationChoices", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			choices, err := m.Center.Inbox.Preferences(ctx, id)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, len(choices))
			for i, p := range choices {
				out[i] = map[string]any{"category": p.Category, "channel": p.Channel, "enabled": p.Enabled}
			}
			return out, nil
		}},
		{Name: "teams", Read: func(ctx context.Context, id uuid.UUID) (any, error) {
			memberships, err := m.Teams.ListForUser(ctx, id)
			if err != nil {
				return nil, err
			}
			roles, err := m.Authorizer.TeamRoles(ctx, id)
			if err != nil {
				return nil, err
			}
			out := make([]map[string]any, len(memberships))
			for i, membership := range memberships {
				out[i] = map[string]any{
					"name": membership.Name, "role": roles[membership.TeamID].Name, "joinedAt": membership.JoinedAt,
					"archivedAt": membership.ArchivedAt,
				}
			}
			return out, nil
		}},
	}
	for _, part := range m.Added {
		sections = append(sections, part.Export...)
	}
	return sections
}
