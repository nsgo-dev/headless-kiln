// Package meshe holds kiln's mesh generator commands whose names start with meshe. Package cli lists them in its command table through Commands; a new generator whose name starts with meshe goes here.
package meshe

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshespressoCommand,
	MeshexcavatorCommand,
	MeshexitsignCommand,
	MeshexosuitCommand,
	MeshexplodeCommand,
	MeshextrudeCommand,
}
