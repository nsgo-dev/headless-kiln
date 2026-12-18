// Package meshj holds kiln's mesh generator commands whose names start with meshj. Package cli lists them in its command table through Commands; a new generator whose name starts with meshj goes here.
package meshj

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshjeepCommand,
	MeshjetpackCommand,
	MeshjetskiCommand,
	MeshjetskiboatCommand,
	MeshjettyCommand,
	MeshjitterCommand,
	MeshjukeboxCommand,
	MeshjukeboxpropCommand,
	MeshjunkshipCommand,
}
