// Package texco holds kiln's texture commands whose names start with texco. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texco

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexcobbleCommand,
	TexcobblestoneCommand,
	TexcobblestreetCommand,
	TexcolorblindCommand,
	TexcolorgradeCommand,
	TexcolorizeCommand,
	TexcomicCommand,
	TexconcreteCommand,
	TexconcreteformCommand,
	TexcontactsheetCommand,
	TexcopperCommand,
	TexcopperpatinaCommand,
	TexcoralCommand,
	TexcorkCommand,
	TexcorkboardCommand,
	TexcorrugatedCommand,
	TexcorrugatedrustCommand,
	TexcorrugatedtinCommand,
	TexcourtmapleCommand,
}
