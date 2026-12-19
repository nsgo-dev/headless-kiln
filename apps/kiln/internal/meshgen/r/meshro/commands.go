// Package meshro holds kiln's mesh generator commands whose names start with meshro. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshro

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshroadCommand,
	MeshroadbarrierCommand,
	MeshroadrollerCommand,
	MeshroastspitCommand,
	MeshrobotCommand,
	MeshrobotarmCommand,
	MeshrockCommand,
	MeshrocketCommand,
	MeshrockingchairCommand,
	MeshrollercoasterCommand,
	MeshroofCommand,
	MeshrootcellarCommand,
	MeshropebridgeCommand,
	MeshrotCommand,
	MeshrouletteCommand,
	MeshroundhouseCommand,
	MeshroverCommand,
	MeshrowboatcraftCommand,
	MeshroyalbedCommand,
}
