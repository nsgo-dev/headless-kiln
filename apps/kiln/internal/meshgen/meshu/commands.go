// Package meshu holds kiln's mesh generator commands whose names start with meshu. Package cli lists them in its command table through Commands; a new generator whose name starts with meshu goes here.
package meshu

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshufoCommand,
	MeshuvcopyCommand,
	MeshuvpackCommand,
	MeshuvprojectCommand,
	MeshuvtileCommand,
	MeshuvtransformCommand,
}
