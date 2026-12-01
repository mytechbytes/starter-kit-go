package translations

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/platform/httpx"
)

// Defaults says which language new accounts get.
type Defaults interface {
	Regional(context.Context) (timezone, language string, err error)
}

// Handler answers the addresses of languages and wording.
type Handler struct {
	Service   *Service
	Defaults  Defaults
	Responder httpx.Responder
	// Guard requires a permission.
	Guard func(permission string) func(http.Handler) http.Handler
}

// PublicRoutes adds the addresses anyone may read, as a sign-in screen is worded too.
func (h Handler) PublicRoutes(r chi.Router) {
	handle := h.Responder.Handle
	r.Get("/i18n/languages", handle(h.offered))
	r.Get("/i18n/{platform}/{language}", handle(h.messages))
}

// AdminRoutes adds the administrators' addresses. Imports are larger than other requests: upload must allow for it.
func (h Handler) AdminRoutes(r chi.Router) {
	handle := h.Responder.Handle
	read, update := h.Guard(string(Read)), h.Guard(string(Update))
	r.With(read).Get("/admin/i18n/languages", handle(h.languages))
	r.With(update).Post("/admin/i18n/languages", handle(h.add))
	r.With(update).Patch("/admin/i18n/languages/{code}", handle(h.change))
	r.With(read).Get("/admin/i18n/translations", handle(h.rows))
	r.With(read).Get("/admin/i18n/translations/export", handle(h.export))
	r.With(update).Put("/admin/i18n/translations", handle(h.set))
	r.With(update).Post("/admin/i18n/translations/reset", handle(h.reset))
	r.With(update).Post("/admin/i18n/translations/import", handle(h.importMany))
}

type offeredLanguage struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	NativeName string `json:"nativeName"`
}

type offeredResponse struct {
	Languages []offeredLanguage `json:"languages"`
	// Default is the language new accounts get.
	Default string `json:"default"`
}

func (h Handler) offered(w http.ResponseWriter, r *http.Request) error {
	list, err := h.Service.Languages(r.Context())
	if err != nil {
		return err
	}
	_, preferred, err := h.Defaults.Regional(r.Context())
	if err != nil {
		return err
	}
	out := offeredResponse{Languages: []offeredLanguage{}, Default: preferred}
	for _, l := range list {
		if l.Enabled {
			out.Languages = append(out.Languages, offeredLanguage{Code: l.Code, Name: l.Name, NativeName: l.NativeName})
		}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type messagesResponse struct {
	Platform string            `json:"platform"`
	Language string            `json:"language"`
	Messages map[string]string `json:"messages"`
}

// messages answers with a program's wording. It may be kept, and asked after with If-None-Match: it is 304 while
// nothing has changed.
func (h Handler) messages(w http.ResponseWriter, r *http.Request) error {
	platform, language := chi.URLParam(r, "platform"), chi.URLParam(r, "language")
	messages, err := h.Service.Messages(r.Context(), platform, language)
	if err != nil {
		return err
	}
	body := messagesResponse{Platform: platform, Language: language, Messages: messages}
	encoded, err := json.Marshal(body)
	if err != nil {
		return err
	}
	sum := sha256.Sum256(encoded)
	tag := `"` + hex.EncodeToString(sum[:16]) + `"`
	w.Header().Set("ETag", tag)
	// Kept by whoever asked, but asked after each time, so that a change shows at once.
	w.Header().Set("Cache-Control", "no-cache")
	if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, tag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	httpx.JSON(w, http.StatusOK, body)
	return nil
}

// LanguageRow is a language as administrators see it.
type LanguageRow struct {
	Language
	// Translated and Total count the keys of each platform that have wording in the language.
	Progress []Progress `json:"progress"`
}

// Progress is how much of one platform's wording a language has.
type Progress struct {
	Platform   string `json:"platform"`
	Translated int    `json:"translated"`
	Total      int    `json:"total"`
}

type languagesResponse struct {
	Items []LanguageRow `json:"items"`
}

func (h Handler) languages(w http.ResponseWriter, r *http.Request) error {
	list, err := h.Service.Languages(r.Context())
	if err != nil {
		return err
	}
	out := languagesResponse{Items: make([]LanguageRow, len(list))}
	for i, l := range list {
		row := LanguageRow{Language: l}
		for _, platform := range Platforms {
			rows, err := h.Service.Rows(r.Context(), platform, l.Code)
			if err != nil {
				return err
			}
			p := Progress{Platform: platform, Total: len(rows)}
			for _, one := range rows {
				if one.State != "missing" {
					p.Translated++
				}
			}
			row.Progress = append(row.Progress, p)
		}
		out.Items[i] = row
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type languageRequest struct {
	Code       string `json:"code"`
	Name       string `json:"name"`
	NativeName string `json:"nativeName"`
}

func (h Handler) add(w http.ResponseWriter, r *http.Request) error {
	var in languageRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.Service.AddLanguage(r.Context(), Language{Code: in.Code, Name: in.Name, NativeName: in.NativeName}); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type languageChange struct {
	Name       string `json:"name"`
	NativeName string `json:"nativeName"`
	Enabled    bool   `json:"enabled"`
}

func (h Handler) change(w http.ResponseWriter, r *http.Request) error {
	var in languageChange
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	_, preferred, err := h.Defaults.Regional(r.Context())
	if err != nil {
		return err
	}
	l := Language{Code: chi.URLParam(r, "code"), Name: in.Name, NativeName: in.NativeName, Enabled: in.Enabled}
	if err := h.Service.ChangeLanguage(r.Context(), l, preferred); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

// filtered returns the rows a request asks for.
func (h Handler) filtered(r *http.Request) ([]Row, error) {
	query := r.URL.Query()
	rows, err := h.Service.Rows(r.Context(), query.Get("platform"), query.Get("language"))
	if err != nil {
		return nil, err
	}
	state := query.Get("state")
	if state != "" && !slices.Contains(States, state) {
		return nil, httpx.InvalidField("state", "Choose one of: shipped, changed, added, missing.")
	}
	words := strings.ToLower(strings.TrimSpace(query.Get("q")))
	return slices.DeleteFunc(rows, func(row Row) bool {
		return (state != "" && row.State != state) || (words != "" &&
			!strings.Contains(strings.ToLower(row.Key), words) && !strings.Contains(strings.ToLower(row.English), words) &&
			!strings.Contains(strings.ToLower(row.Value), words))
	}), nil
}

func (h Handler) rows(w http.ResponseWriter, r *http.Request) error {
	params, err := httpx.ParseList(r, "key")
	if err != nil {
		return err
	}
	rows, err := h.filtered(r)
	if err != nil {
		return err
	}
	if params.Descending {
		slices.Reverse(rows)
	}
	from := min(params.Offset(), len(rows))
	to := min(from+params.PageSize, len(rows))
	httpx.JSON(w, http.StatusOK, httpx.NewList(rows[from:to], len(rows), params))
	return nil
}

type bulk struct {
	Platform string            `json:"platform"`
	Language string            `json:"language"`
	Messages map[string]string `json:"messages"`
}

// export answers with the wording a language has, in the form import takes.
func (h Handler) export(w http.ResponseWriter, r *http.Request) error {
	rows, err := h.filtered(r)
	if err != nil {
		return err
	}
	out := bulk{Platform: r.URL.Query().Get("platform"), Language: r.URL.Query().Get("language"), Messages: map[string]string{}}
	for _, row := range rows {
		if row.Value != "" {
			out.Messages[row.Key] = row.Value
		}
	}
	httpx.JSON(w, http.StatusOK, out)
	return nil
}

type setRequest struct {
	Platform string `json:"platform"`
	Language string `json:"language"`
	Key      string `json:"key"`
	Value    string `json:"value"`
}

func (h Handler) set(w http.ResponseWriter, r *http.Request) error {
	var in setRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.Service.Set(r.Context(), in.Platform, in.Language, in.Key, in.Value); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type resetRequest struct {
	Platform string `json:"platform"`
	// Language, if empty, removes an added key from every language.
	Language string `json:"language"`
	Key      string `json:"key"`
}

func (h Handler) reset(w http.ResponseWriter, r *http.Request) error {
	var in resetRequest
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	if err := h.Service.Reset(r.Context(), in.Platform, in.Language, in.Key); err != nil {
		return err
	}
	httpx.NoContent(w)
	return nil
}

type importResponse struct {
	Imported int `json:"imported"`
}

func (h Handler) importMany(w http.ResponseWriter, r *http.Request) error {
	var in bulk
	if err := httpx.Decode(r, &in); err != nil {
		return err
	}
	n, err := h.Service.Import(r.Context(), in.Platform, in.Language, in.Messages)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, importResponse{Imported: n})
	return nil
}
