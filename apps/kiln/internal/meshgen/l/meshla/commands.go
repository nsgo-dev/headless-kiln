// Package meshla holds kiln's mesh generator commands whose names start with meshla. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshla

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshlabcentrifugeCommand,
	MeshladderCommand,
	MeshlampCommand,
	MeshlanderCommand,
	MeshlanternCommand,
	MeshlanternpostCommand,
	MeshlasercannonCommand,
	MeshlaserturretCommand,
	MeshlatheCommand,
	MeshlatticeCommand,
	MeshlaunchrampCommand,
	MeshlaunchsiteCommand,
	MeshlawnmowerCommand,
}
