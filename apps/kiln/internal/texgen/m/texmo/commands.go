// Package texmo holds kiln's texture commands whose names start with texmo. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texmo

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexmosaicCommand,
	TexmosaicglassCommand,
	TexmossCommand,
	TexmossrockCommand,
	TexmossybarkCommand,
	TexmossyrockCommand,
	TexmossystoneCommand,
}
