// Package texr holds kiln's texture commands whose names start with texr: the generators kiln gen runs as kiln gen tex <kind>, the name without tex, listed in Generators, and the tools that work on an input image, listed in Tools for kiln's command table. A new one goes in the package of this family whose name is the longest prefix of its own.
package texr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Generators are the package's texture generators, which make a texture from their flags alone; kiln gen runs them.
var Generators = []*clikit.Command{
	TexradialCommand,
	TexrampCommand,
	TexrattanCommand,
	TexredclayCommand,
	TexribbedrubberCommand,
	TexroofCommand,
	TexroofingCommand,
	TexrubbergridCommand,
	TexrubbermatCommand,
	TexruneCommand,
	TexrustCommand,
	TexrustplateCommand,
	TexrustysteelCommand,
}

// Tools are the package's commands that work on an input image; kiln's command table lists them.
var Tools = []*clikit.Command{
	TexresizeCommand,
	TexrotateCommand,
	TexroughnessCommand,
}
