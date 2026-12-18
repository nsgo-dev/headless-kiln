// Package texf holds kiln's texture commands whose names start with texf. Package cli lists them in its command table through Commands; a new one whose name starts with texf goes here.
package texf

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexfabricCommand,
	TexfabricvelvetCommand,
	TexfeatherCommand,
	TexfeltCommand,
	TexfireCommand,
	TexfleeceCommand,
	TexflipCommand,
	TexflipbookCommand,
	TexflowCommand,
	TexflowmapCommand,
	TexfoamCommand,
	TexfoammatCommand,
	TexfoliageCommand,
	TexfoliagecardCommand,
	TexforestfloorCommand,
	TexfurCommand,
}
