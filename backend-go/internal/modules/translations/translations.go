// Package translations keeps the languages the application is offered in and the wording in each: what ships with the
// program, and what administrators change or add. It serves the wording to the web screens and to a mobile
// application, and puts the server's own messages into the caller's language.
package translations

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"

	"starterkit/internal/modules/audit"
	"starterkit/internal/modules/rbac"
	"starterkit/internal/modules/translations/catalogue"
	"starterkit/internal/platform/database"
	"starterkit/internal/platform/httpx"
	"starterkit/internal/shared/principal"
)

// What guards the wording.
const (
	Read   rbac.Permission = "platform:translations.translation.read"
	Update rbac.Permission = "platform:translations.translation.update"
)

// Platforms are the programs that read wording.
const (
	Web    = "web"
	Mobile = "mobile"
	Server = "server"
)

// Platforms lists them.
var Platforms = []string{Web, Mobile, Server}

// Source is the language the program is written in: what is shown where a translation is missing.
const Source = "en"

// Limits on what can be written.
const (
	MaxKey    = 600
	MaxValue  = 2000
	MaxImport = 3000
)

// Language is one the application can be offered in.
type Language struct {
	Code string `json:"code"`
	// Name is in English, NativeName as its readers write it.
	Name       string `json:"name"`
	NativeName string `json:"nativeName"`
	Enabled    bool   `json:"enabled"`
}

// Entry is wording an administrator changed or added.
type Entry struct {
	Platform, Language, Key, Value string
	UpdatedBy                      *uuid.UUID
	UpdatedAt                      time.Time
}

// ErrLanguageExists means a language of that code is there already.
var ErrLanguageExists = errors.New("there is a language of that code")

// Repository stores languages and changed wording.
type Repository interface {
	Languages(context.Context) ([]Language, error)
	// Add returns ErrLanguageExists on a clash.
	Add(context.Context, Language) error
	// Change reports whether there was such a language.
	Change(context.Context, Language) (bool, error)
	Entries(ctx context.Context, platform, language string) ([]Entry, error)
	// Keys returns the keys of a platform that have changed or added wording in any language.
	Keys(ctx context.Context, platform string) ([]string, error)
	Set(context.Context, Entry) error
	Delete(ctx context.Context, platform, language, key string) (bool, error)
	// DeleteKey removes a key's wording in every language.
	DeleteKey(ctx context.Context, platform, key string) (bool, error)
}

// Auditor records changes.
type Auditor interface {
	Record(context.Context, audit.Entry) error
}

// Service holds the rules for languages and wording.
type Service struct {
	tx         database.Transactor
	repository Repository
	auditor    Auditor
	built      catalogue.Built
	// How long the server's own wording is kept before it is read again, so that a change made on another instance
	// arrives.
	keep time.Duration
	// told, if set, hears of every change, so that other instances read afresh too.
	told func(context.Context)

	mu           sync.Mutex
	dictionaries map[string]dictionary
	known        []Language
	knownUntil   time.Time
}

// NewService returns a Service with the wording that ships with the program, and with that of its modules.
func NewService(tx database.Transactor, repository Repository, auditor Auditor, modules ...fs.FS) (*Service, error) {
	built, err := catalogue.Load(modules...)
	if err != nil {
		return nil, err
	}
	return &Service{
		tx: tx, repository: repository, auditor: auditor, built: built, keep: 15 * time.Second,
		dictionaries: map[string]dictionary{},
	}, nil
}

// OnChange has told called after every change.
func (s *Service) OnChange(told func(context.Context)) { s.told = told }

// afresh forgets what is held, here and, through told, everywhere.
func (s *Service) afresh(ctx context.Context) {
	s.Forget()
	if s.told != nil {
		s.told(ctx)
	}
}

// Forget makes the next use read the wording again.
func (s *Service) Forget() {
	s.mu.Lock()
	defer s.mu.Unlock()
	clear(s.dictionaries)
	s.known = nil
}

// Languages returns every language, English first.
func (s *Service) Languages(ctx context.Context) ([]Language, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.known != nil && time.Now().Before(s.knownUntil) {
		return slices.Clone(s.known), nil
	}
	list, err := s.repository.Languages(ctx)
	if err != nil {
		return nil, err
	}
	s.known, s.knownUntil = list, time.Now().Add(s.keep)
	return slices.Clone(list), nil
}

// Offered returns the codes of the languages people may choose.
func (s *Service) Offered(ctx context.Context) ([]string, error) {
	list, err := s.Languages(ctx)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, l := range list {
		if l.Enabled {
			out = append(out, l.Code)
		}
	}
	return out, nil
}

// Choose returns the first offered language among those a caller accepts, written as an Accept-Language header is;
// otherwise English.
func (s *Service) Choose(ctx context.Context, accepted string) string {
	offered, err := s.Offered(ctx)
	if err != nil {
		return Source
	}
	for _, part := range strings.Split(accepted, ",") {
		tag, _, _ := strings.Cut(strings.TrimSpace(part), ";")
		if slices.Contains(offered, tag) {
			return tag
		}
		base, _, _ := strings.Cut(tag, "-")
		if slices.Contains(offered, base) {
			return base
		}
	}
	return Source
}

func (s *Service) language(ctx context.Context, code string) (Language, error) {
	list, err := s.Languages(ctx)
	if err != nil {
		return Language{}, err
	}
	at := slices.IndexFunc(list, func(l Language) bool { return l.Code == code })
	if at < 0 {
		return Language{}, httpx.NotFound()
	}
	return list[at], nil
}

var codeForm = regexp.MustCompile(`^[a-z]{2,3}(-[A-Z]{2})?$`)

func checkNames(l *Language) map[string]string {
	problems := map[string]string{}
	for name, value := range map[string]*string{"name": &l.Name, "nativeName": &l.NativeName} {
		*value = strings.TrimSpace(*value)
		if n := utf8.RuneCountInString(*value); n == 0 || n > 60 {
			problems[name] = "Enter a name of at most 60 characters."
		}
	}
	return problems
}

// AddLanguage adds a language, switched off until its wording is ready.
func (s *Service) AddLanguage(ctx context.Context, l Language) error {
	problems := checkNames(&l)
	l.Code, l.Enabled = strings.TrimSpace(l.Code), false
	if !codeForm.MatchString(l.Code) {
		problems["code"] = "Enter a language code such as ta or pt-BR."
	}
	if len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	defer s.afresh(ctx)
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		if err := s.repository.Add(ctx, l); errors.Is(err, ErrLanguageExists) {
			return httpx.InvalidField("code", "This language is there already.")
		} else if err != nil {
			return err
		}
		return s.record(ctx, "language.added", map[string]any{"language": l.Code})
	})
}

// ChangeLanguage renames a language, or offers it or stops offering it. defaultLanguage is the one new accounts get,
// which must stay offered.
func (s *Service) ChangeLanguage(ctx context.Context, l Language, defaultLanguage string) error {
	if problems := checkNames(&l); len(problems) > 0 {
		return httpx.Invalid(problems)
	}
	if !l.Enabled && l.Code == Source {
		return httpx.Conflict("English is what everything falls back to. It stays on.")
	}
	if !l.Enabled && l.Code == defaultLanguage {
		return httpx.Conflict("This is the language new accounts get. Choose another in the workspace settings first.")
	}
	defer s.afresh(ctx)
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		found, err := s.repository.Change(ctx, l)
		if err != nil {
			return err
		}
		if !found {
			return httpx.NotFound()
		}
		return s.record(ctx, "language.changed", map[string]any{"language": l.Code, "enabled": l.Enabled})
	})
}

func (s *Service) record(ctx context.Context, action string, metadata map[string]any) error {
	return s.auditor.Record(ctx, audit.Entry{Category: audit.Admin, Action: action, TargetType: "translation", Metadata: metadata})
}

// builtKeys are the keys a platform's program asks for: those of any of its shipped files.
func (s *Service) builtKeys(platform string) map[string]bool {
	keys := map[string]bool{}
	for _, messages := range s.built[platform] {
		for key := range messages {
			keys[key] = true
		}
	}
	return keys
}

// shipped is a key's wording in a language as it comes with the program, if it does. In the source language a key
// without a file entry is its own wording.
func (s *Service) shipped(platform, language, key string, known map[string]bool) (string, bool) {
	if value, ok := s.built[platform][language][key]; ok {
		return value, true
	}
	if language == Source && platform != Mobile && known[key] {
		return key, true
	}
	return "", false
}

func (s *Service) changed(ctx context.Context, platform, language string) (map[string]Entry, error) {
	list, err := s.repository.Entries(ctx, platform, language)
	if err != nil {
		return nil, err
	}
	out := make(map[string]Entry, len(list))
	for _, e := range list {
		out[e.Key] = e
	}
	return out, nil
}

// layer is what one platform has to say in one language: shipped wording with changes over it.
func (s *Service) layer(ctx context.Context, platform, language string) (map[string]string, error) {
	out := map[string]string{}
	maps.Copy(out, s.built[platform][language])
	changes, err := s.changed(ctx, platform, language)
	if err != nil {
		return nil, err
	}
	for key, e := range changes {
		out[key] = e.Value
	}
	return out, nil
}

// Messages is the wording a program shows in a language: the English, with the language's own over it. The web and
// mobile programs also get the server's, as the server answers with words of its own. A language not offered is not
// found.
func (s *Service) Messages(ctx context.Context, platform, language string) (map[string]string, error) {
	if platform != Web && platform != Mobile {
		return nil, httpx.NotFound()
	}
	l, err := s.language(ctx, language)
	if err != nil {
		return nil, err
	}
	if !l.Enabled {
		return nil, httpx.NotFound()
	}
	out := map[string]string{}
	for _, tongue := range []string{Source, language} {
		for _, from := range []string{Server, platform} {
			layer, err := s.layer(ctx, from, tongue)
			if err != nil {
				return nil, err
			}
			maps.Copy(out, layer)
		}
		if language == Source {
			break
		}
	}
	return out, nil
}

// Row is one key as administrators see it.
type Row struct {
	Key string `json:"key"`
	// English is what the key says in English now.
	English string `json:"english"`
	// Value is what is shown in the language; empty if nothing is, and the English shows instead.
	Value string `json:"value"`
	// Shipped is the wording that comes with the program, if any.
	Shipped string `json:"shipped"`
	// State is "shipped", "changed", "added" or "missing".
	State     string     `json:"state"`
	UpdatedAt *time.Time `json:"updatedAt"`
}

// The states a Row can be in.
var States = []string{"shipped", "changed", "added", "missing"}

// Rows returns every key of a platform in a language, in order.
func (s *Service) Rows(ctx context.Context, platform, language string) ([]Row, error) {
	if !slices.Contains(Platforms, platform) {
		return nil, httpx.InvalidField("platform", "Choose web, mobile or server.")
	}
	if _, err := s.language(ctx, language); err != nil {
		return nil, err
	}
	known := s.builtKeys(platform)
	added, err := s.repository.Keys(ctx, platform)
	if err != nil {
		return nil, err
	}
	all := maps.Clone(known)
	for _, key := range added {
		all[key] = true
	}
	changes, err := s.changed(ctx, platform, language)
	if err != nil {
		return nil, err
	}
	english := changes
	if language != Source {
		if english, err = s.changed(ctx, platform, Source); err != nil {
			return nil, err
		}
	}
	rows := make([]Row, 0, len(all))
	for _, key := range slices.Sorted(maps.Keys(all)) {
		row := Row{Key: key, English: key}
		if e, ok := english[key]; ok {
			row.English = e.Value
		} else if value, ok := s.shipped(platform, Source, key, known); ok {
			row.English = value
		}
		row.Shipped, _ = s.shipped(platform, language, key, known)
		change, isChanged := changes[key]
		switch {
		case isChanged && known[key] && row.Shipped != "":
			row.State = "changed"
		case isChanged:
			row.State = "added"
		case row.Shipped != "":
			row.State = "shipped"
		default:
			row.State = "missing"
		}
		row.Value = row.Shipped
		if isChanged {
			row.Value, row.UpdatedAt = change.Value, &change.UpdatedAt
		}
		rows = append(rows, row)
	}
	return rows, nil
}

var placeholder = regexp.MustCompile(`\{[A-Za-z][A-Za-z0-9]*\}`)

// placeholders are the names filled into a text, such as {name}, in order.
func placeholders(text string) []string {
	found := placeholder.FindAllString(text, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

// check says what is wrong with wording for a key whose English is given.
func check(key, english, value string) string {
	switch {
	case value == "":
		return "Enter the wording."
	case utf8.RuneCountInString(value) > MaxValue:
		return "Use at most 2,000 characters."
	}
	wanted, got := placeholders(english), placeholders(value)
	if !slices.Equal(wanted, got) {
		if len(wanted) == 0 {
			return "This wording has nothing to fill in: remove the names in braces."
		}
		return "Keep exactly these, as they are filled in: " + strings.Join(wanted, " ")
	}
	return ""
}

// Set writes wording for one key.
func (s *Service) Set(ctx context.Context, platform, language, key, value string) error {
	_, problems, err := s.write(ctx, platform, language, map[string]string{key: value})
	if err != nil {
		return err
	}
	for _, problem := range problems {
		return httpx.InvalidField("value", problem)
	}
	return nil
}

// Import writes wording for many keys: all of them, or none if any is wrong. It returns how many.
func (s *Service) Import(ctx context.Context, platform, language string, messages map[string]string) (int, error) {
	if len(messages) == 0 || len(messages) > MaxImport {
		return 0, httpx.InvalidField("messages", "Send 1 to 3,000 entries.")
	}
	n, problems, err := s.write(ctx, platform, language, messages)
	if err != nil {
		return 0, err
	}
	for _, key := range slices.Sorted(maps.Keys(problems)) {
		return 0, httpx.InvalidField("messages", "Nothing was imported. "+key+": "+problems[key])
	}
	return n, nil
}

// write checks every entry and, if all are right, stores them. Only a mobile application's wording may bring keys of
// its own: the web screens and the server ask for theirs alone.
func (s *Service) write(ctx context.Context, platform, language string, messages map[string]string) (int, map[string]string, error) {
	rows, err := s.Rows(ctx, platform, language)
	if err != nil {
		return 0, nil, err
	}
	english := make(map[string]string, len(rows))
	for _, row := range rows {
		english[row.Key] = row.English
	}
	who, _ := principal.From(ctx)
	built := s.builtKeys(platform)
	problems := map[string]string{}
	entries := make([]Entry, 0, len(messages))
	for _, key := range slices.Sorted(maps.Keys(messages)) {
		value := strings.TrimSpace(messages[key])
		source, known := english[key]
		switch {
		case !known && platform != Mobile:
			problems[key] = "The program has no such text."
			continue
		case !known && (strings.TrimSpace(key) != key || key == "" || utf8.RuneCountInString(key) > MaxKey):
			problems[key] = "Use a key of at most 600 characters, without spaces around it."
			continue
		case !known:
			// A new key says in English what it is first given, or is shown by its name until it is.
			source = value
		}
		// The English may change what it fills in only as far as the program provides: the shipped text decides.
		if shipped, ok := s.shipped(platform, Source, key, built); ok {
			source = shipped
		} else if language == Source {
			source = value
		}
		if problem := check(key, source, value); problem != "" {
			problems[key] = problem
			continue
		}
		entries = append(entries, Entry{Platform: platform, Language: language, Key: key, Value: value, UpdatedBy: &who.UserID})
	}
	if len(problems) > 0 {
		return 0, problems, nil
	}
	defer s.afresh(ctx)
	err = s.tx.InTx(ctx, func(ctx context.Context) error {
		for _, e := range entries {
			if err := s.repository.Set(ctx, e); err != nil {
				return err
			}
		}
		metadata := map[string]any{"platform": platform, "language": language, "count": len(entries)}
		if len(entries) == 1 {
			metadata["key"] = entries[0].Key
		}
		return s.record(ctx, "translation.changed", metadata)
	})
	return len(entries), nil, err
}

// Reset removes a change, so that the shipped wording shows again. With no language it removes a key that was added,
// in every language.
func (s *Service) Reset(ctx context.Context, platform, language, key string) error {
	if !slices.Contains(Platforms, platform) {
		return httpx.InvalidField("platform", "Choose web, mobile or server.")
	}
	if language == "" && s.builtKeys(platform)[key] {
		return httpx.Conflict("This text comes with the program. It can be reset in one language at a time, not removed.")
	}
	defer s.afresh(ctx)
	return s.tx.InTx(ctx, func(ctx context.Context) error {
		var found bool
		var err error
		if language == "" {
			found, err = s.repository.DeleteKey(ctx, platform, key)
		} else {
			found, err = s.repository.Delete(ctx, platform, language, key)
		}
		if err != nil || !found {
			return err
		}
		return s.record(ctx, "translation.reset", map[string]any{"platform": platform, "language": language, "key": key})
	})
}
