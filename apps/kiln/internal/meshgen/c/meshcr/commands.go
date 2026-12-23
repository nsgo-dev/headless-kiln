// Package meshcr holds kiln's mesh commands whose names start with meshcr: the generators kiln gen runs as kiln gen mesh <kind>, the name without mesh, listed in Generators, and the tools that work on an input model, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package meshcr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's mesh generators, which make a model from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	MeshcrabtrapCommand,
	MeshcraftstationCommand,
	MeshcraneCommand,
	MeshcranetowerCommand,
	MeshcranetruckCommand,
	MeshcrapsCommand,
	MeshcrateCommand,
	MeshcraterCommand,
	MeshcrossbowCommand,
	MeshcrusherCommand,
	MeshcryochamberCommand,
	MeshcryopodCommand,
	MeshcryopodrackCommand,
	MeshcryotubeCommand,
	MeshcryptCommand,
	MeshcryptgateCommand,
	MeshcrystalCommand,
	MeshcrystalballCommand,
	MeshcrystallampCommand,
}
