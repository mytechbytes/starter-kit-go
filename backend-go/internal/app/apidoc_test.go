package app_test

import (
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// Every operation in the API description says what it is, who may call it and how it refuses.
func TestEveryOperationIsDescribed(t *testing.T) {
	var document struct {
		Paths map[string]map[string]struct {
			Summary     string
			OperationID string `yaml:"operationId"`
			Tags        []string
			Security    []map[string][]string
			RequestBody any `yaml:"requestBody"`
			Responses   map[string]any
		}
	}
	if err := yaml.Unmarshal(wholeDocument(t), &document); err != nil {
		t.Fatal(err)
	}
	names := map[string]string{}
	for path, item := range document.Paths {
		for method, op := range item {
			name := strings.ToUpper(method) + " " + path
			if op.Summary == "" || op.OperationID == "" || len(op.Tags) == 0 {
				t.Errorf("%s needs a summary, an operationId and a tag", name)
			}
			if other, taken := names[op.OperationID]; taken {
				t.Errorf("%s and %s share the operationId %q", name, other, op.OperationID)
			}
			names[op.OperationID] = name
			has := func(codes ...string) bool {
				return slices.ContainsFunc(codes, func(c string) bool { _, ok := op.Responses[c]; return ok })
			}
			if !has("200", "201", "202", "204", "303") {
				t.Errorf("%s says nothing of success", name)
			}
			secured := slices.ContainsFunc(op.Security, func(s map[string][]string) bool { _, ok := s["accessCookie"]; return ok })
			switch public := slices.Contains(open, name); {
			case public && secured:
				t.Errorf("%s is open, yet described as needing a sign-in", name)
			case !public && (!secured || !has("401")):
				t.Errorf("%s needs a sign-in: describe its security and 401", name)
			}
			// Every change can be refused as coming from another site; the provider's own post is the exception.
			posted := strings.HasSuffix(path, "/callback")
			if method != "get" && !posted && !has("403") {
				t.Errorf("%s: describe 403", name)
			}
			if op.RequestBody != nil && !posted && !has("400", "422") {
				t.Errorf("%s takes a body: describe 400 or 422", name)
			}
		}
	}
}
