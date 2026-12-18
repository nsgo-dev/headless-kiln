// Package cmdq holds kiln's other commands whose names start with q. Package cli lists them in its command table through Commands; a new one whose name starts with q goes here.
package cmdq

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	QuarryCommand,
}
