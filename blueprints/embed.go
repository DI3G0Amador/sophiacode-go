package blueprints

import "embed"

// FS embeds all declarative community language blueprints (*.json) into the binary.
//
//go:embed *.json
var FS embed.FS
