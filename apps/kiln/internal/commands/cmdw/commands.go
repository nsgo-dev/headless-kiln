// Package cmdw holds kiln's other commands whose names start with w. Package cli lists them in its command table through Commands; a new one whose name starts with w goes here.
package cmdw

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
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
}
