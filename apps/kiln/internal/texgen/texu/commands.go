// Package texu holds kiln's texture commands whose names start with texu. Package cli lists them in its command table through Commands; a new one whose name starts with texu goes here.
package texu

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexunpackCommand,
	TexuvgridCommand,
}
