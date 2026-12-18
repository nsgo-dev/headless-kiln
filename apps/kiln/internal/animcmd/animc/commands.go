// Package animc holds kiln's animation commands whose names start with animc. Package cli lists them in its command table through Commands; a new one whose name starts with animc goes here.
package animc

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AnimclampCommand,
}
