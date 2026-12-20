// Package cmda holds kiln's other commands whose names start with a. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmda

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	AbilityiconsCommand,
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
	AudiopackCommand,
}
