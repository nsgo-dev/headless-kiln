// Package texd holds kiln's texture commands whose names start with texd. Package cli lists them in its command table through Commands; a new one whose name starts with texd goes here.
package texd

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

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
