// Package meshse holds kiln's mesh generator commands whose names start with meshse. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshse

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshseawallCommand,
	MeshsecuritycamCommand,
	MeshseedcabinetCommand,
	MeshseesawCommand,
	MeshseismographCommand,
	MeshsentryboxCommand,
	MeshserverbladeCommand,
	MeshserverrackCommand,
	MeshsewerCommand,
	MeshsewingloomCommand,
	MeshsewingmachineCommand,
	MeshsextantCommand,
}
