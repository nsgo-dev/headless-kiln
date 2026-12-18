// Package texq holds kiln's texture commands whose names start with texq. Package cli lists them in its command table through Commands; a new one whose name starts with texq goes here.
package texq

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexquantCommand,
	TexquantizeCommand,
	TexquiltCommand,
	TexquiltedleatherCommand,
}
