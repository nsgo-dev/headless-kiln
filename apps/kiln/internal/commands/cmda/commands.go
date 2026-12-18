// Package cmda holds kiln's other commands whose names start with a. Package cli lists them in its command table through Commands; a new one whose name starts with a goes here.
package cmda

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AirportCommand,
	AlchemistCommand,
	ApiaryCommand,
	AquariumCommand,
	ArcadeCommand,
	ArchCommand,
	ArcticCommand,
	ArenaCommand,
	ArmorCommand,
	ArmoryCommand,
	AuctionCommand,
}
