// Package meshfo holds kiln's mesh generator commands whose names start with meshfo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshfo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshfoodtruckCommand,
	MeshfoosballCommand,
	MeshfootballCommand,
	MeshfootbridgeCommand,
	MeshforcefieldCommand,
	MeshforgeCommand,
	MeshforgehearthCommand,
	MeshforkliftCommand,
	MeshforkliftpropCommand,
	MeshforklifttruckCommand,
	MeshfortressCommand,
	MeshfortuneboxCommand,
	MeshfoundryCommand,
	MeshfountainCommand,
	MeshfountainplazaCommand,
}
