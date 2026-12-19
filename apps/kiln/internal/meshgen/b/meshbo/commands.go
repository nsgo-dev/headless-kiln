// Package meshbo holds kiln's mesh generator commands whose names start with meshbo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshbo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshboatCommand,
	MeshboathouseCommand,
	MeshboattrailerCommand,
	MeshboilerCommand,
	MeshboilermachineCommand,
	MeshbollardCommand,
	MeshbombCommand,
	MeshbonfireCommand,
	MeshbookCommand,
	MeshbookbinderyCommand,
	MeshbookcaseCommand,
	MeshbookshelfCommand,
	MeshboommicCommand,
	MeshbountyboardCommand,
	MeshbowCommand,
	MeshbowlingCommand,
	MeshbowlinglaneCommand,
	MeshboxingCommand,
	MeshboxingringCommand,
	MeshboxtruckCommand,
}
