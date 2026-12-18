// Package cmdv holds kiln's other commands whose names start with v. Package cli lists them in its command table through Commands; a new one whose name starts with v goes here.
package cmdv

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	VetclinicCommand,
	VfxCommand,
	VfxtrailCommand,
	VikingCommand,
	VineyardCommand,
	VolcanoCommand,
	VtxcolorCommand,
}
