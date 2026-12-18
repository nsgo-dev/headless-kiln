// Package texv holds kiln's texture commands whose names start with texv. Package cli lists them in its command table through Commands; a new one whose name starts with texv goes here.
package texv

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexvelvetCommand,
	TexventlouverCommand,
	TexvignetteCommand,
	TexvolcanicrockCommand,
	TexvoronoiCommand,
}
