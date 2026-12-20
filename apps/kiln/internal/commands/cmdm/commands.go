// Package cmdm holds kiln's other commands whose names start with m. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package cmdm

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MagicshopCommand,
	MallCommand,
	ManifoldCommand,
	MarinaCommand,
	MasksplitCommand,
	MatauditCommand,
	MatchsetCommand,
	MechCommand,
	MergesetCommand,
	MineCommand,
	MipchainCommand,
	ModularCommand,
	MonasteryCommand,
	MovelistCommand,
	MuseumCommand,
	MusicCommand,
}
