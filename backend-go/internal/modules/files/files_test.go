package files

import (
	"context"
	"errors"
	"io/fs"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/storage"
	"starterkit/internal/shared/principal"
)

type memory struct {
	files   map[uuid.UUID]File
	failing error
}

func (m *memory) Insert(_ context.Context, f File) error {
	if m.failing != nil {
		return m.failing
	}
	m.files[f.ID] = f
	return nil
}

func (m *memory) Get(_ context.Context, id uuid.UUID) (File, error) {
	f, ok := m.files[id]
	if !ok {
		return f, ErrNotFound
	}
	return f, nil
}

func (m *memory) Delete(ctx context.Context, id uuid.UUID) (string, error) {
	f, err := m.Get(ctx, id)
	delete(m.files, id)
	return f.Key, err
}

func (m *memory) Stored(_ context.Context, after string, limit int) ([]Stored, error) {
	var out []Stored
	for _, f := range m.files {
		if f.Key > after {
			out = append(out, Stored{Key: f.Key, Size: f.Size})
		}
	}
	slices.SortFunc(out, func(a, b Stored) int { return strings.Compare(a.Key, b.Key) })
	return out[:min(limit, len(out))], nil
}

// rules lets one viewer see one person's files and one team's.
type rules struct{ viewer, person, team uuid.UUID }

func (r rules) MaySeeFilesOf(_ context.Context, viewer, owner uuid.UUID) (bool, error) {
	return viewer == r.viewer && owner == r.person, nil
}
func (r rules) MaySeeTeamFiles(_ context.Context, viewer, team uuid.UUID) (bool, error) {
	return viewer == r.viewer && team == r.team, nil
}

func service(t *testing.T) (*Service, *memory, string, rules) {
	t.Helper()
	folder := t.TempDir()
	store, err := storage.NewLocal(folder)
	if err != nil {
		t.Fatal(err)
	}
	repository := &memory{files: map[uuid.UUID]File{}}
	r := rules{viewer: uuid.New(), person: uuid.New(), team: uuid.New()}
	return &Service{Repository: repository, Store: store, Access: r, Logger: slog.New(slog.DiscardHandler)}, repository, folder, r
}

func kept(t *testing.T, folder string) (n int) {
	t.Helper()
	if err := filepath.WalkDir(folder, func(_ string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			n++
		}
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return n
}

func fetch(s *Service, viewer *uuid.UUID, id string) *httptest.ResponseRecorder {
	router := chi.NewRouter()
	router.Get("/files/{fileId}", httpx.Responder{Logger: s.Logger}.Handle(s.Serve))
	request := httptest.NewRequest(http.MethodGet, "/files/"+id, nil)
	if viewer != nil {
		request = request.WithContext(principal.With(request.Context(), principal.Principal{UserID: *viewer}))
	}
	answer := httptest.NewRecorder()
	router.ServeHTTP(answer, request)
	return answer
}

func TestFilesAreSeenOnlyByThoseWhoMay(t *testing.T) {
	s, _, _, r := service(t)
	ctx := context.Background()
	save := func(id uuid.UUID, err error) string {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return id.String()
	}
	theirs := save(s.Save(ctx, r.person, Avatar, "image/jpeg", ".jpg", []byte("picture")))
	logo := save(s.SaveForTeam(ctx, r.team, TeamLogo, "image/png", ".png", []byte("logo")))
	stranger := uuid.New()
	for name, c := range map[string]struct {
		viewer *uuid.UUID
		id     string
		status int
	}{
		"its owner":                    {&r.person, theirs, 200},
		"one who may":                  {&r.viewer, theirs, 200},
		"a stranger":                   {&stranger, theirs, 404},
		"nobody signed in":             {nil, theirs, 401},
		"a team's, by one who may":     {&r.viewer, logo, 200},
		"a team's, by a stranger":      {&stranger, logo, 404},
		"no such file":                 {&r.viewer, uuid.NewString(), 404},
		"an address that is not an id": {&r.viewer, "..%2Fsecret", 404},
	} {
		if got := fetch(s, c.viewer, c.id); got.Code != c.status {
			t.Errorf("%s: %d, want %d", name, got.Code, c.status)
		}
	}
	got := fetch(s, &r.person, theirs)
	if got.Body.String() != "picture" || got.Header().Get("Content-Type") != "image/jpeg" || got.Header().Get("Cache-Control")[:7] != "private" {
		t.Errorf("%q %v", got.Body, got.Header())
	}
}

func TestAFileOfNobodyIsNotServed(t *testing.T) {
	s, repository, _, r := service(t)
	id := uuid.New()
	repository.files[id] = File{ID: id, Key: "avatar/orphan.jpg"}
	if got := fetch(s, &r.viewer, id.String()); got.Code != 404 {
		t.Errorf("%d", got.Code)
	}
}

func TestBytesDoNotOutliveWhatIsKnownOfThem(t *testing.T) {
	s, repository, folder, r := service(t)
	ctx := context.Background()
	repository.failing = errors.New("no database")
	if _, err := s.Save(ctx, r.person, Avatar, "image/jpeg", ".jpg", []byte("x")); err == nil {
		t.Fatal("saved without being recorded")
	}
	if n := kept(t, folder); n != 0 {
		t.Errorf("%d files left after a failure", n)
	}
	repository.failing = nil
	id, err := s.Save(ctx, r.person, Avatar, "image/jpeg", ".jpg", []byte("x"))
	if err != nil || kept(t, folder) != 1 {
		t.Fatal(err)
	}
	for range 2 { // deleting what is gone succeeds
		if err := s.Delete(ctx, id); err != nil {
			t.Fatal(err)
		}
	}
	if n := kept(t, folder); n != 0 {
		t.Errorf("%d files left after deleting", n)
	}
}

func TestCopyingEveryFileToAnotherStore(t *testing.T) {
	ctx := context.Background()
	from, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	to, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	records := &memory{files: map[uuid.UUID]File{}}
	s := &Service{Repository: records, Store: from, Logger: slog.New(slog.DiscardHandler)}
	// More than a page, so that the next is asked for.
	const many = copyPage + 3
	for i := range many {
		if _, err := s.Save(ctx, uuid.New(), Avatar, "image/png", ".png", []byte{byte(i), 1, 2}); err != nil {
			t.Fatal(err)
		}
	}
	done, err := s.Copy(ctx, from, to)
	if err != nil || done.Copied != many || done.Already != 0 || len(done.Missing) != 0 {
		t.Fatalf("%+v %v", done, err)
	}
	all, err := records.Stored(ctx, "", many)
	if err != nil {
		t.Fatal(err)
	}
	// One arrived broken, one is gone from the first store, and one is gone from both.
	if err := to.Put(ctx, all[0].Key, []byte("x")); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []struct {
		store storage.Store
		key   string
	}{{from, all[1].Key}, {from, all[2].Key}, {to, all[2].Key}} {
		if err := gone.store.Delete(ctx, gone.key); err != nil {
			t.Fatal(err)
		}
	}
	done, err = s.Copy(ctx, from, to)
	if err != nil || done.Copied != 1 || done.Already != many-2 || !slices.Equal(done.Missing, []string{all[2].Key}) {
		t.Fatalf("again: %d copied, %d there, %v missing, %v", done.Copied, done.Already, done.Missing, err)
	}
	if size, err := to.Size(ctx, all[0].Key); err != nil || size != 3 {
		t.Errorf("not repaired: %d %v", size, err)
	}
	// A file cut short where it comes from is not passed on as whole.
	if err := from.Put(ctx, all[3].Key, []byte("x")); err != nil {
		t.Fatal(err)
	}
	if err := to.Delete(ctx, all[3].Key); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Copy(ctx, from, to); err == nil || !strings.Contains(err.Error(), all[3].Key) {
		t.Errorf("%v", err)
	}
	if _, err := to.Size(ctx, all[3].Key); err == nil {
		t.Error("it was copied all the same")
	}
}

func (m *memory) TeamBytes(context.Context, uuid.UUID, *uuid.UUID) (int64, error) { return 0, nil }
