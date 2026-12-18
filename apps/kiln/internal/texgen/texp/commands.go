// Package texp holds kiln's texture commands whose names start with texp. Package cli lists them in its command table through Commands; a new one whose name starts with texp goes here.
package texp

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexpadCommand,
	TexpaintchipCommand,
	TexpaisleyCommand,
	TexpaletteswapCommand,
	TexpanelCommand,
	TexpaperCommand,
	TexpaperwallCommand,
	TexparquetCommand,
	TexparquetwoodCommand,
	TexpatinaCommand,
	TexpatternCommand,
	TexpebbleCommand,
	TexpegboardCommand,
	TexperforatedmetalCommand,
	TexperforatedsteelCommand,
	TexperlinCommand,
	TexpinebarkCommand,
	TexpixelateCommand,
	TexpixelscaleCommand,
	TexplasterCommand,
	TexplastercrackCommand,
	TexpoolwaterCommand,
	TexporcelainCommand,
	TexposterCommand,
	TexpremulCommand,
}
