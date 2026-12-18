// Package cmdt holds kiln's other commands whose names start with t. Package cli lists them in its command table through Commands; a new one whose name starts with t goes here.
package cmdt

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TailorCommand,
	TanneryCommand,
	TavernCommand,
	TeahouseCommand,
	TempleCommand,
	TheaterCommand,
	TollboothCommand,
	ToyshopCommand,
	TrackCommand,
	TrainCommand,
	TrainstationCommand,
	TrapCommand,
	TreeCommand,
	TrimpackCommand,
	TrimtexCommand,
	TrussCommand,
	TurretCommand,
}
