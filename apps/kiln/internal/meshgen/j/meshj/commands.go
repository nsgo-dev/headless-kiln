// Package meshj holds kiln's mesh generator commands whose names start with meshj. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshj

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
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
