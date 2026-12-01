// Package rbac decides who may do what. Code asks for permissions, never for role names.
package rbac

import (
	"fmt"
	"regexp"
	"strings"
)

// Scope is where a permission applies.
type Scope string

const (
	Platform Scope = "platform" // the whole installation
	Team     Scope = "team"     // one team, for its members
	Own      Scope = "own"      // what belongs to the caller
)

// Permission is written "scope:module.resource.action", such as "team:members.member.invite".
type Permission string

var form = regexp.MustCompile(`^(platform|team|own):[a-z_]+\.[a-z_]+\.[a-z_]+$`)

// NewPermission joins the four parts.
func NewPermission(scope Scope, module, resource, action string) Permission {
	return Permission(fmt.Sprintf("%s:%s.%s.%s", scope, module, resource, action))
}

// Valid reports whether the permission is well formed.
func (p Permission) Valid() bool { return form.MatchString(string(p)) }

// Scope is the part before the colon.
func (p Permission) Scope() Scope {
	scope, _, _ := strings.Cut(string(p), ":")
	return Scope(scope)
}

// Set is the permissions someone holds.
type Set map[Permission]struct{}

// NewSet collects permissions.
func NewSet(permissions []Permission) Set {
	set := make(Set, len(permissions))
	for _, p := range permissions {
		set[p] = struct{}{}
	}
	return set
}

// Reaches reports whether someone holding this set may act on someone holding those permissions, or give them: every
// platform permission among them must be held. A person's "own" permissions give no power over anyone else, so they
// do not count.
func (s Set) Reaches(permissions []Permission) bool {
	for _, p := range permissions {
		if p.Scope() == Platform && !s.Has(p) {
			return false
		}
	}
	return true
}

// Has reports whether p is held.
func (s Set) Has(p Permission) bool {
	_, ok := s[p]
	return ok
}
