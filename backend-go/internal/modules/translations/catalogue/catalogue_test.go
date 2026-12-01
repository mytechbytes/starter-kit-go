package catalogue_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	"starterkit/internal/installed"
	"starterkit/internal/modules/translations/catalogue"
)

var placeholder = regexp.MustCompile(`\{[A-Za-z][A-Za-z0-9]*\}`)

func names(text string) []string {
	found := placeholder.FindAllString(text, -1)
	slices.Sort(found)
	return slices.Compact(found)
}

func TestEveryTranslationFillsInTheSameNames(t *testing.T) {
	built, err := catalogue.Load(installed.Words()...)
	if err != nil {
		t.Fatal(err)
	}
	for platform, languages := range built {
		for language, messages := range languages {
			for key, value := range messages {
				// The web screens and the server use the English as the key; the mobile app keeps its English apart.
				english := key
				if platform == "mobile" {
					english = built[platform]["en"][key]
				}
				if value == "" || !slices.Equal(names(english), names(value)) {
					t.Errorf("%s.%s %q = %q", platform, language, key, value)
				}
			}
		}
	}
}

// Sentences the server holds that are not said to people in the screens' language: database text, device names, the column names of the audit log's file (English, as programs
// read them), and text joined from names alone.
var unsaid = []string{
	"INCOMPLETE: the file could not be finished after {x} entries", "On (id)", "On (type)", "When (UTC)", "Who (id)",
	"Bearer {token}", "Invoice {number}", "Mac OS X", "NOT invitation", "Samsung Internet", "Text message to {to}",
	// The header that signs a report to the error tracking service.
	"Sentry sentry_version=7, sentry_client=starterkit/1.0, sentry_key={x}",
	// Labels the encryption of a pushed notification is derived with, as its standard writes them.
	"WebPush: info\x00{x}{x}", "Content-Encoding: aes128gcm\x00", "Content-Encoding: nonce\x00",
	// What a payment provider is told a payment is for.
	"Invoice {number} — {team}",
	// The header that signs a request to object storage.
	"AWS4-HMAC-SHA256 Credential={x}/{x},SignedHeaders={x},Signature={x}",
}

var onlyNames = regexp.MustCompile(`^(\{[A-Za-z0-9]+\}|[^A-Za-z]|'s team| plan| on )+$`)

var notSentence = regexp.MustCompile(`^(SELECT|INSERT|UPDATE|DELETE|GRANT|REVOKE|CREATE|WHERE|ORDER|LIMIT|FROM) |^(GET|POST|PUT|PATCH) /|COALESCE|ILIKE|ORDER BY|\n\t|^\$|=\s*\$|%w`)

func sentence(s string) bool {
	first := []rune(s)
	return len(s) >= 4 && (strings.Contains(s, " ") || strings.HasSuffix(s, ".")) &&
		(unicode.IsUpper(first[0]) || first[0] == '{') && !notSentence.MatchString(s) && !onlyNames.MatchString(s)
}

var verb = regexp.MustCompile(`%[0-9.]*[sdvq]`)

// shape is a sentence with whatever is filled into it left open, so that it compares with a key however it names them.
func shape(s string) string {
	return placeholder.ReplaceAllString(verb.ReplaceAllString(s, "{x}"), "{}")
}

func literal(e ast.Expr) (string, bool) {
	b, ok := e.(*ast.BasicLit)
	if !ok || b.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(b.Value)
	return s, err == nil
}

// joined reads "a " + x + " b" as "a {x} b".
func joined(e ast.Expr) (string, bool) {
	if s, ok := literal(e); ok {
		return s, true
	}
	b, ok := e.(*ast.BinaryExpr)
	if !ok || b.Op != token.ADD {
		return "", false
	}
	left, lok := joined(b.X)
	right, rok := joined(b.Y)
	if !lok {
		left = "{x}"
	}
	if !rok {
		right = "{x}"
	}
	return left + right, lok || rok
}

// Every sentence the server can say to someone has its Hindi: a new one fails here until it is given one.
func TestEveryServerSentenceHasHindi(t *testing.T) {
	built, err := catalogue.Load(installed.Words()...)
	if err != nil {
		t.Fatal(err)
	}
	known := map[string]bool{}
	for key := range built["server"]["hi"] {
		known[shape(key)] = true
	}
	for _, text := range unsaid {
		known[shape(text)] = true
	}
	quiet := map[string]bool{"errors": true, "log": true, "slog": true, "regexp": true}
	logging := map[string]bool{
		"Info": true, "Warn": true, "Error": true, "Debug": true, "ErrorContext": true, "WarnContext": true, "InfoContext": true,
		"LogAttrs": true, "Errorf": true, "Exec": true, "Query": true, "QueryRow": true, "MustCompile": true, "Format": true, "Parse": true,
	}
	checked := 0
	err = filepath.WalkDir("../../..", func(path string, d fs.DirEntry, err error) error {
		slashed := filepath.ToSlash(path)
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") ||
			strings.HasSuffix(path, ".sql.go") || strings.Contains(slashed, "testsupport") || strings.HasSuffix(path, "seed.go") ||
			// The wording of messages is translated with the messages themselves.
			strings.Contains(slashed, "notifications/catalogue") || strings.HasSuffix(slashed, "/messages.go") ||
			strings.HasSuffix(slashed, "/messages_hi.go") ||
			// What the figures mean is told to the monitoring system, for whoever runs the installation.
			strings.Contains(slashed, "platform/metrics/") || strings.HasSuffix(slashed, "app/telemetry.go") {
			return err
		}
		set := token.NewFileSet()
		file, err := parser.ParseFile(set, path, nil, 0)
		if err != nil {
			return err
		}
		say := func(at token.Pos, text string) {
			checked++
			if !known[shape(text)] {
				t.Errorf("%s:%d has no Hindi in server.hi.json: %q", slashed, set.Position(at).Line, text)
			}
		}
		ast.Inspect(file, func(node ast.Node) bool {
			if call, ok := node.(*ast.CallExpr); ok {
				if selector, ok := call.Fun.(*ast.SelectorExpr); ok {
					if x, ok := selector.X.(*ast.Ident); (ok && quiet[x.Name]) || logging[selector.Sel.Name] {
						return false
					}
				}
			}
			e, ok := node.(ast.Expr)
			if !ok {
				return true
			}
			if _, isBinary := e.(*ast.BinaryExpr); !isBinary {
				if _, isLiteral := literal(e); !isLiteral {
					return true
				}
			}
			if text, ok := joined(e); ok && sentence(text) {
				say(e.Pos(), text)
				return false
			}
			return true
		})
		return nil
	})
	if err != nil || checked < 250 {
		t.Fatalf("%v: only %d sentences found", err, checked)
	}
}

// What is recorded about an account is said in the activity lists, which begin in lower case.
func TestEveryActivityHasHindi(t *testing.T) {
	built, err := catalogue.Load(installed.Words()...)
	if err != nil {
		t.Fatal(err)
	}
	file, err := parser.ParseFile(token.NewFileSet(), "../../users/http.go", nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	checked := 0
	ast.Inspect(file, func(node ast.Node) bool {
		spec, ok := node.(*ast.ValueSpec)
		if !ok || len(spec.Names) != 1 || spec.Names[0].Name != "said" {
			return true
		}
		for _, element := range spec.Values[0].(*ast.CompositeLit).Elts {
			text, _ := literal(element.(*ast.KeyValueExpr).Value)
			checked++
			if built["server"]["hi"][text] == "" {
				t.Errorf("no Hindi for the activity %q", text)
			}
		}
		return false
	})
	if checked < 70 {
		t.Fatalf("only %d activities found", checked)
	}
	for _, m := range installed.Modules() {
		for _, text := range m.Activity {
			if built["server"]["hi"][text] == "" {
				t.Errorf("no Hindi for the activity %q of %s", text, m.Name)
			}
		}
	}
}
