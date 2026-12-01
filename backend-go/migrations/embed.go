// Package migrations holds the database's shape. Add a numbered pair of files; never change one that has been released.
package migrations

import "embed"

//go:embed *.sql
var Files embed.FS
