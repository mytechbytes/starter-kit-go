package notifications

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

	"starterkit/internal/platform/httpx"
	"starterkit/internal/platform/push"
	"starterkit/internal/shared/principal"
	"starterkit/internal/shared/requestmeta"
)

// Response is a notification as its owner sees it.
type Response struct {
	ID        uuid.UUID  `json:"id"`
	Category  Category   `json:"category"`
	Event     Event      `json:"event"`
	Title     string     `json:"title"`
	Body      string     `json:"body"`
	Link      *string    `json:"link"`
	TeamID    *uuid.UUID `json:"teamId"`
	Read      bool       `json:"read"`
	Archived  bool       `json:"archived"`
	CreatedAt time.Time  `json:"createdAt"`
}

type choiceResponse struct {
	Channel     Channel `json:"channel"`
	Enabled     bool    `json:"enabled"`
	Locked      bool    `json:"locked"`
	Unavailable bool    `json:"unavailable"`
}

type categoryResponse struct {
	Key         Category         `json:"key"`
	Label       string           `json:"label"`
	Description string           `json:"description"`
	Channels    []choiceResponse `json:"channels"`
}

// Handler answers the addresses of a person's own notifications.
type Handler struct {
	Center *Center
	Hub    *Hub
	// SessionRuns reports whether a sign-in still stands: an open stream ends with it.
	SessionRuns func(context.Context, uuid.UUID) (bool, error)
	// DeviceName says what a browser is from how it introduces itself.
	DeviceName func(userAgent string) string
	Responder  httpx.Responder
	// Heartbeat is how often an open stream says it is alive and asks whether the sign-in still stands; 0 for every
	// twenty seconds.
	Heartbeat time.Duration
}

// maxIDs is how many notifications one request can change.
const maxIDs = 100

// Routes adds the addresses under /notifications, each behind the guard for reading or for changing one's own.
func (h Handler) Routes(r chi.Router, read, update func(http.Handler) http.Handler) {
	handle := h.Responder.Handle
	r.With(read).Get("/notifications", handle(h.list))
	r.With(read).Get("/notifications/summary", handle(h.summary))
	for path, change := range map[string]Change{"read": MarkRead, "unread": MarkUnread, "archive": Archive, "restore": Restore, "delete": Delete} {
		r.With(update).Post("/notifications/"+path, handle(h.change(change)))
	}
	r.With(update).Post("/notifications/read-all", handle(h.readAll))
	r.With(read).Get("/notifications/preferences", handle(h.preferences))
	r.With(read).Get("/notifications/push", handle(h.pushState))
	r.With(update).Post("/notifications/push/devices", handle(h.register))
	r.With(update).Post("/notifications/push/refresh", handle(h.refresh))
	r.With(update).Delete("/notifications/push/devices/{deviceId}", handle(h.removeDevice))
	r.With(update).Put("/notifications/preferences", handle(h.choose))
}

// StreamRoute adds the address that stays open. It must not be behind a time limit.
func (h Handler) StreamRoute(r chi.Router, read func(http.Handler) http.Handler) {
	r.With(read).Get("/notifications/stream", h.Responder.Handle(h.stream))
}

func caller(r *http.Request) (principal.Principal, error) {
	who, ok := principal.From(r.Context())
	if !ok {
		return who, httpx.Unauthorized()
	}
	return who, nil
}

func (h Handler) list(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	params, err := httpx.ParseList(r, "-createdAt", "createdAt")
	if err != nil {
		return err
	}
	query := r.URL.Query()
	status := query.Get("status")
	if !slices.Contains([]string{"", "unread", "read", "archived", "all"}, status) {
		return httpx.InvalidField("status", "Choose one of: unread, read, archived, all.")
	}
	category := query.Get("category")
	if category != "" && !slices.ContainsFunc(Categories, func(c CategoryInfo) bool { return string(c.Key) == category }) &&
		category != string(AccountMessages) {
		return httpx.InvalidField("category", "There is no such category.")
	}
	words := []rune(strings.TrimSpace(query.Get("q")))
	found, total, err := h.Center.List(r.Context(), who.UserID, Query{
		Status: status, Category: category, Search: string(words[:min(len(words), 100)]), Descending: params.Descending,
		Limit: params.PageSize, Offset: params.Offset(),
	})
	if err != nil {
		return err
	}
	items := make([]Response, len(found))
	for i, n := range found {
		items[i] = Response{
			ID: n.ID, Category: n.Category, Event: n.Event, Title: n.Title, Body: n.Body, Link: n.Link, TeamID: n.TeamID,
			Read: n.ReadAt != nil, Archived: n.ArchivedAt != nil, CreatedAt: n.CreatedAt,
		}
	}
	httpx.JSON(w, http.StatusOK, httpx.NewList(items, total, params))
	return nil
}

func (h Handler) summary(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	unread, err := h.Center.Unread(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"unread": unread})
	return nil
}

type idsRequest struct {
	IDs []uuid.UUID `json:"ids"`
}

func (h Handler) change(change Change) httpx.Handler {
	return func(w http.ResponseWriter, r *http.Request) error {
		who, err := caller(r)
		if err != nil {
			return err
		}
		var input idsRequest
		if err := httpx.Decode(r, &input); err != nil {
			return err
		}
		if len(input.IDs) == 0 || len(input.IDs) > maxIDs {
			return httpx.InvalidField("ids", "Choose from 1 to 100 notifications.")
		}
		changed, err := h.Center.Change(r.Context(), who.UserID, change, input.IDs)
		if err != nil {
			return err
		}
		httpx.JSON(w, http.StatusOK, map[string]int{"changed": changed})
		return nil
	}
}

func (h Handler) readAll(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	changed, err := h.Center.ReadAll(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]int{"changed": changed})
	return nil
}

func (h Handler) answerPreferences(w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	categories, err := h.Center.Preferences(r.Context(), userID)
	if err != nil {
		return err
	}
	out := make([]categoryResponse, len(categories))
	for i, c := range categories {
		out[i] = categoryResponse{Key: c.Key, Label: c.Label, Description: c.Description}
		for _, choice := range c.Choices {
			out[i].Channels = append(out[i].Channels, choiceResponse(choice))
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"categories": out})
	return nil
}

func (h Handler) preferences(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	return h.answerPreferences(w, r, who.UserID)
}

type preferenceRequest struct {
	Changes []struct {
		Category Category `json:"category"`
		Channel  Channel  `json:"channel"`
		Enabled  bool     `json:"enabled"`
	} `json:"changes"`
}

func (h Handler) choose(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	var input preferenceRequest
	if err := httpx.Decode(r, &input); err != nil {
		return err
	}
	if len(input.Changes) == 0 || len(input.Changes) > 50 {
		return httpx.InvalidField("changes", "Send the choices that changed.")
	}
	preferences := make([]Preference, len(input.Changes))
	for i, c := range input.Changes {
		preferences[i] = Preference{Category: c.Category, Channel: c.Channel, Enabled: c.Enabled}
	}
	err = h.Center.Choose(r.Context(), who.UserID, preferences)
	var refused ErrNoSuchChoice
	if errors.As(err, &refused) {
		return httpx.InvalidField("changes", "One of these choices cannot be changed.")
	}
	if err != nil {
		return err
	}
	return h.answerPreferences(w, r, who.UserID)
}

type deviceResponse struct {
	ID        uuid.UUID `json:"id"`
	Name      string    `json:"name"`
	CreatedAt time.Time `json:"createdAt"`
	// Current marks the one this sign-in registered.
	Current bool `json:"current"`
}

type pushResponse struct {
	Available bool             `json:"available"`
	PublicKey string           `json:"publicKey"`
	Devices   []deviceResponse `json:"devices"`
}

func (h Handler) pushState(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	devices := h.Center.Devices
	out := pushResponse{Available: devices.Available(), Devices: []deviceResponse{}}
	if out.Available {
		out.PublicKey = devices.PublicKey
	}
	mine, err := devices.Mine(r.Context(), who.UserID)
	if err != nil {
		return err
	}
	for _, d := range mine {
		out.Devices = append(out.Devices, deviceResponse{
			ID: d.ID, Name: d.Name, CreatedAt: d.CreatedAt, Current: d.SessionID != nil && *d.SessionID == who.SessionID,
		})
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

// subscribe reads a browser's subscription and what to call the browser.
func (h Handler) subscribe(r *http.Request) (principal.Principal, push.Subscription, string, error) {
	var input push.Subscription
	who, err := caller(r)
	if err != nil {
		return who, input, "", err
	}
	if err := httpx.Decode(r, &input); err != nil {
		return who, input, "", err
	}
	name := ""
	if h.DeviceName != nil {
		name = h.DeviceName(requestmeta.From(r.Context()).UserAgent)
	}
	return who, input, name, nil
}

func (h Handler) register(w http.ResponseWriter, r *http.Request) error {
	who, subscription, name, err := h.subscribe(r)
	if err != nil {
		return err
	}
	if err := h.Center.Devices.Register(r.Context(), who.UserID, who.SessionID, subscription, name); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

func (h Handler) refresh(w http.ResponseWriter, r *http.Request) error {
	who, subscription, name, err := h.subscribe(r)
	if err != nil {
		return err
	}
	registered, err := h.Center.Devices.Refresh(r.Context(), who.UserID, who.SessionID, subscription, name)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, map[string]bool{"registered": registered})
	return nil
}

func (h Handler) removeDevice(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	id, err := uuid.Parse(chi.URLParam(r, "deviceId"))
	if err != nil {
		return httpx.NotFound()
	}
	if err := h.Center.Devices.Remove(r.Context(), who.UserID, id); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// How an open stream behaves. It is closed now and then, so that the browser comes back with a fresh sign-in.
const (
	heartbeat      = 20 * time.Second
	streamLifetime = 5 * time.Minute
	writeWait      = 10 * time.Second
)

// stream answers GET /notifications/stream with Server-Sent Events: "changed" whenever the caller's notifications do.
func (h Handler) stream(w http.ResponseWriter, r *http.Request) error {
	who, err := caller(r)
	if err != nil {
		return err
	}
	changes, done, err := h.Hub.Listen(who.UserID)
	if errors.Is(err, ErrTooManyListeners) {
		return httpx.TooMany(time.Minute)
	}
	if err != nil {
		return err
	}
	defer done()

	control := http.NewResponseController(w)
	write := func(text string) bool {
		// The server's limit on writing is for answers that end; each part of this one has its own.
		if err := control.SetWriteDeadline(time.Now().Add(writeWait)); err != nil && !errors.Is(err, http.ErrNotSupported) {
			return false
		}
		if _, err := io.WriteString(w, text); err != nil {
			return false
		}
		return control.Flush() == nil
	}
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	// A proxy would otherwise hold the events back until it had many.
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	if !write("retry: 5000\n\nevent: ready\ndata: {}\n\n") {
		return nil
	}

	every := h.Heartbeat
	if every == 0 {
		every = heartbeat
	}
	beat := time.NewTicker(every)
	defer beat.Stop()
	end := time.NewTimer(streamLifetime)
	defer end.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case <-end.C:
			return nil
		case _, open := <-changes:
			if !open || !write("event: changed\ndata: {}\n\n") {
				return nil
			}
		case <-beat.C:
			runs, err := h.SessionRuns(r.Context(), who.SessionID)
			if err != nil || !runs || !write(": still here\n\n") {
				return nil
			}
		}
	}
}
