// Package meshdi holds kiln's mesh generator commands whose names start with meshdi. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package meshdi

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	MeshdiceCommand,
	MeshdinerboothCommand,
	MeshdiningchairCommand,
	MeshdiningtableCommand,
	MeshdirtskirtCommand,
	MeshdisplaceCommand,
	MeshdisplaycaseCommand,
	MeshdisplayrackCommand,
	MeshdistilleryCommand,
	MeshdivingbellCommand,
	MeshdivingboardCommand,
}
