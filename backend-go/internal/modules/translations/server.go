package translations

// The server's own words, put into the language of whoever they are for.

import (
	"context"
	"regexp"
	"slices"
	"strings"
	"time"
)

// dictionary turns an English message into one language.
type dictionary struct {
	exact    map[string]string
	patterns []pattern
	until    time.Time
}

// pattern is a message with names filled into it, such as "You own {teams}, which others belong to.".
type pattern struct {
	form  *regexp.Regexp
	names []string
	value string
	fixed int // how much of it is fixed text: the more, the sooner it is tried
}

func compile(messages map[string]string) dictionary {
	d := dictionary{exact: map[string]string{}}
	for key, value := range messages {
		names := placeholder.FindAllString(key, -1)
		if names == nil {
			d.exact[key] = value
			continue
		}
		parts := placeholder.Split(key, -1)
		fixed := 0
		for i, part := range parts {
			fixed += len(part)
			parts[i] = regexp.QuoteMeta(part)
		}
		// A text that is nearly all filled in would match anything.
		if fixed < 4 {
			continue
		}
		d.patterns = append(d.patterns, pattern{
			form: regexp.MustCompile(`(?s)^` + strings.Join(parts, `(.+?)`) + `$`), names: names, value: value, fixed: fixed,
		})
	}
	slices.SortFunc(d.patterns, func(a, b pattern) int {
		if a.fixed != b.fixed {
			return b.fixed - a.fixed
		}
		return strings.Compare(a.value, b.value)
	})
	return d
}

// say translates a message; one it does not know it returns as it is.
func (d dictionary) say(message string) string {
	if value, ok := d.exact[message]; ok {
		return value
	}
	for _, p := range d.patterns {
		found := p.form.FindStringSubmatch(message)
		if found == nil {
			continue
		}
		filled := make([]string, 0, len(p.names)*2)
		for i, name := range p.names {
			// What was filled in may itself be a phrase the server knows.
			word := found[i+1]
			if translated, ok := d.exact[word]; ok {
				word = translated
			}
			filled = append(filled, name, word)
		}
		return strings.NewReplacer(filled...).Replace(p.value)
	}
	return message
}

// dictionaryFor returns the server's wording in a language, read again every so often.
func (s *Service) dictionaryFor(ctx context.Context, language string) (dictionary, error) {
	s.mu.Lock()
	d, ok := s.dictionaries[language]
	s.mu.Unlock()
	if ok && time.Now().Before(d.until) {
		return d, nil
	}
	messages, err := s.layer(ctx, Server, language)
	if err != nil {
		return dictionary{}, err
	}
	d = compile(messages)
	d.until = time.Now().Add(s.keep)
	s.mu.Lock()
	s.dictionaries[language] = d
	s.mu.Unlock()
	return d, nil
}

// Say puts one of the server's messages into a language. Where it cannot, the English stands.
func (s *Service) Say(ctx context.Context, language, message string) string {
	d, err := s.dictionaryFor(ctx, language)
	if err != nil {
		return message
	}
	return d.say(message)
}

// Known reports whether there is such a language, offered or not.
func (s *Service) Known(ctx context.Context, language string) (bool, error) {
	list, err := s.Languages(ctx)
	return slices.ContainsFunc(list, func(l Language) bool { return l.Code == language }), err
}
