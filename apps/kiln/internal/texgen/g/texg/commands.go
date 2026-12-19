// Package texg holds kiln's texture commands whose names start with texg. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texg

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexgammaCommand,
	TexgemCommand,
	TexglacierCommand,
	TexglassCommand,
	TexglitchCommand,
	TexgoldCommand,
	TexgoldleafCommand,
	TexgradeCommand,
	TexgradientCommand,
	TexgradientmapCommand,
	TexgraffitiwallCommand,
	TexgraniteCommand,
	TexgranitepolishCommand,
	TexgrassCommand,
	TexgravelCommand,
	TexgravelroadCommand,
	TexgrayscaleCommand,
	TexgridCommand,
	TexgrimeCommand,
}
