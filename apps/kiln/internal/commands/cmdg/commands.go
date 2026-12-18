// Package cmdg holds kiln's other commands whose names start with g. Package cli lists them in its command table through Commands; a new one whose name starts with g goes here.
package cmdg

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	GasstationCommand,
	GlassworksCommand,
	GlbbudgetCommand,
	GlbtexCommand,
	GrassCommand,
	GraveyardCommand,
	GreenhouseCommand,
	GymCommand,
}
