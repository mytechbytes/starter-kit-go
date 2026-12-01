package teams

import (
	"context"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/modules/files"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/imaging"
)

// Response is a team as one of its members sees it.
type Response struct {
	ID          uuid.UUID  `json:"id"`
	Name        string     `json:"name"`
	Slug        string     `json:"slug"`
	Description *string    `json:"description"`
	LogoURL     *string    `json:"logoUrl"`
	IsPersonal  bool       `json:"isPersonal"`
	IsOwner     bool       `json:"isOwner"`
	OwnerName   string     `json:"ownerName"`
	RoleID      *uuid.UUID `json:"roleId"`
	RoleName    string     `json:"roleName"`
	MemberCount int        `json:"memberCount"`
	ArchivedAt  *time.Time `json:"archivedAt"`
	JoinedAt    time.Time  `json:"joinedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// DetailResponse is one team with the caller's place in it.
type DetailResponse struct {
	Response
	MemberID uuid.UUID `json:"memberId"`
	// Permissions are what the caller may do in this team now.
	Permissions []rbac.Permission `json:"permissions"`
	// DefaultRoleID and InvitationDays are what a new invitation starts with.
	DefaultRoleID  uuid.UUID `json:"defaultRoleId"`
	InvitationDays int       `json:"invitationDays"`
}

// PersonResponse is a line of the list of members.
type PersonResponse struct {
	ID uuid.UUID `json:"id"`
	// Kind is "member" or "invitation"; the id is of that kind.
	Kind         string     `json:"kind"`
	UserID       *uuid.UUID `json:"userId"`
	Name         string     `json:"name"`
	Email        *string    `json:"email"`
	AvatarURL    *string    `json:"avatarUrl"`
	Status       string     `json:"status"`
	RoleID       *uuid.UUID `json:"roleId"`
	RoleName     string     `json:"roleName"`
	IsOwner      bool       `json:"isOwner"`
	IsYou        bool       `json:"isYou"`
	Manageable   bool       `json:"manageable"`
	JoinedAt     *time.Time `json:"joinedAt"`
	ExpiresAt    *time.Time `json:"expiresAt"`
	SuspendedAt  *time.Time `json:"suspendedAt"`
	RemovedAt    *time.Time `json:"removedAt"`
	AddedBy      string     `json:"addedBy"`
	LastActiveAt *time.Time `json:"lastActiveAt"`
}

// InvitationResponse is a line of the list of invitations.
type InvitationResponse struct {
	ID       uuid.UUID  `json:"id"`
	Email    string     `json:"email"`
	RoleID   *uuid.UUID `json:"roleId"`
	RoleName string     `json:"roleName"`
	// Status is "pending", "expired", "accepted", "rejected" or "cancelled".
	Status      string     `json:"status"`
	InvitedBy   string     `json:"invitedBy"`
	ExpiresAt   time.Time  `json:"expiresAt"`
	SentCount   int        `json:"sentCount"`
	LastSentAt  time.Time  `json:"lastSentAt"`
	RespondedAt *time.Time `json:"respondedAt"`
	CreatedAt   time.Time  `json:"createdAt"`
}

// OfferResponse is what an invitation's link shows.
type OfferResponse struct {
	Email     string    `json:"email"`
	TeamID    uuid.UUID `json:"teamId"`
	TeamName  string    `json:"teamName"`
	RoleName  string    `json:"roleName"`
	InvitedBy string    `json:"invitedBy"`
	ExpiresAt time.Time `json:"expiresAt"`
	// HasAccount says whether to sign in or to create an account.
	HasAccount bool `json:"hasAccount"`
}

// MyInvitationResponse is an invitation to the caller's own address.
type MyInvitationResponse struct {
	ID        uuid.UUID `json:"id"`
	TeamID    uuid.UUID `json:"teamId"`
	TeamName  string    `json:"teamName"`
	RoleName  string    `json:"roleName"`
	InvitedBy string    `json:"invitedBy"`
	ExpiresAt time.Time `json:"expiresAt"`
}

// Proof asks that the person signed in is still the one at the keyboard.
type Proof interface {
	Confirm(ctx context.Context, password string) error
}

// Handler answers the addresses of teams.
type Handler struct {
	Service   *Service
	Proof     Proof
	Responder httpx.Responder
	Guard     rbac.Guard
}

// MaxUpload is the largest logo file accepted.
const MaxUpload = 5 << 20

// Routes adds the addresses under /teams and those of invitation links. They go behind authentication; each says what
// it asks of the caller. Every address naming a team asks for membership of that team.
func (h Handler) Routes(r chi.Router, signedIn, create func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	in := func(permission rbac.Permission) chi.Router { return r.With(h.Guard.RequireTeam(permission)) }

	r.With(signedIn).Get("/teams", handle(h.list))
	r.With(create).Post("/teams", handle(h.create))

	const team = "/teams/{teamId}"
	in(ReadTeam).Get(team, handle(h.show))
	in(UpdateTeam).Patch(team, handle(h.update))
	in(DeleteTeam).Delete(team, handle(h.delete))
	in(DeleteTeam).Post(team+"/archive", handle(h.setArchived(true)))
	in(DeleteTeam).Post(team+"/restore", handle(h.setArchived(false)))
	in(TransferOwnership).Post(team+"/ownership", handle(h.transfer))
	in(ReadTeam).Post(team+"/leave", handle(h.leave))
	in(UpdateTeam).Delete(team+"/logo", handle(h.removeLogo))

	in(ReadMembers).Get(team+"/members", handle(h.members))
	in(AddMembers).Post(team+"/members", handle(h.addMember))
	in(ReadMembers).Get(team+"/members/{memberId}", handle(h.member))
	in(UpdateMembers).Patch(team+"/members/{memberId}", handle(h.changeRole))
	in(UpdateMembers).Post(team+"/members/{memberId}/suspend", handle(h.setSuspended(true)))
	in(UpdateMembers).Post(team+"/members/{memberId}/reactivate", handle(h.setSuspended(false)))
	in(RemoveMembers).Delete(team+"/members/{memberId}", handle(h.removeMember))

	in(ReadMembers).Get(team+"/invitations", handle(h.invitations))
	in(InviteMembers).Post(team+"/invitations", handle(h.invite))
	in(InviteMembers).Post(team+"/invitations/{invitationId}/resend", handle(h.resend))
	in(InviteMembers).Delete(team+"/invitations/{invitationId}", handle(h.cancel))

	// Whoever holds an invitation's link may look at it and decline it. Accepting is for the person it names.
	r.Post("/team-invitations/check", handle(h.check))
	r.Post("/team-invitations/reject", handle(h.reject))
	r.With(signedIn).Post("/team-invitations/accept", handle(h.accept))
	// Someone signed in finds the invitations to their own address, and answers them without the link.
	r.With(signedIn).Get("/team-invitations", handle(h.mine))
	r.With(signedIn).Post("/team-invitations/{invitationId}/accept", handle(h.answerMine(true)))
	r.With(signedIn).Post("/team-invitations/{invitationId}/reject", handle(h.answerMine(false)))
}

// UploadRoutes adds the address that takes a logo, which is larger than anything else that is sent.
func (h Handler) UploadRoutes(r chi.Router) {
	r.With(h.Guard.RequireTeam(UpdateTeam)).Post("/teams/{teamId}/logo", h.Responder.Handle(h.setLogo))
}

// admitted is the team the guard let the caller into. Handlers act on this team and no other.
func admitted(r *http.Request) (uuid.UUID, error) {
	access, ok := rbac.TeamFrom(r.Context())
	if !ok {
		return uuid.Nil, httpx.NotFound()
	}
	return access.TeamID, nil
}

// named reads an id from the path. One that is not an id names nothing.
func named(r *http.Request, name string) (uuid.UUID, uuid.UUID, error) {
	teamID, err := admitted(r)
	if err != nil {
		return uuid.Nil, uuid.Nil, err
	}
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		return uuid.Nil, uuid.Nil, httpx.NotFound()
	}
	return teamID, id, nil
}

func response(s Summary) Response {
	r := Response{
		ID: s.ID, Name: s.Name, Slug: s.Slug, Description: s.Description, IsPersonal: s.IsPersonal, OwnerName: s.OwnerName,
		RoleID: s.RoleID, RoleName: s.RoleName, MemberCount: s.Members, ArchivedAt: s.ArchivedAt, JoinedAt: s.JoinedAt,
		CreatedAt: s.CreatedAt,
	}
	if s.LogoID != nil {
		url := files.URL(*s.LogoID)
		r.LogoURL = &url
	}
	return r
}

func (h Handler) detail(ctx context.Context, teamID uuid.UUID, userID uuid.UUID) (DetailResponse, error) {
	d, err := h.Service.View(ctx, teamID)
	if err != nil {
		return DetailResponse{}, err
	}
	out := DetailResponse{
		Response: response(d.Summary), MemberID: d.MemberID, Permissions: d.Permissions,
		DefaultRoleID: d.DefaultRoleID, InvitationDays: d.InvitationDays,
	}
	out.IsOwner = d.OwnerID == userID
	if out.Permissions == nil {
		out.Permissions = []rbac.Permission{}
	}
	return out, nil
}

// answerTeam sends the team as it now stands.
func (h Handler) answerTeam(w http.ResponseWriter, r *http.Request, status int, teamID uuid.UUID) error {
	userID, err := callerID(r.Context())
	if err != nil {
		return err
	}
	out, err := h.detail(r.Context(), teamID, userID)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, out)
	return nil
}

// oneOf reads a filter that has a few values.
func oneOf(r *http.Request, name string, allowed ...string) (string, error) {
	value := r.URL.Query().Get(name)
	if value == "" || slices.Contains(allowed, value) {
		return value, nil
	}
	return "", httpx.InvalidField(name, "Choose one of: "+strings.Join(allowed, ", ")+".")
}

func search(r *http.Request) string {
	q := []rune(strings.TrimSpace(r.URL.Query().Get("q")))
	return string(q[:min(len(q), 100)])
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) error {
	userID, err := callerID(r.Context())
	if err != nil {
		return err
	}
	params, err := httpx.ParseList(r, "name", "createdAt")
	if err != nil {
		return err
	}
	status, err := oneOf(r, "status", "active", "archived")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Mine(r.Context(), SummaryQuery{
		Search: search(r), Status: status, Sort: params.Sort, Descending: params.Descending,
		Limit: params.PageSize, Offset: params.Offset(),
	})
	if err != nil {
		return err
	}
	items := make([]Response, len(found))
	for i, s := range found {
		items[i] = response(s)
		items[i].IsOwner = s.OwnerID == userID
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

type createRequest struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

func (h Handler) create(w http.ResponseWriter, r *http.Request) error {
	var input createRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	team, err := h.Service.CreateOwn(r.Context(), input.Name, input.Description)
	if err != nil {
		return err
	}
	return h.answerTeam(w, r, http.StatusCreated, team.ID)
}

func (h Handler) show(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	return h.answerTeam(w, r, http.StatusOK, teamID)
}

type updateRequest struct {
	Name           string     `json:"name"`
	Description    string     `json:"description"`
	DefaultRoleID  *uuid.UUID `json:"defaultRoleId"`
	InvitationDays int        `json:"invitationDays"`
}

func (h Handler) update(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	var input updateRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Update(r.Context(), teamID, Changes(input)); err != nil {
		return err
	}
	return h.answerTeam(w, r, http.StatusOK, teamID)
}

type proofRequest struct {
	CurrentPassword string `json:"currentPassword"`
}

func (h Handler) delete(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	var input proofRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
		return err
	}
	if err := h.Service.Delete(r.Context(), teamID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) setArchived(archived bool) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		teamID, err := admitted(r)
		if err != nil {
			return err
		}
		if err := h.Service.SetArchived(r.Context(), teamID, archived); err != nil {
			return err
		}
		return h.answerTeam(w, r, http.StatusOK, teamID)
	}
}

type transferRequest struct {
	MemberID        uuid.UUID `json:"memberId"`
	CurrentPassword string    `json:"currentPassword"`
}

func (h Handler) transfer(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	var input transferRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Proof.Confirm(r.Context(), input.CurrentPassword); err != nil {
		return err
	}
	if err := h.Service.Transfer(r.Context(), teamID, input.MemberID); err != nil {
		return err
	}
	return h.answerTeam(w, r, http.StatusOK, teamID)
}

func (h Handler) leave(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	if err := h.Service.Leave(r.Context(), teamID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) setLogo(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	tooBig := httpx.InvalidField("picture", "Choose a picture of at most 5 MB.")
	file, header, err := r.FormFile("picture")
	var limit *http.MaxBytesError
	switch {
	case errors.As(err, &limit):
		return tooBig
	case err != nil:
		return httpx.InvalidField("picture", "Choose a picture to upload.")
	}
	defer func() {
		_ = file.Close()
		_ = r.MultipartForm.RemoveAll()
	}()
	if header.Size > MaxUpload {
		return tooBig
	}
	data, err := io.ReadAll(io.LimitReader(file, MaxUpload+1))
	if err != nil {
		return err
	}
	err = h.Service.SetLogo(r.Context(), teamID, data)
	switch {
	case errors.Is(err, imaging.ErrUnsupported):
		return httpx.InvalidField("picture", "Choose a JPEG, PNG or WebP picture.")
	case errors.Is(err, imaging.ErrTooLarge):
		return httpx.InvalidField("picture", "This picture has too many pixels. Make it smaller.")
	case err != nil:
		return err
	}
	return h.answerTeam(w, r, http.StatusOK, teamID)
}

func (h Handler) removeLogo(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	if err := h.Service.RemoveLogo(r.Context(), teamID); err != nil {
		return err
	}
	return h.answerTeam(w, r, http.StatusOK, teamID)
}

func person(p Person, caller uuid.UUID) PersonResponse {
	out := PersonResponse{
		ID: p.ID, Kind: "member", UserID: p.UserID, Name: p.Name, Email: p.Email, Status: p.Status, RoleID: p.RoleID,
		RoleName: p.RoleName, IsOwner: p.IsOwner, IsYou: p.UserID != nil && *p.UserID == caller, Manageable: p.Manageable,
		JoinedAt: p.JoinedAt, ExpiresAt: p.ExpiresAt, SuspendedAt: p.SuspendedAt, RemovedAt: p.RemovedAt, AddedBy: p.AddedBy,
		LastActiveAt: p.LastActiveAt,
	}
	if p.Invitation {
		out.Kind = "invitation"
	}
	if p.AvatarID != nil {
		url := files.URL(*p.AvatarID)
		out.AvatarURL = &url
	}
	return out
}

// listQuery reads what the two lists of a team's people have in common.
func listQuery(r *http.Request, statuses []string, sorts ...string) (PeopleQuery, httpx.ListParams, error) {
	params, err := httpx.ParseList(r, sorts...)
	if err != nil {
		return PeopleQuery{}, params, err
	}
	query := PeopleQuery{
		Search: search(r), Sort: params.Sort, Descending: params.Descending, Limit: params.PageSize, Offset: params.Offset(),
	}
	if query.Status, err = oneOf(r, "status", statuses...); err != nil {
		return query, params, err
	}
	if raw := r.URL.Query().Get("roleId"); raw != "" {
		id, err := uuid.Parse(raw)
		if err != nil {
			return query, params, httpx.InvalidField("roleId", "Choose a role of this team.")
		}
		query.RoleID = &id
	}
	return query, params, nil
}

func (h Handler) members(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	userID, err := callerID(r.Context())
	if err != nil {
		return err
	}
	query, params, err := listQuery(r, []string{"active", "suspended", "removed", "invited", "expired"},
		"name", "role", "status", "joinedAt")
	if err != nil {
		return err
	}
	people, total, err := h.Service.People(r.Context(), teamID, query)
	if err != nil {
		return err
	}
	items := make([]PersonResponse, len(people))
	for i, p := range people {
		items[i] = person(p, userID)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) answerMember(w http.ResponseWriter, r *http.Request, status int, teamID, memberID uuid.UUID) error {
	userID, err := callerID(r.Context())
	if err != nil {
		return err
	}
	p, err := h.Service.Person(r.Context(), teamID, memberID)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, person(p, userID))
	return nil
}

func (h Handler) member(w http.ResponseWriter, r *http.Request) error {
	teamID, memberID, err := named(r, "memberId")
	if err != nil {
		return err
	}
	return h.answerMember(w, r, http.StatusOK, teamID, memberID)
}

type addMemberRequest struct {
	Email  string    `json:"email"`
	RoleID uuid.UUID `json:"roleId"`
}

func (h Handler) addMember(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	var input addMemberRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	memberID, err := h.Service.AddExisting(r.Context(), teamID, input.Email, input.RoleID)
	if err != nil {
		return err
	}
	return h.answerMember(w, r, http.StatusCreated, teamID, memberID)
}

type roleRequest struct {
	RoleID uuid.UUID `json:"roleId"`
}

func (h Handler) changeRole(w http.ResponseWriter, r *http.Request) error {
	teamID, memberID, err := named(r, "memberId")
	if err != nil {
		return err
	}
	var input roleRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.ChangeRole(r.Context(), teamID, memberID, input.RoleID); err != nil {
		return err
	}
	return h.answerMember(w, r, http.StatusOK, teamID, memberID)
}

func (h Handler) setSuspended(suspended bool) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		teamID, memberID, err := named(r, "memberId")
		if err != nil {
			return err
		}
		if err := h.Service.SetSuspended(r.Context(), teamID, memberID, suspended); err != nil {
			return err
		}
		return h.answerMember(w, r, http.StatusOK, teamID, memberID)
	}
}

func (h Handler) removeMember(w http.ResponseWriter, r *http.Request) error {
	teamID, memberID, err := named(r, "memberId")
	if err != nil {
		return err
	}
	if err := h.Service.Remove(r.Context(), teamID, memberID); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func invitationResponse(d InvitationDetail) InvitationResponse {
	status := string(d.Status)
	if d.Status == InvitationPending && !d.Open() {
		status = "expired"
	}
	return InvitationResponse{
		ID: d.ID, Email: d.Email, RoleID: d.RoleID, RoleName: d.RoleName, Status: status, InvitedBy: d.InvitedName,
		ExpiresAt: d.ExpiresAt, SentCount: d.SentCount, LastSentAt: d.LastSentAt, RespondedAt: d.RespondedAt, CreatedAt: d.CreatedAt,
	}
}

func (h Handler) invitations(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	query, params, err := listQuery(r, []string{"pending", "expired", "accepted", "rejected", "cancelled"},
		"-createdAt", "email", "expiresAt", "status")
	if err != nil {
		return err
	}
	found, total, err := h.Service.Invitations(r.Context(), teamID, query)
	if err != nil {
		return err
	}
	items := make([]InvitationResponse, len(found))
	for i, d := range found {
		items[i] = invitationResponse(d)
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) answerInvitation(w http.ResponseWriter, r *http.Request, status int, teamID, id uuid.UUID) error {
	d, err := h.Service.InvitationOf(r.Context(), teamID, id)
	if err != nil {
		return err
	}
	httpx.JSON(w, status, invitationResponse(d))
	return nil
}

type inviteRequest struct {
	Email         string     `json:"email"`
	RoleID        *uuid.UUID `json:"roleId"`
	ExpiresInDays int        `json:"expiresInDays"`
}

func (h Handler) invite(w http.ResponseWriter, r *http.Request) error {
	teamID, err := admitted(r)
	if err != nil {
		return err
	}
	var input inviteRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	id, err := h.Service.Invite(r.Context(), teamID, NewInvitation{Email: input.Email, RoleID: input.RoleID, Days: input.ExpiresInDays})
	if err != nil {
		return err
	}
	return h.answerInvitation(w, r, http.StatusCreated, teamID, id)
}

func (h Handler) resend(w http.ResponseWriter, r *http.Request) error {
	teamID, id, err := named(r, "invitationId")
	if err != nil {
		return err
	}
	if err := h.Service.Resend(r.Context(), teamID, id); err != nil {
		return err
	}
	return h.answerInvitation(w, r, http.StatusOK, teamID, id)
}

func (h Handler) cancel(w http.ResponseWriter, r *http.Request) error {
	teamID, id, err := named(r, "invitationId")
	if err != nil {
		return err
	}
	if err := h.Service.Cancel(r.Context(), teamID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type linkRequest struct {
	Token string `json:"token"`
}

func (h Handler) check(w http.ResponseWriter, r *http.Request) error {
	var input linkRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	offer, err := h.Service.Look(r.Context(), input.Token)
	if err != nil {
		return err
	}
	has, err := h.Service.HasAccount(r.Context(), offer.Invitation.Email)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, OfferResponse{
		Email: offer.Invitation.Email, TeamID: offer.Team.ID, TeamName: offer.Team.Name, RoleName: offer.RoleName,
		InvitedBy: offer.InvitedName, ExpiresAt: offer.Invitation.ExpiresAt, HasAccount: has,
	})
	return nil
}

func (h Handler) accept(w http.ResponseWriter, r *http.Request) error {
	var input linkRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	team, err := h.Service.Accept(r.Context(), input.Token)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"teamId": team.ID})
	return nil
}

func (h Handler) reject(w http.ResponseWriter, r *http.Request) error {
	var input linkRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if err := h.Service.Reject(r.Context(), input.Token); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) mine(w http.ResponseWriter, r *http.Request) error {
	offers, err := h.Service.MyInvitations(r.Context())
	if err != nil {
		return err
	}
	items := make([]MyInvitationResponse, len(offers))
	for i, o := range offers {
		items[i] = MyInvitationResponse{
			ID: o.Invitation.ID, TeamID: o.Team.ID, TeamName: o.Team.Name, RoleName: o.RoleName, InvitedBy: o.InvitedName,
			ExpiresAt: o.Invitation.ExpiresAt,
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

func (h Handler) answerMine(accept bool) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		id, err := uuid.Parse(chi.URLParam(r, "invitationId"))
		if err != nil {
			return httpx.NotFound()
		}
		team, err := h.Service.AnswerMine(r.Context(), id, accept)
		if err != nil {
			return err
		}
		if !accept {
			httpx.NoContent(w)
			return nil
		}
		httpx.JSON(w, http.StatusOK, map[string]any{"teamId": team.ID})
		return nil
	}
}
