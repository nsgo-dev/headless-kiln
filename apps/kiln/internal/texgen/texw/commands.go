// Package texw holds kiln's texture commands whose names start with texw. Package cli lists them in its command table through Commands; a new one whose name starts with texw goes here.
package texw

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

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
