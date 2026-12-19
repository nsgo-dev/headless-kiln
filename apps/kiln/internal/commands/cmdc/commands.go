// Package cmdc holds kiln's other commands whose names start with c. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdc

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	CableCommand,
	CampCommand,
	CanyonCommand,
	CaravanCommand,
	CarnivalCommand,
	CarpenterCommand,
	CasinoCommand,
	CastleCommand,
	CatacombCommand,
	CausticCommand,
	CaveCommand,
	ChaletCommand,
	CircusCommand,
	ClinicCommand,
	ClocktowerCommand,
	CloudCommand,
	ColliderCommand,
	ColosseumCommand,
	CoralCommand,
	CourtroomCommand,
	CreatureCommand,
	CrystalCommand,
	CyberCommand,
	CyberbarCommand,
}
