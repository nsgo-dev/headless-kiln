// Package texd holds kiln's texture commands whose names start with texd. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texd

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexdamageCommand,
	TexdamagedplasterCommand,
	TexdamascusCommand,
	TexdecalCommand,
	TexdelightCommand,
	TexdenimCommand,
	TexdenimfabricCommand,
	TexdenimtwillCommand,
	TexdetailCommand,
	TexdiamondCommand,
	TexdiffCommand,
	TexdirtCommand,
	TexditherCommand,
	TexdotsCommand,
	TexdryearthCommand,
}
