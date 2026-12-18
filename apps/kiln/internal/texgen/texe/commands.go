// Package texe holds kiln's texture commands whose names start with texe. Package cli lists them in its command table through Commands; a new one whose name starts with texe goes here.
package texe

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexedgeCommand,
	TexembossCommand,
	TexemissiveCommand,
}
