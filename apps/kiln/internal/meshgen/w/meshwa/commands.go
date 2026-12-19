// Package meshwa holds kiln's mesh generator commands whose names start with meshwa. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshwa

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshwagonCommand,
	MeshwalkietalkieCommand,
	MeshwallCommand,
	MeshwarbannerCommand,
	MeshwardrobeCommand,
	MeshwarehouseCommand,
	MeshwarehousebayCommand,
	MeshwarhammerCommand,
	MeshwarhornCommand,
	MeshwarpcoreCommand,
	MeshwashingmachineCommand,
	MeshwatchpostCommand,
	MeshwatchtowerCommand,
	MeshwatercoolerCommand,
	MeshwatercraneCommand,
	MeshwaterfallCommand,
	MeshwaterfountainCommand,
	MeshwaterheaterCommand,
	MeshwatermillCommand,
	MeshwatertowerCommand,
	MeshwaterwheelCommand,
	MeshwaveCommand,
	MeshwaystoneCommand,
}
