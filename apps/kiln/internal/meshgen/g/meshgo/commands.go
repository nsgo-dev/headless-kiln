// Package meshgo holds kiln's mesh generator commands whose names start with meshgo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshgo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshgoalpostCommand,
	MeshgoatableCommand,
	MeshgolempedestalCommand,
	MeshgolfCommand,
	MeshgolfcartCommand,
	MeshgondolaCommand,
	MeshgondolaboatCommand,
	MeshgondolaliftCommand,
	MeshgongCommand,
}
