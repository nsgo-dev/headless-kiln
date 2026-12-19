// Package texst holds kiln's texture commands whose names start with texst. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texst

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexstainedglassCommand,
	TexstainedwoodCommand,
	TexstampCommand,
	TexstatsCommand,
	TexstoneCommand,
	TexstonewallCommand,
	TexstripesCommand,
	TexstuccoCommand,
	TexstuccowallCommand,
}
