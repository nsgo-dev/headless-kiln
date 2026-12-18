// Package tex9 holds kiln's texture commands whose names start with tex9. Package cli lists them in its command table through Commands; a new one whose name starts with tex9 goes here.
package tex9

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	Tex9sliceCommand,
}
