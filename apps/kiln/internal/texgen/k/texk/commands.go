// Package texk holds kiln's texture commands whose names start with texk. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texk

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexkevlarweaveCommand,
	TexknitCommand,
	TexknitwoolCommand,
	TexknurlCommand,
	TexknurlingCommand,
}
