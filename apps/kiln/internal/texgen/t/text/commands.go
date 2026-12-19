// Package text holds kiln's texture commands whose names start with text. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package text

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TextartanCommand,
	TextatamiCommand,
	TextatamiweaveCommand,
	TexterracottaCommand,
	TexterracottaroofCommand,
	TexterracottatileCommand,
	TexterrazzoCommand,
	TexthatchCommand,
	TexthresholdCommand,
	TextileCommand,
	TextrackrubberCommand,
	TextransformCommand,
	TextravertineCommand,
	TextrimCommand,
	TextweedwoolCommand,
}
