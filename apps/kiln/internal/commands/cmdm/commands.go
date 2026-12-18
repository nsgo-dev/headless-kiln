// Package cmdm holds kiln's other commands whose names start with m. Package cli lists them in its command table through Commands; a new one whose name starts with m goes here.
package cmdm

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MagicshopCommand,
	MallCommand,
	ManifoldCommand,
	MarinaCommand,
	MasksplitCommand,
	MatauditCommand,
	MechCommand,
	MineCommand,
	MipchainCommand,
	ModularCommand,
	MonasteryCommand,
	MuseumCommand,
}
