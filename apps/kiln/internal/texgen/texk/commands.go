// Package texk holds kiln's texture commands whose names start with texk. Package cli lists them in its command table through Commands; a new one whose name starts with texk goes here.
package texk

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexkevlarweaveCommand,
	TexknitCommand,
	TexknitwoolCommand,
	TexknurlCommand,
	TexknurlingCommand,
}
