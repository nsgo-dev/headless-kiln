// Package meshcr holds kiln's mesh generator commands whose names start with meshcr. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshcr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshcrabtrapCommand,
	MeshcraneCommand,
	MeshcraneboomCommand,
	MeshcranetowerCommand,
	MeshcranetruckCommand,
	MeshcrapsCommand,
	MeshcrateCommand,
	MeshcraterCommand,
	MeshcreaseCommand,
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
