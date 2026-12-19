// Package texr holds kiln's texture commands whose names start with texr. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texr

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexradialCommand,
	TexrampCommand,
	TexrattanCommand,
	TexredclayCommand,
	TexresizeCommand,
	TexribbedrubberCommand,
	TexroofCommand,
	TexroofingCommand,
	TexrotateCommand,
	TexroughCommand,
	TexroughnessCommand,
	TexrubbergridCommand,
	TexrubbermatCommand,
	TexruneCommand,
	TexrustCommand,
	TexrustplateCommand,
	TexrustysteelCommand,
}
