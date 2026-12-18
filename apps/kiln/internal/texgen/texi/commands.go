// Package texi holds kiln's texture commands whose names start with texi. Package cli lists them in its command table through Commands; a new one whose name starts with texi goes here.
package texi

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexiceCommand,
	TexicecrackCommand,
	TexiceglacierCommand,
	TexinvertCommand,
}
