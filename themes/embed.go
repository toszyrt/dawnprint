package themes

import "embed"

// FS embeds every built-in theme directory under themes/.
// Contributors can add a new theme by creating themes/<id>/theme.json and
// themes/<id>/page.html (plus optional card.html) without editing any Go code.
//
//go:embed */theme.json */*.html */*.js
var FS embed.FS
