// Package cmdi holds kiln's other commands whose names start with i. Package cli lists them in its command table through Commands; a new one whose name starts with i goes here.
package cmdi

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	IslandsCommand,
	IzakayaCommand,
}
