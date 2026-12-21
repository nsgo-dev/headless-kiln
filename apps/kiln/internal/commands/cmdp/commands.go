// Package cmdp holds kiln's other commands whose names start with p. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdp

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	PagodaCommand,
	PalettecheckCommand,
	ParticlebakeCommand,
	PatisserieCommand,
	PbrtexCommand,
	PcacheCommand,
	PharmacyCommand,
	PickupCommand,
	PixellintCommand,
	PlanetCommand,
	PlanetariumCommand,
	PoliceCommand,
	PostofficeCommand,
	PotteryCommand,
	PowerplantCommand,
	PrintshopCommand,
	PrisonCommand,
	PromptsCommand,
	PropCommand,
	PyramidCommand,
}
