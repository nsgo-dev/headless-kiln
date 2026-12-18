// Package cmdb holds kiln's other commands whose names start with b. Package cli lists them in its command table through Commands; a new one whose name starts with b goes here.
package cmdb

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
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
	BunkerCommand,
	BushCommand,
	ButcherCommand,
}
