// Package backend exposes the embedded SQL migrations so the schema travels
// with the binary and no migration tool is needed in the runtime image.
package backend

import "embed"

//go:embed all:migrations
var Migrations embed.FS
