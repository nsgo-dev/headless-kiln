// Package texw holds kiln's texture commands whose names start with texw. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texw

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexwallpaperCommand,
	TexwarningCommand,
	TexwarpCommand,
	TexwaterCommand,
	TexwaternormalCommand,
	TexwaveCommand,
	TexwearCommand,
	TexweatherCommand,
	TexweldedseamCommand,
	TexwetasphaltCommand,
	TexwetcobbleCommand,
	TexwetconcreteCommand,
	TexwoodCommand,
	TexwoodgrainCommand,
	TexwoodplankCommand,
	TexwoodshinglesCommand,
	TexworleyCommand,
	TexwovenburlapCommand,
	TexwovenrattanCommand,
	TexwrapCommand,
	TexwroughtironCommand,
}
