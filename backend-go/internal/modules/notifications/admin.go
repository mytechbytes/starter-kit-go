package notifications

import (
	"context"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"starterkit/internal/modules/audit"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
)

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Editor changes the wording of messages. The routes ask for the platform's permission.
type Editor struct {
	TX         database.Transactor
	Repository TemplateRepository
	Name       AppName
	Auditor    Auditor
	Languages  Languages
	Responder  httpx.Responder
}

// language reads which language's wording a request is about: English unless it says.
func (e Editor) language(r *http.Request) (string, error) {
	language := r.URL.Query().Get("language")
	if language == "" {
		return Source, nil
	}
	known, err := e.Languages.Known(r.Context(), language)
	if err == nil && !known {
		return "", httpx.InvalidField("language", "Choose a language.")
	}
	return language, err
}

type wordingResponse struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

type variableResponse struct {
	Name    string `json:"name"`
	Example string `json:"example"`
}

// TemplateResponse is one message on one channel, as an administrator edits it.
type TemplateResponse struct {
	// Language is the one this wording is in.
	Language string   `json:"language"`
	Event    Event    `json:"event"`
	Channel  Channel  `json:"channel"`
	Category Category `json:"category"`
	Name     string   `json:"name"`
	// Subject and Body are the wording in use. Changed says an administrator wrote it.
	Subject   string             `json:"subject"`
	Body      string             `json:"body"`
	Changed   bool               `json:"changed"`
	UpdatedAt *time.Time         `json:"updatedAt"`
	BuiltIn   wordingResponse    `json:"builtIn"`
	Variables []variableResponse `json:"variables"`
	// Required are the placeholders the body cannot leave out.
	Required []string `json:"required"`
}

func templateResponse(d Definition, channel Channel, language string, override Override, changed bool, app string) TemplateResponse {
	// A language without wording of its own is written from the English.
	built, there := BuiltIn(d, channel, language)
	if !there {
		built = d.Wordings[channel]
	}
	out := TemplateResponse{
		Language: language,
		Event:    d.Event, Channel: channel, Category: d.Category, Name: d.Name, Subject: built.Subject, Body: built.Body,
		Changed: changed, BuiltIn: wordingResponse(built), Variables: []variableResponse{{Name: "App", Example: app}},
		Required: []string{},
	}
	if changed {
		out.Subject, out.Body, out.UpdatedAt = override.Subject, override.Body, &override.UpdatedAt
	}
	for name, example := range d.Variables {
		out.Variables = append(out.Variables, variableResponse{Name: name, Example: example})
	}
	slices.SortFunc(out.Variables, func(a, b variableResponse) int { return strings.Compare(a.Name, b.Name) })
	if channel != InApp {
		out.Required = append(out.Required, d.Keep...)
	}
	return out
}

// Routes adds the addresses under /admin/notification-templates.
func (e Editor) Routes(r chi.Router, read, update func(http.Handler) http.Handler) {
	handle := e.Responder.Handle
	const base = "/admin/notification-templates"
	r.With(read).Get(base, handle(e.list))
	r.With(update).Put(base+"/{event}/{channel}", handle(e.save))
	r.With(update).Delete(base+"/{event}/{channel}", handle(e.reset))
	r.With(update).Post(base+"/{event}/{channel}/preview", handle(e.preview))
}

func (e Editor) list(w http.ResponseWriter, r *http.Request) error {
	app, err := e.Name.WorkspaceName(r.Context())
	if err != nil {
		return err
	}
	language, err := e.language(r)
	if err != nil {
		return err
	}
	changed, err := e.Repository.Templates(r.Context(), language)
	if err != nil {
		return err
	}
	var items []TemplateResponse
	for _, d := range Definitions() {
		for _, channel := range d.Channels() {
			override, ok := changed[Key{d.Event, channel}]
			items = append(items, templateResponse(d, channel, language, override, ok, app))
		}
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"items": items})
	return nil
}

// named reads which message the path means.
func named(r *http.Request) (Definition, Channel, error) {
	definition, ok := DefinitionOf(Event(chi.URLParam(r, "event")))
	channel := Channel(chi.URLParam(r, "channel"))
	if _, uses := definition.Wordings[channel]; !ok || !uses {
		return definition, channel, httpx.NotFound()
	}
	return definition, channel, nil
}

type wordingRequest struct {
	Subject string `json:"subject"`
	Body    string `json:"body"`
}

// written reads wording from the request and checks it.
func written(r *http.Request) (Definition, Channel, Wording, error) {
	definition, channel, err := named(r)
	if err != nil {
		return definition, channel, Wording{}, err
	}
	var input wordingRequest
	if err := httpx.Decode(r, &input); err != nil {
		return definition, channel, Wording{}, err
	}
	wording, problems := Check(definition, channel, Wording(input))
	if len(problems) > 0 {
		return definition, channel, wording, httpx.Invalid(problems)
	}
	return definition, channel, wording, nil
}

func (e Editor) answer(w http.ResponseWriter, r *http.Request, definition Definition, channel Channel) error {
	app, err := e.Name.WorkspaceName(r.Context())
	if err != nil {
		return err
	}
	language, err := e.language(r)
	if err != nil {
		return err
	}
	override, changed, err := e.Repository.Template(r.Context(), Key{definition.Event, channel}, language)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, templateResponse(definition, channel, language, override, changed, app))
	return nil
}

func (e Editor) record(ctx context.Context, action string, definition Definition, channel Channel, language string) error {
	return e.Auditor.Record(ctx, audit.Entry{
		Category: audit.Admin, Action: action, TargetType: "notification_template",
		Metadata: map[string]any{"event": definition.Event, "channel": channel, "language": language},
	})
}

func (e Editor) save(w http.ResponseWriter, r *http.Request) error {
	definition, channel, wording, err := written(r)
	if err != nil {
		return err
	}
	who, err := caller(r)
	if err != nil {
		return err
	}
	language, err := e.language(r)
	if err != nil {
		return err
	}
	err = e.TX.InTx(r.Context(), func(ctx context.Context) error {
		if err := e.Repository.SaveTemplate(ctx, Key{definition.Event, channel}, language, wording, who.UserID); err != nil {
			return err
		}
		return e.record(ctx, "notification.template_changed", definition, channel, language)
	})
	if err != nil {
		return err
	}
	return e.answer(w, r, definition, channel)
}

func (e Editor) reset(w http.ResponseWriter, r *http.Request) error {
	definition, channel, err := named(r)
	if err != nil {
		return err
	}
	language, err := e.language(r)
	if err != nil {
		return err
	}
	err = e.TX.InTx(r.Context(), func(ctx context.Context) error {
		was, err := e.Repository.DeleteTemplate(ctx, Key{definition.Event, channel}, language)
		if err != nil || !was {
			return err
		}
		return e.record(ctx, "notification.template_reset", definition, channel, language)
	})
	if err != nil {
		return err
	}
	return e.answer(w, r, definition, channel)
}

func (e Editor) preview(w http.ResponseWriter, r *http.Request) error {
	definition, _, wording, err := written(r)
	if err != nil {
		return err
	}
	app, err := e.Name.WorkspaceName(r.Context())
	if err != nil {
		return err
	}
	filled, err := Preview(definition, wording, app)
	if err != nil {
		return err
	}
	httpx.JSON(w, http.StatusOK, wordingResponse(filled))
	return nil
}
