// Package mesho holds kiln's mesh generator commands whose names start with mesho. Package cli lists them in its command table through Commands; a new generator whose name starts with mesho goes here.
package mesho

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshobeliskCommand,
	MeshobeliskruneCommand,
	MeshobservatoryCommand,
	MeshobservatorydomeCommand,
	MeshoctagonringCommand,
	MeshoilpumpjackCommand,
	MeshoilrigCommand,
	MesholivepressCommand,
	MeshoperatingtableCommand,
	MeshoptimizeCommand,
	MeshorganCommand,
	MeshorganpipeCommand,
	MeshorreryCommand,
	MeshoutlineCommand,
	MeshoutpostCommand,
	MeshovenCommand,
}
