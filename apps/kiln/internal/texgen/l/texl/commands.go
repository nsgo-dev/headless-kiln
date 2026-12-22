// Package texl holds kiln's texture commands whose names start with texl: the generators kiln gen runs as kiln gen tex <kind>, the name without tex, listed in Generators, and the tools that work on an input image, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package texl

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's texture generators, which make a texture from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	TexlaceCommand,
	TexlavaCommand,
	TexlavaflowCommand,
	TexleafCommand,
	TexleatherCommand,
	TexleatherquiltCommand,
	TexleatherstitchCommand,
	TexlensflareCommand,
	TexlightningCommand,
	TexlimestoneCommand,
	TexlinenCommand,
	TexlinenweaveCommand,
	TexlouverCommand,
}

// Tools are the package's commands that work on an input image; kiln's command table lists them.
var Tools = []*clikit.Command{
	TexlayerCommand,
	TexlevelsCommand,
	TexlutCommand,
}
