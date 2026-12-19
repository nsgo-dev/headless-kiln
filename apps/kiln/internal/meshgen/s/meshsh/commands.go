// Package meshsh holds kiln's mesh generator commands whose names start with meshsh. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshsh

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshshadowCommand,
	MeshshearCommand,
	MeshshieldCommand,
	MeshshieldgenCommand,
	MeshshipCommand,
	MeshshipanchorCommand,
	MeshshipwheelCommand,
	MeshshogitableCommand,
	MeshshojiCommand,
	MeshshootinggalleryCommand,
	MeshshopcartCommand,
	MeshshoppingcartCommand,
	MeshshotgunCommand,
	MeshshowerstallCommand,
	MeshshrineCommand,
	MeshshrinkwrapCommand,
}
