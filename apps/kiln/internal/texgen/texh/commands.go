// Package texh holds kiln's texture commands whose names start with texh. Package cli lists them in its command table through Commands; a new one whose name starts with texh goes here.
package texh

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexhaldCommand,
	TexhalftoneCommand,
	Texheight2normalCommand,
	TexheightblendCommand,
	TexherringboneCommand,
	TexhexgridCommand,
	TexhexmeshCommand,
	TexhexpaverCommand,
	TexhistCommand,
	TexhologramCommand,
	TexhologridCommand,
	TexhoneycombCommand,
	TexhoundstoothCommand,
}
