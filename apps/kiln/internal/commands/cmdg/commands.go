// Package cmdg holds kiln's other commands whose names start with g. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdg

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	GasstationCommand,
	GlassworksCommand,
	GlbbudgetCommand,
	GlbtexCommand,
	GltfcheckCommand,
	GrassCommand,
	GraveyardCommand,
	GreenhouseCommand,
	GymCommand,
}
