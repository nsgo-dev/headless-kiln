// Package cmdsa holds kiln's other commands whose names start with sa. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdsa

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	SanctuaryCommand,
	SawmillCommand,
}
