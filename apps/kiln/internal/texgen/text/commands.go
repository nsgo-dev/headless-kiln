// Package text holds kiln's texture commands whose names start with text. Package cli lists them in its command table through Commands; a new one whose name starts with text goes here.
package text

import "github.com/nsgo-dev/kiln-app/apps/kiln/internal/clikit"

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
