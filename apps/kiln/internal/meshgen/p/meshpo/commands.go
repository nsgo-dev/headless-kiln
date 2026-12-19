// Package meshpo holds kiln's mesh generator commands whose names start with meshpo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshpo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshpodiumCommand,
	MeshpokertableCommand,
	MeshpolicecarCommand,
	MeshpolicestationCommand,
	MeshpontoonboatCommand,
	MeshpooltableCommand,
	MeshpopcornCommand,
	MeshportalCommand,
	MeshportalgateCommand,
	MeshportalringCommand,
	MeshportcullisCommand,
	MeshporticoCommand,
	MeshpostboxpropCommand,
	MeshpostofficeCommand,
	MeshpotionCommand,
	MeshpotionrackCommand,
	MeshpotteryCommand,
	MeshpotterykilnCommand,
	MeshpotterywheelCommand,
	MeshpowercoreCommand,
	MeshpowerlineCommand,
	MeshpowerplantCommand,
}
