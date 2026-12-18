// Package meshv holds kiln's mesh generator commands whose names start with meshv. Package cli lists them in its command table through Commands; a new generator whose name starts with meshv goes here.
package meshv

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshvalveCommand,
	MeshvanityCommand,
	MeshvcolorCommand,
	MeshvendingCommand,
	MeshvendingdrinkCommand,
	MeshventCommand,
	MeshventductCommand,
	MeshviaductCommand,
	MeshvikingboatCommand,
	MeshviolinCommand,
	MeshvolcanoCommand,
	MeshvoxelCommand,
	MeshvrmachineCommand,
}
