// Package animr holds kiln's animation commands whose names start with animr. Package cli lists them in its command table through Commands; a new one whose name starts with animr goes here.
package animr

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AnimresampleCommand,
	AnimrootmotionCommand,
}
