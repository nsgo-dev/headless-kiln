// Package cmdf holds kiln's other commands whose names start with f. Package cli lists them in its command table through Commands; a new one whose name starts with f goes here.
package cmdf

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	FactoryCommand,
	FarmCommand,
	FenceCommand,
	FirestationCommand,
	FloristryCommand,
	ForgeCommand,
	FortressCommand,
	FoundryCommand,
	FurnitureCommand,
}
