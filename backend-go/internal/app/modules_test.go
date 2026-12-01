package app_test

import (
	"net/http"
	"slices"
	"testing"

	"starterkit/api"
	"starterkit/internal/installed"
)

// has says whether the program is built with a module.
func has(module string) bool { return slices.Contains(installed.Names(), module) }

// needs skips a test of a module that the program is built without.
func needs(t *testing.T, module string) {
	t.Helper()
	if !has(module) {
		t.Skip("built without " + module)
	}
}

// What tests of other parts ask of maintenance mode, where they find it.
const (
	maintenanceNow   = "/api/v1/maintenance"
	adminMaintenance = "/api/v1/admin/maintenance"
)

func (b *browser) maintain(on bool, extra ...object) reply {
	b.t.Helper()
	body := object{"enabled": on}
	for _, e := range extra {
		for k, v := range e {
			body[k] = v
		}
	}
	return b.change(http.MethodPut, adminMaintenance, body)
}

func underMaintenance(t *testing.T, r reply) {
	t.Helper()
	if r.status != 503 || r.body.Error.Code != "maintenance" {
		t.Errorf("%d %s", r.status, r.raw)
	}
}

// wholeDocument is the description the program serves: the core's with each module's part.
func wholeDocument(t *testing.T) []byte {
	t.Helper()
	var parts [][]byte
	for _, m := range installed.Modules() {
		parts = append(parts, m.OpenAPI)
	}
	document, err := api.Document(parts...)
	if err != nil {
		t.Fatal(err)
	}
	return document
}
