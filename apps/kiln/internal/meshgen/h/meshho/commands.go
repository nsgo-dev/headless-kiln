// Package meshho holds kiln's mesh generator commands whose names start with meshho. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshho

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshhockeyCommand,
	MeshhologramCommand,
	MeshhologramtableCommand,
	MeshholotableCommand,
	MeshhoopballCommand,
	MeshhopperCommand,
	MeshhorsewagonCommand,
	MeshhospitalCommand,
	MeshhospitalcartCommand,
	MeshhotairballoonCommand,
	MeshhotdogcartCommand,
	MeshhourglassCommand,
	MeshhouseboatCommand,
	MeshhoverbikeCommand,
	MeshhoverboardCommand,
	MeshhovercarCommand,
	MeshhovercraftCommand,
	MeshhovercraftboatCommand,
}
