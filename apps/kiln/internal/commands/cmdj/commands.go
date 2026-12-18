// Package cmdj holds kiln's other commands whose names start with j. Package cli lists them in its command table through Commands; a new one whose name starts with j goes here.
package cmdj

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	JazzclubCommand,
	JungleCommand,
}
