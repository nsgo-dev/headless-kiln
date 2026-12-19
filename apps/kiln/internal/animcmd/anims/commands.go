// Package anims holds kiln's animation commands whose names start with anims. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package anims

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AnimstaggerCommand,
	AnimstatCommand,
}
