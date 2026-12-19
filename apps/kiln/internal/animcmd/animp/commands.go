// Package animp holds kiln's animation commands whose names start with animp. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package animp

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AnimphaseCommand,
	AnimpropCommand,
}
