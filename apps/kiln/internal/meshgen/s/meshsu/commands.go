// Package meshsu holds kiln's mesh commands whose names start with meshsu: the generators kiln gen runs as kiln gen mesh <kind>, the name without mesh, listed in Generators. A new one goes in the package of this family whose name is the longest prefix of its own.
package meshsu

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's mesh generators, which make a model from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	MeshsubmarineCommand,
	MeshsubmarinedockCommand,
	MeshsubstationCommand,
	MeshsubwaytrainCommand,
	MeshsunbedCommand,
	MeshsunclockCommand,
	MeshsundialCommand,
	MeshsupercomputerCommand,
	MeshsupplydropCommand,
	MeshsurfboardCommand,
	MeshsurfboardrackCommand,
}
