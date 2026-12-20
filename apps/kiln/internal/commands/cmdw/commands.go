// Package cmdw holds kiln's other commands whose names start with w. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdw

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	WarpwinCommand,
	WatchmakerCommand,
	WaterbodyCommand,
	WatermillCommand,
	WeaponCommand,
	WeatherCommand,
	WeldCommand,
	WindfarmCommand,
	WindmillCommand,
	WineryCommand,
	WorksiteCommand,
	WorldCommand,
}
