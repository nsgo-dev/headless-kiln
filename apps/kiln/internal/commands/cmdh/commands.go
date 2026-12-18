// Package cmdh holds kiln's other commands whose names start with h. Package cli lists them in its command table through Commands; a new one whose name starts with h goes here.
package cmdh

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	HangarCommand,
	HarborCommand,
	HeightbakeCommand,
	HeightmapCommand,
	HelipadCommand,
}
