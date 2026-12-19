// Package texba holds kiln's texture commands whose names start with texba. Package cli lists them in its command table through Commands; a new one goes in the package of this family whose name is the longest prefix of its own.
package texba

import "github.com/nsgo-dev/headless-kiln/apps/kiln/internal/clikit"

// Commands are the package's commands.
var Commands = []*clikit.Command{
	TexbakeCommand,
	TexbambooCommand,
	TexbamboofloorCommand,
	TexbamboomatCommand,
	TexbarbedwireCommand,
	TexbarkCommand,
	TexbarkbirchCommand,
	TexbarkpineCommand,
	TexbasaltCommand,
	TexbasaltcolumnCommand,
}
