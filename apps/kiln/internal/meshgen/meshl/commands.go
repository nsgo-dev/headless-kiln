// Package meshl holds kiln's mesh generator commands whose names start with meshl. Package cli lists them in its command table through Commands; a new generator whose name starts with meshl goes here.
package meshl

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands, in file order.
var Commands = []*clikit.Command{
	MeshlabcentrifugeCommand,
	MeshladderCommand,
	MeshlampCommand,
	MeshlanderCommand,
	MeshlanternCommand,
	MeshlanternpostCommand,
	MeshlasercannonCommand,
	MeshlaserturretCommand,
	MeshlatheCommand,
	MeshlatticeCommand,
	MeshlaunchrampCommand,
	MeshlaunchsiteCommand,
	MeshlawnmowerCommand,
	MeshletsCommand,
	MeshlevelcrossingCommand,
	MeshlibraryCommand,
	MeshlifeboatCommand,
	MeshlifeguardchairCommand,
	MeshliferingCommand,
	MeshliftCommand,
	MeshlighthouseCommand,
	MeshlighthousebeaconCommand,
	MeshlighthousepropCommand,
	MeshlightmapCommand,
	MeshlightshipCommand,
	MeshloadingdockCommand,
	MeshlockerCommand,
	MeshlodCommand,
	MeshlodcheckCommand,
	MeshloggingtruckCommand,
	MeshlongshipCommand,
	MeshloomCommand,
	MeshlootboxCommand,
	MeshluggagecartCommand,
}
