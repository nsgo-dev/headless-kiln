// Package texl holds kiln's texture commands whose names start with texl. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texl

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexlaceCommand,
	TexlavaCommand,
	TexlavaflowCommand,
	TexlayerCommand,
	TexleafCommand,
	TexleatherCommand,
	TexleatherquiltCommand,
	TexleatherstitchCommand,
	TexlensflareCommand,
	TexlevelsCommand,
	TexlightningCommand,
	TexlimestoneCommand,
	TexlinenCommand,
	TexlinenweaveCommand,
	TexlouverCommand,
	TexlutCommand,
}
