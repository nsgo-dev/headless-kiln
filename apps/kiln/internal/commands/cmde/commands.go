// Package cmde holds kiln's other commands whose names start with e. Package cli lists them in its command table through Commands; a new one whose name starts with e goes here.
package cmde

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	EmitterCommand,
	ExcavationCommand,
	ExtrudeCommand,
}
