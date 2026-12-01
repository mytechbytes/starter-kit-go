package admin

// The addresses of deleted accounts and teams, sent messages, the audit log's file and the members of any team.

import (
	"context"
	"encoding/csv"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
)

// ReadDeliveries is for looking at what was sent: it shows addresses and numbers.
const ReadDeliveries rbac.Permission = "platform:notifications.delivery.read"

// MaxExported is how many entries of the audit log one file holds. A longer stretch is asked for in parts, so that a
// file never leaves something out without saying so.
const MaxExported = 50_000

// exportPage is how many entries are read at a time while writing the file.
const exportPage = 1_000

// TeamRoleLister names the roles a team may use.
type TeamRoleLister interface {
	TeamRoleDefinitions(context.Context, uuid.UUID) ([]rbac.TeamRole, error)
}

type deletedResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	Email     *string   `json:"email"`
	Phone     *string   `json:"phone"`
	RoleName  string    `json:"roleName"`
	DeletedAt time.Time `json:"deletedAt"`
	// Restorable is false for a registration that was never confirmed.
	Restorable bool `json:"restorable"`
}

func (h Handler) listDeleted(w http.ResponseWriter, r *http.Request) error {
	page, params, err := paging(r, "-deletedAt", "name")
	if err != nil {
		return err
	}
	found, total, err := h.Reader.DeletedPeople(r.Context(), DeletedQuery{Paging: page, Search: words(r)})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, func(p DeletedPerson) deletedResponse {
		return deletedResponse{
			ID: p.ID, Name: p.Name, Email: p.Email, Phone: p.Phone, RoleName: p.RoleName, DeletedAt: p.DeletedAt,
			Restorable: p.Status != "pending",
		}
	}), total, params))
	return nil
}

type deletedTeamResponse struct {
	ID          uuid.UUID `json:"id"`
	Name        string    `json:"name"`
	OwnerName   string    `json:"ownerName"`
	MemberCount int       `json:"memberCount"`
	DeletedAt   time.Time `json:"deletedAt"`
	// Restorable is false while the owner's account is deleted.
	Restorable bool `json:"restorable"`
}

func (h Handler) listDeletedTeams(w http.ResponseWriter, r *http.Request) error {
	page, params, err := paging(r, "-deletedAt", "name")
	if err != nil {
		return err
	}
	found, total, err := h.Reader.DeletedTeams(r.Context(), DeletedQuery{Paging: page, Search: words(r)})
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, func(t DeletedTeam) deletedTeamResponse {
		return deletedTeamResponse{
			ID: t.ID, Name: t.Name, OwnerName: t.OwnerName, MemberCount: t.Members, DeletedAt: t.DeletedAt, Restorable: t.Restorable,
		}
	}), total, params))
	return nil
}

func (h Handler) restoreTeam(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	if err := h.Teams.AdminRestore(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) restore(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	if err := h.People.Restore(r.Context(), id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) erase(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "userId")
	if err != nil {
		return err
	}
	var input proofRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.People.Erase(r.Context(), id, input.CurrentPassword); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type deliveryResponse struct {
	ID          uuid.UUID  `json:"id"`
	CreatedAt   time.Time  `json:"createdAt"`
	Channel     string     `json:"channel"`
	Destination string     `json:"destination"`
	Event       string     `json:"event"`
	Name        string     `json:"name"`
	UserID      *uuid.UUID `json:"userId"`
	UserName    string     `json:"userName"`
	Status      string     `json:"status"`
	Attempts    int        `json:"attempts"`
	LastError   string     `json:"lastError"`
	SentAt      *time.Time `json:"sentAt"`
}

func (h Handler) deliveries(w http.ResponseWriter, r *http.Request) error {
	page, params, err := paging(r, "-createdAt")
	if err != nil {
		return err
	}
	query := DeliveryQuery{Paging: page, Search: words(r)}
	if query.Status, err = choice(r, "status", "pending", "sending", "sent", "failed", "skipped"); err != nil {
		return err
	}
	if query.Channel, err = choice(r, "channel", "email", "sms", "push"); err != nil {
		return err
	}
	found, total, err := h.Reader.Deliveries(r.Context(), query)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(mapped(found, func(m SentMessage) deliveryResponse {
		name := m.Event
		if definition, known := notifications.DefinitionOf(notifications.Event(m.Event)); known {
			name = definition.Name
		}
		return deliveryResponse{
			ID: m.ID, CreatedAt: m.CreatedAt, Channel: m.Channel, Destination: m.Destination, Event: m.Event, Name: name,
			UserID: m.UserID, UserName: m.UserName, Status: m.Status, Attempts: m.Attempts, LastError: m.LastError, SentAt: m.SentAt,
		}
	}), total, params))
	return nil
}

// cell keeps a spreadsheet from reading what someone typed, such as a name, as a formula.
func cell(text string) string {
	if text != "" && strings.ContainsRune("=+-@\t\r", rune(text[0])) {
		return "'" + text
	}
	return text
}

// exportAudit writes the entries a search finds as a file for a spreadsheet. Taking a copy of the log is itself
// recorded in it.
func (h Handler) exportAudit(w http.ResponseWriter, r *http.Request) error {
	query, err := h.auditQuery(r)
	if err != nil {
		return err
	}
	query.Limit = exportPage
	found, total, err := h.Reader.Entries(r.Context(), query)
	if err != nil {
		return err
	}
	if total > MaxExported {
		return httpx.InvalidField("from", "There are more than 50,000 entries. Choose a shorter stretch of dates.")
	}
	if err := h.Auditor.Record(r.Context(), audit.Entry{
		Category: audit.Admin, Action: "audit.exported", TargetType: "audit_log",
		Metadata: map[string]any{"entries": total, "filters": r.URL.Query().Encode()},
	}); err != nil {
		return err
	}
	// Nothing newer than the first entry read: the record just made, or any made meanwhile, would move every later page
	// along by one.
	if len(found) > 0 {
		query.Before = found[0].At.Add(time.Microsecond)
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="audit-log-`+time.Now().UTC().Format(time.DateOnly)+`.csv"`)
	w.Header().Set("Cache-Control", "private, no-store")
	file := csv.NewWriter(w)
	_ = file.Write([]string{"When (UTC)", "Who", "Who (id)", "Action", "Description", "On", "On (type)", "On (id)", "Team", "Address", "Device", "Details", "Entry"})
	for written := 0; ; {
		for _, e := range found {
			out := h.entryResponse(e)
			_ = file.Write([]string{
				e.At.UTC().Format(time.RFC3339), cell(e.ActorName), idText(e.ActorID), e.Action, cell(out.Description),
				cell(e.TargetName), e.TargetType, idText(e.TargetID), cell(e.TeamName), e.IP, cell(out.Device),
				cell(string(out.Metadata)), e.ID.String(),
			})
		}
		file.Flush()
		written += len(found)
		if len(found) < exportPage || file.Error() != nil {
			break
		}
		query.Offset = written
		// Headers are sent: a failure can only cut the file short, and says so in the log.
		if found, _, err = h.Reader.Entries(r.Context(), query); err != nil {
			_ = file.Write([]string{"INCOMPLETE: the file could not be finished after " + strconv.Itoa(written) + " entries"})
			file.Flush()
			break
		}
	}
	return nil
}

func idText(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

type teamRoleChoice struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Shared bool      `json:"shared"`
}

// teamRoles lists the roles a member of a team may be given: not the owner's, which only ownership gives.
func (h Handler) teamRoles(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	if _, err := h.findTeam(r.Context(), id); err != nil {
		return err
	}
	roles, err := h.TeamRoles.TeamRoleDefinitions(r.Context(), id)
	if err != nil {
		return err
	}
	items := []teamRoleChoice{}
	for _, role := range roles {
		if !role.IsLocked {
			items = append(items, teamRoleChoice{ID: role.ID, Name: role.Name, Shared: role.Shared()})
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h Handler) addMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	var input struct {
		Email  string    `json:"email"`
		RoleID uuid.UUID `json:"roleId"`
	}
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Teams.AdminAddMember(r.Context(), id, input.Email, input.RoleID); err != nil {
		return err
	}
	return h.answerTeam(w, r, id)
}

func (h Handler) removeMember(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r, "teamId")
	if err != nil {
		return err
	}
	member, err := pathID(r, "memberId")
	if err != nil {
		return err
	}
	if err := h.Teams.AdminRemoveMember(r.Context(), id, member); err != nil {
		return err
	}
	return h.answerTeam(w, r, id)
}
