// Package cmdb holds kiln's other commands whose names start with b. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdb

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	BabbleCommand,
	BakeryCommand,
	BankCommand,
	BarbershopCommand,
	BathhouseCommand,
	BazaarCommand,
	BoathouseCommand,
	BookstoreCommand,
	BotanicalCommand,
	BowlingCommand,
	BoxingCommand,
	BreweryCommand,
	BridgeCommand,
	BroadcastCommand,
	BuildingCommand,
	BulletsCommand,
	BunkerCommand,
	BushCommand,
	ButcherCommand,
}
