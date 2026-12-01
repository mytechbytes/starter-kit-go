// Package installed lists the optional modules this program is built with (docs/MODULES.md). It is where they
// are named: taking one out is deleting its folder and its line here.
package installed

import (
	"io/fs"

	"starterkit/internal/module"
	announcements "starterkit/internal/modules/announcements/wiring"
	billing "starterkit/internal/modules/billing/wiring"
	integrations "starterkit/internal/modules/integrations/wiring"
	maintenance "starterkit/internal/modules/maintenance/wiring"
	onboarding "starterkit/internal/modules/onboarding/wiring"
	search "starterkit/internal/modules/search/wiring"
	"starterkit/internal/platform/database"
	"starterkit/migrations"
)

// Modules are the optional modules, in the order their migrations are applied: after the core's, and after those of any
// module they need.
func Modules() []module.Module {
	return []module.Module{
		announcements.Module(),
		billing.Module(),
		integrations.Module(),
		maintenance.Module(),
		onboarding.Module(),
		search.Module(),
	}
}

// Names are the modules' names.
func Names() []string {
	var names []string
	for _, m := range Modules() {
		names = append(names, m.Name)
	}
	return names
}

// Migrations are every set this program applies, the core's first.
func Migrations() []database.Source {
	sources := []database.Source{{Files: migrations.Files}}
	for _, m := range Modules() {
		if m.Migrations != nil {
			sources = append(sources, database.Source{Name: m.Name, Files: m.Migrations})
		}
	}
	return sources
}

// Words are the modules' translations.
func Words() []fs.FS {
	var words []fs.FS
	for _, m := range Modules() {
		if m.Words != nil {
			words = append(words, m.Words)
		}
	}
	return words
}
