// Package cmdp holds kiln's other commands whose names start with p. Package cli lists them in its command table through Commands; a new one whose name starts with p goes here.
package cmdp

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	PagodaCommand,
	PatisserieCommand,
	PbrtexCommand,
	PharmacyCommand,
	PickupCommand,
	PlanetariumCommand,
	PoliceCommand,
	PostofficeCommand,
	PotteryCommand,
	PowerplantCommand,
	PrintshopCommand,
	PrisonCommand,
	PropCommand,
	PyramidCommand,
}
