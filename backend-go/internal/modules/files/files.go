// Package files keeps track of uploaded files: whose each is, and where its bytes are.
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"path"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"

	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/storage"
	"starterkit/internal/shared/principal"
)

// Kind is what a file is for.
type Kind string

const (
	Avatar   Kind = "avatar"
	TeamLogo Kind = "team_logo"
)

// File is an uploaded file. It is a person's or a team's, never both.
type File struct {
	ID          uuid.UUID
	OwnerID     *uuid.UUID
	TeamID      *uuid.UUID
	Kind        Kind
	Key         string
	ContentType string
	Size        int64
	CreatedAt   time.Time
}

// ErrNotFound means there is no such file.
var ErrNotFound = errors.New("no such file")

// Repository stores what is known about files.
type Repository interface {
	Insert(context.Context, File) error
	Get(context.Context, uuid.UUID) (File, error)
	// Delete returns the key the bytes were under.
	Delete(context.Context, uuid.UUID) (string, error)
	// TeamBytes sums the sizes of a team's files, one left out where except names it.
	TeamBytes(ctx context.Context, teamID uuid.UUID, except *uuid.UUID) (int64, error)
	// Stored lists files whose keys come after the one given, in their order, up to limit.
	Stored(ctx context.Context, after string, limit int) ([]Stored, error)
}

// Access decides who may see files.
type Access interface {
	// MaySeeFilesOf is asked about a person's files by someone else.
	MaySeeFilesOf(ctx context.Context, viewer, owner uuid.UUID) (bool, error)
	MaySeeTeamFiles(ctx context.Context, viewer, team uuid.UUID) (bool, error)
}

// Service keeps files.
type Service struct {
	Repository Repository
	Store      storage.Store
	Access     Access
	Logger     *slog.Logger
}

// Save stores a person's file. Inside a transaction that is then undone, the bytes remain unused in storage, which does
// no harm. extension is such as ".jpg".
func (s *Service) Save(ctx context.Context, owner uuid.UUID, kind Kind, contentType, extension string, data []byte) (uuid.UUID, error) {
	return s.save(ctx, File{OwnerID: &owner, Kind: kind, ContentType: contentType}, extension, data)
}

// SaveForTeam stores a team's file, on the same terms as Save.
func (s *Service) SaveForTeam(ctx context.Context, team uuid.UUID, kind Kind, contentType, extension string, data []byte) (uuid.UUID, error) {
	return s.save(ctx, File{TeamID: &team, Kind: kind, ContentType: contentType}, extension, data)
}

func (s *Service) save(ctx context.Context, file File, extension string, data []byte) (uuid.UUID, error) {
	id, err := uuid.NewV7()
	if err != nil {
		return uuid.Nil, fmt.Errorf("file id: %w", err)
	}
	file.ID, file.Size = id, int64(len(data))
	// A random name: it tells nothing of whose it is.
	file.Key = path.Join(string(file.Kind), uuid.NewString()+extension)
	if err := s.Store.Put(ctx, file.Key, data); err != nil {
		return uuid.Nil, fmt.Errorf("store file: %w", err)
	}
	if err := s.Repository.Insert(ctx, file); err != nil {
		s.discard(ctx, file.Key)
		return uuid.Nil, err
	}
	return id, nil
}

// TeamBytes is how much a team's files take, one of them left out where except names it.
func (s *Service) TeamBytes(ctx context.Context, teamID uuid.UUID, except *uuid.UUID) (int64, error) {
	return s.Repository.TeamBytes(ctx, teamID, except)
}

// Delete removes a file. Its bytes go once the change is committed. Deleting what is gone succeeds.
func (s *Service) Delete(ctx context.Context, id uuid.UUID) error {
	key, err := s.Repository.Delete(ctx, id)
	if errors.Is(err, ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	database.AfterCommit(ctx, func() { s.discard(ctx, key) })
	return nil
}

func (s *Service) discard(ctx context.Context, key string) {
	if err := s.Store.Delete(context.WithoutCancel(ctx), key); err != nil {
		s.Logger.WarnContext(ctx, "file left in storage", "key", key, "error", err.Error())
	}
}

// Serve answers GET /files/{fileId} to those who may see the file. Others are told there is nothing there.
func (s *Service) Serve(w http.ResponseWriter, r *http.Request) error {
	who, ok := principal.From(r.Context())
	if !ok {
		return httpx.Unauthorized()
	}
	id, err := uuid.Parse(chi.URLParam(r, "fileId"))
	if err != nil {
		return httpx.NotFound()
	}
	file, err := s.Repository.Get(r.Context(), id)
	if errors.Is(err, ErrNotFound) {
		return httpx.NotFound()
	}
	if err != nil {
		return err
	}
	allowed, err := s.maySee(r.Context(), who.UserID, file)
	if err != nil {
		return err
	}
	if !allowed {
		return httpx.NotFound()
	}
	content, err := s.Store.Open(r.Context(), file.Key)
	if errors.Is(err, storage.ErrNotFound) {
		return httpx.NotFound()
	}
	if err != nil {
		return err
	}
	defer func() { _ = content.Close() }()
	w.Header().Set("Content-Type", file.ContentType)
	// A new upload gets a new address, so a browser may keep this one; no shared cache may.
	w.Header().Set("Cache-Control", "private, max-age=86400, immutable")
	// Reading may fail only once the answer has started, when nothing can be said about it.
	_, _ = io.Copy(w, content)
	return nil
}

func (s *Service) maySee(ctx context.Context, viewer uuid.UUID, file File) (bool, error) {
	switch {
	case file.TeamID != nil:
		return s.Access.MaySeeTeamFiles(ctx, viewer, *file.TeamID)
	case file.OwnerID == nil:
		return false, nil
	case *file.OwnerID == viewer:
		return true, nil
	}
	return s.Access.MaySeeFilesOf(ctx, viewer, *file.OwnerID)
}

// URL is the address a file is served at.
func URL(id uuid.UUID) string { return "/api/v1/files/" + id.String() }
