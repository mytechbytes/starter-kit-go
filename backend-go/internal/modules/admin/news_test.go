package admin

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"starterkit/internal/modules/notifications"
	"starterkit/internal/modules/rbac"
)

type inline struct{}

func (inline) InTx(ctx context.Context, work func(context.Context) error) error { return work(ctx) }

// waiting is one role to announce and who holds it, handed out a page at a time.
type waiting struct {
	role      rbac.Announcement
	holders   []rbac.Holder
	told      []uuid.UUID
	forgotten bool
	next      int
}

func (w *waiting) ClaimAnnouncement(context.Context) (rbac.Announcement, bool, error) {
	return w.role, !w.forgotten, nil
}

func (w *waiting) RoleHolders(_ context.Context, _ rbac.Announcement, limit int) ([]rbac.Holder, error) {
	page := w.holders[w.next:min(w.next+limit, len(w.holders))]
	w.next += len(page)
	return page, nil
}

func (w *waiting) Told(_ context.Context, _, after uuid.UUID) error {
	w.told = append(w.told, after)
	return nil
}

func (w *waiting) Announced(context.Context, uuid.UUID) error {
	w.forgotten = true
	return nil
}

type sentNotices struct {
	notices []notifications.Notice
	failing error
}

func (s *sentNotices) Notify(_ context.Context, n notifications.Notice) error {
	s.notices = append(s.notices, n)
	return s.failing
}

func holders(n int) (out []rbac.Holder) {
	for range n {
		id := uuid.New()
		out = append(out, rbac.Holder{Cursor: id, UserID: id})
	}
	return out
}

func TestHoldersAreToldAPageAtATimeAndNotTheEditor(t *testing.T) {
	people := holders(holdersAtATime*2 + 3)
	editor := people[0].UserID
	w := &waiting{role: rbac.Announcement{Name: "Manager", Scope: rbac.Platform, Editor: &editor}, holders: people}
	sent := &sentNotices{}
	if err := (RoleNews{TX: inline{}, Announcements: w, Notices: sent}).Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(sent.notices) != len(people)-1 || !w.forgotten {
		t.Errorf("%d told of %d, forgotten %v", len(sent.notices), len(people), w.forgotten)
	}
	want := []uuid.UUID{people[holdersAtATime-1].Cursor, people[2*holdersAtATime-1].Cursor}
	if !slices.Equal(w.told, want) {
		t.Errorf("got to %v, want %v", w.told, want)
	}
	if slices.ContainsFunc(sent.notices, func(n notifications.Notice) bool { return n.UserID == editor }) {
		t.Error("the editor was told")
	}
	if first := sent.notices[0]; first.Event != notifications.PlatformPermissionsChanged || first.Data["Role"] != "Manager" {
		t.Errorf("%+v", first)
	}
}

func TestATeamRoleNamesTheTeam(t *testing.T) {
	team, user := uuid.New(), uuid.New()
	w := &waiting{role: rbac.Announcement{Name: "Member", Scope: rbac.Team}, holders: []rbac.Holder{{Cursor: uuid.New(), UserID: user, TeamID: &team, TeamName: "Acme"}}}
	sent := &sentNotices{}
	if err := (RoleNews{TX: inline{}, Announcements: w, Notices: sent}).Send(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := sent.notices[0]
	if got.Event != notifications.TeamPermissionsChanged || got.TeamID == nil || *got.TeamID != team || got.Data["Team"] != "Acme" || got.Path != "/teams/"+team.String() {
		t.Errorf("%+v", got)
	}
}

// What fails stays waiting, for the next time.
func TestAFailureLeavesTheRoleWaiting(t *testing.T) {
	broken := errors.New("no database")
	w := &waiting{role: rbac.Announcement{Name: "Manager", Scope: rbac.Platform}, holders: holders(2)}
	err := (RoleNews{TX: inline{}, Announcements: w, Notices: &sentNotices{failing: broken}}).Send(context.Background())
	if !errors.Is(err, broken) || w.forgotten || len(w.told) != 0 {
		t.Errorf("err %v, forgotten %v", err, w.forgotten)
	}
}
