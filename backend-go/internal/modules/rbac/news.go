package rbac

import "github.com/google/uuid"

// Announcement is an installation's role whose holders are still to be told that what it may do has changed.
type Announcement struct {
	RoleID uuid.UUID
	Name   string
	Scope  Scope
	// Editor made the change, and so need not be told; nil if that account is gone.
	Editor *uuid.UUID
	// After is where telling has got to: holders are told in the order of their Cursor.
	After uuid.UUID
}

// Holder is someone who holds an announced role: of the platform, or in a team.
type Holder struct {
	Cursor, UserID uuid.UUID
	TeamID         *uuid.UUID
	TeamName       string
}
